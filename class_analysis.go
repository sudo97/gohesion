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

type classMemberBuilder struct {
	nextID    int
	members   []classMember
	seenNames map[string]struct{}
}

func newClassMemberBuilder() *classMemberBuilder {
	return &classMemberBuilder{
		nextID:    1,
		members:   make([]classMember, 0),
		seenNames: map[string]struct{}{},
	}
}

func (b *classMemberBuilder) add(name string, decl string, scope *tree_sitter.Node, line int, col int) {
	if name == "" {
		return
	}
	if _, exists := b.seenNames[name]; exists {
		return
	}

	b.seenNames[name] = struct{}{}
	b.members = append(b.members, classMember{
		id:   b.nextID,
		name: name,
		entry: Entry{
			Id:   b.nextID,
			Decl: decl,
			Line: line,
			Col:  col,
		},
		scope: scope,
	})
	b.nextID++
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

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())); err != nil {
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
		name := nodeName(node.ChildByFieldName("name"), code)
		if name == "" {
			return
		}
		*classes = append(*classes, classNode{name: name, node: node})
	}
}

func extractClassMembers(classDecl *tree_sitter.Node, code []byte) []classMember {
	body := classBodyNode(classDecl)
	if body == nil {
		return nil
	}

	builder := newClassMemberBuilder()
	for i := uint(0); i < body.NamedChildCount(); i++ {
		appendClassMemberFromNode(builder, body.NamedChild(i), code)
	}

	return builder.members
}

func classBodyNode(classDecl *tree_sitter.Node) *tree_sitter.Node {
	if classDecl == nil {
		return nil
	}

	body := classDecl.ChildByFieldName("body")
	if body != nil {
		return body
	}

	for i := uint(0); i < classDecl.NamedChildCount(); i++ {
		child := classDecl.NamedChild(i)
		if child != nil && child.Kind() == "class_body" {
			return child
		}
	}

	return nil
}

func appendClassMemberFromNode(builder *classMemberBuilder, node *tree_sitter.Node, code []byte) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "method_definition":
		appendMethodMember(builder, node, code)
	case "public_field_definition", "field_definition", "property_definition":
		appendFieldMember(builder, node, code)
	}
}

func appendMethodMember(builder *classMemberBuilder, methodNode *tree_sitter.Node, code []byte) {
	name := nodeName(methodNode.ChildByFieldName("name"), code)
	if name == "" {
		return
	}

	if name == "constructor" {
		appendConstructorMembers(builder, methodNode, code)
		return
	}

	builder.add(
		name,
		"method "+name,
		methodNode,
		int(methodNode.StartPosition().Row)+1,
		int(methodNode.StartPosition().Column)+1,
	)
}

func appendConstructorMembers(builder *classMemberBuilder, constructorNode *tree_sitter.Node, code []byte) {
	for _, field := range extractConstructorParameterProperties(constructorNode, code) {
		builder.add(field.name, "field "+field.name, constructorNode, field.line, field.col)
	}

	builder.add(
		"constructor",
		"constructor",
		constructorNode,
		int(constructorNode.StartPosition().Row)+1,
		int(constructorNode.StartPosition().Column)+1,
	)
}

func appendFieldMember(builder *classMemberBuilder, fieldNode *tree_sitter.Node, code []byte) {
	name := nodeName(fieldNode.ChildByFieldName("name"), code)
	builder.add(
		name,
		"field "+name,
		fieldNode,
		int(fieldNode.StartPosition().Row)+1,
		int(fieldNode.StartPosition().Column)+1,
	)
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
	params := constructorParameters(method, code)
	if params == nil {
		return nil
	}

	fields := make([]parameterPropertyField, 0)
	seen := map[string]struct{}{}

	for i := uint(0); i < params.NamedChildCount(); i++ {
		param := params.NamedChild(i)
		if !isParameterProperty(param, code) {
			continue
		}
		appendParameterPropertyFields(&fields, seen, param, code)
	}

	return fields
}

