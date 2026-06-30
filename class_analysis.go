package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

type ClassAnalysis struct {
	ClassName string
	Members   []Entry
	Islands   Islands
	Seams     []Islands
}

func (c ClassAnalysis) Cohesion() float64 {
	return c.Islands.Cohesion()
}

type classMember struct {
	id    int
	name  string
	entry Entry
	scope *tree_sitter.Node
}

type classNode struct {
	name string
	node *tree_sitter.Node
}

func AnalyzeClassesFromReader(r io.Reader, maxCutSize int, minClusterSize int) ([]ClassAnalysis, error) {
	if r == nil {
		return nil, fmt.Errorf("reader is nil")
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	return AnalyzeClassesFromString(string(data), maxCutSize, minClusterSize)
}

func AnalyzeClassesFromString(src string, maxCutSize int, minClusterSize int) ([]ClassAnalysis, error) {
	code := []byte(src)

	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTypescript())); err != nil {
		return nil, err
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, fmt.Errorf("failed to parse source")
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed tree has no root")
	}

	classes := extractTopLevelClasses(root, code)
	analyses := make([]ClassAnalysis, 0, len(classes))
	for _, c := range classes {
		members := extractClassMembers(c.node, code)
		resolveClassMemberDeps(members, code, c.name)

		entries := make([]Entry, 0, len(members))
		for _, member := range members {
			entries = append(entries, member.entry)
		}

		islands := GroupIslands(entries)
		seams := make([]Islands, 0)
		for _, island := range islands {
			seams = append(seams, FindEdgeSeams(island, maxCutSize, minClusterSize)...)
		}

		analyses = append(analyses, ClassAnalysis{
			ClassName: c.name,
			Members:   entries,
			Islands:   islands,
			Seams:     seams,
		})
	}

	return analyses, nil
}

func extractTopLevelClasses(root *tree_sitter.Node, code []byte) []classNode {
	classes := make([]classNode, 0)
	for i := uint(0); i < root.NamedChildCount(); i++ {
		collectClassFromNode(root.NamedChild(i), code, &classes)
	}
	return classes
}

func collectClassFromNode(node *tree_sitter.Node, code []byte, classes *[]classNode) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "export_statement":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			collectClassFromNode(node.NamedChild(i), code, classes)
		}
	case "class_declaration":
		nameNode := node.ChildByFieldName("name")
		if nameNode == nil {
			return
		}
		name := strings.TrimSpace(nameNode.Utf8Text(code))
		if name == "" {
			return
		}
		*classes = append(*classes, classNode{name: name, node: node})
	}
}

func extractClassMembers(classDecl *tree_sitter.Node, code []byte) []classMember {
	if classDecl == nil {
		return nil
	}

	body := classDecl.ChildByFieldName("body")
	if body == nil {
		for i := uint(0); i < classDecl.NamedChildCount(); i++ {
			child := classDecl.NamedChild(i)
			if child != nil && child.Kind() == "class_body" {
				body = child
				break
			}
		}
	}
	if body == nil {
		return nil
	}

	members := make([]classMember, 0)
	nextID := 1
	seenNames := map[string]struct{}{}

	addMember := func(name string, decl string, scope *tree_sitter.Node, line int, col int) {
		if name == "" {
			return
		}
		if _, exists := seenNames[name]; exists {
			return
		}
		seenNames[name] = struct{}{}

		members = append(members, classMember{
			id:   nextID,
			name: name,
			entry: Entry{
				Id:   nextID,
				Decl: decl,
				Line: line,
				Col:  col,
			},
			scope: scope,
		})
		nextID++
	}

	for i := uint(0); i < body.NamedChildCount(); i++ {
		n := body.NamedChild(i)
		if n == nil {
			continue
		}

		switch n.Kind() {
		case "method_definition":
			name := nodeName(n.ChildByFieldName("name"), code)
			if name == "" {
				continue
			}

			if name == "constructor" {
				for _, field := range extractConstructorParameterProperties(n, code) {
					addMember(field.name, "field "+field.name, n, field.line, field.col)
				}
				addMember(name, "constructor", n, int(n.StartPosition().Row)+1, int(n.StartPosition().Column)+1)
				continue
			}

			addMember(name, "method "+name, n, int(n.StartPosition().Row)+1, int(n.StartPosition().Column)+1)
		case "public_field_definition", "field_definition", "property_definition":
			name := nodeName(n.ChildByFieldName("name"), code)
			addMember(name, "field "+name, n, int(n.StartPosition().Row)+1, int(n.StartPosition().Column)+1)
		}
	}

	return members
}