func constructorParameters(method *tree_sitter.Node, code []byte) *tree_sitter.Node {
	if method == nil {
		return nil
	}
	if nodeName(method.ChildByFieldName("name"), code) != "constructor" {
		return nil
	}
	return method.ChildByFieldName("parameters")
}

func appendParameterPropertyFields(fields *[]parameterPropertyField, seen map[string]struct{}, param *tree_sitter.Node, code []byte) {
	if param == nil {
		return
	}

	pattern := param.ChildByFieldName("pattern")
	if pattern == nil {
		return
	}

	for _, paramName := range collectBindingIdentifiers(pattern, pattern.Walk(), code) {
		if paramName == "" {
			continue
		}
		if _, exists := seen[paramName]; exists {
			continue
		}

		seen[paramName] = struct{}{}
		*fields = append(*fields, parameterPropertyField{
			name: paramName,
			line: int(pattern.StartPosition().Row) + 1,
			col:  int(pattern.StartPosition().Column) + 1,
		})
	}
}

func isParameterProperty(param *tree_sitter.Node, code []byte) bool {
	if param == nil {
		return false
	}

	if hasNamedChildKind(param, "accessibility_modifier") {
		return true
	}

	raw := strings.TrimSpace(param.Utf8Text(code))
	return raw == "readonly" || strings.HasPrefix(raw, "readonly ")
}

func hasNamedChildKind(node *tree_sitter.Node, kind string) bool {
	if node == nil {
		return false
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child != nil && child.Kind() == kind {
			return true
		}
	}

	return false
}

func resolveClassMemberDeps(members []classMember, code []byte, className string) {
	nameToID := classMemberNameIndex(members)

	for i := range members {
		refs := classMemberReferenceNames(members[i], code, className)
		members[i].entry.Deps = depIDsForRefs(refs, members[i].id, nameToID)
	}
}

func classMemberNameIndex(members []classMember) map[string]int {
	nameToID := map[string]int{}
	for _, member := range members {
		if _, exists := nameToID[member.name]; !exists {
			nameToID[member.name] = member.id
		}
	}
	return nameToID
}

func classMemberReferenceNames(member classMember, code []byte, className string) []string {
	refs := collectClassMemberReferences(member.scope, code, className)
	if member.name != "constructor" {
		return refs
	}

	for _, field := range extractConstructorParameterProperties(member.scope, code) {
		refs = append(refs, field.name)
	}
	return refs
}

func depIDsForRefs(refs []string, selfID int, nameToID map[string]int) []int {
	deps := map[int]struct{}{}
	for _, ref := range refs {
		depID, ok := nameToID[ref]
		if !ok || depID == selfID {
			continue
		}
		deps[depID] = struct{}{}
	}

	depIDs := make([]int, 0, len(deps))
	for depID := range deps {
		depIDs = append(depIDs, depID)
	}
	sort.Ints(depIDs)
	return depIDs
}

func collectClassMemberReferences(root *tree_sitter.Node, code []byte, className string) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	refs := make([]string, 0)

	walkNamedNodes(root, root.Walk(), func(n *tree_sitter.Node) {
		name, ok := referencedClassMemberName(n, code, className)
		if !ok {
			return
		}
		if _, exists := seen[name]; exists {
			return
		}
		seen[name] = struct{}{}
		refs = append(refs, name)
	})

	return refs
}

func referencedClassMemberName(node *tree_sitter.Node, code []byte, className string) (string, bool) {
	if node == nil || !isMemberExpressionNode(node.Kind()) {
		return "", false
	}

	obj := node.ChildByFieldName("object")
	if !isThisOrClassRef(obj, code, className) {
		return "", false
	}

	name := nodeName(node.ChildByFieldName("property"), code)
	if name == "" {
		return "", false
	}

	return name, true
}

func isMemberExpressionNode(kind string) bool {
	return kind == "member_expression" || kind == "optional_member_expression"
}

func isThisOrClassRef(node *tree_sitter.Node, code []byte, className string) bool {
	if node == nil {
		return false
	}

	objName := strings.TrimSpace(node.Utf8Text(code))
	return objName == "this" || objName == className
}