func nodeName(n *tree_sitter.Node, code []byte) string {
	if n == nil {
		return ""
	}
	name := strings.TrimSpace(n.Utf8Text(code))
	if name == "" {
		return ""
	}
	if strings.HasPrefix(name, "[") {
		return ""
	}
	return name
}

type parameterPropertyField struct {
	name string
	line int
	col  int
}

func extractConstructorParameterProperties(method *tree_sitter.Node, code []byte) []parameterPropertyField {
	if method == nil {
		return nil
	}

	name := nodeName(method.ChildByFieldName("name"), code)
	if name != "constructor" {
		return nil
	}

	params := method.ChildByFieldName("parameters")
	if params == nil {
		return nil
	}

	fields := make([]parameterPropertyField, 0)
	seen := map[string]struct{}{}

	for i := uint(0); i < params.NamedChildCount(); i++ {
		param := params.NamedChild(i)
		if param == nil {
			continue
		}
		if !isParameterProperty(param, code) {
			continue
		}

		pattern := param.ChildByFieldName("pattern")
		if pattern == nil {
			continue
		}

		names := collectBindingIdentifiers(pattern, code)
		for _, paramName := range names {
			if paramName == "" {
				continue
			}
			if _, exists := seen[paramName]; exists {
				continue
			}
			seen[paramName] = struct{}{}
			fields = append(fields, parameterPropertyField{
				name: paramName,
				line: int(pattern.StartPosition().Row) + 1,
				col:  int(pattern.StartPosition().Column) + 1,
			})
		}
	}

	return fields
}

func isParameterProperty(param *tree_sitter.Node, code []byte) bool {
	if param == nil {
		return false
	}

	for i := uint(0); i < param.NamedChildCount(); i++ {
		child := param.NamedChild(i)
		if child != nil && child.Kind() == "accessibility_modifier" {
			return true
		}
	}

	raw := strings.TrimSpace(param.Utf8Text(code))
	parts := strings.Fields(raw)
	if len(parts) > 0 && parts[0] == "readonly" {
		return true
	}

	return false
}

func resolveClassMemberDeps(members []classMember, code []byte, className string) {
	nameToID := map[string]int{}
	for _, member := range members {
		if _, exists := nameToID[member.name]; !exists {
			nameToID[member.name] = member.id
		}
	}

	for i := range members {
		deps := map[int]struct{}{}
		refs := collectClassMemberReferences(members[i].scope, code, className)
		if members[i].name == "constructor" {
			for _, field := range extractConstructorParameterProperties(members[i].scope, code) {
				refs = append(refs, field.name)
			}
		}

		for _, ref := range refs {
			depID, ok := nameToID[ref]
			if !ok || depID == members[i].id {
				continue
			}
			deps[depID] = struct{}{}
		}

		depIDs := make([]int, 0, len(deps))
		for depID := range deps {
			depIDs = append(depIDs, depID)
		}
		sort.Ints(depIDs)
		members[i].entry.Deps = depIDs
	}
}

func collectClassMemberReferences(root *tree_sitter.Node, code []byte, className string) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	refs := make([]string, 0)
	stack := []*tree_sitter.Node{root}

	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}

		if n.Kind() == "member_expression" || n.Kind() == "optional_member_expression" {
			obj := n.ChildByFieldName("object")
			prop := n.ChildByFieldName("property")
			if obj != nil {
				objName := strings.TrimSpace(obj.Utf8Text(code))
				if objName == "this" || objName == className {
					name := nodeName(prop, code)
					if name != "" {
						if _, exists := seen[name]; !exists {
							seen[name] = struct{}{}
							refs = append(refs, name)
						}
					}
				}
			}
		}

		for i := uint(0); i < n.NamedChildCount(); i++ {
			child := n.NamedChild(i)
			if child != nil {
				stack = append(stack, child)
			}
		}
	}

	return refs
}
