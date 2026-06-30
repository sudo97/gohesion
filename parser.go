package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

type declaration struct {
	id    int
	name  string
	decl  string
	line  int
	col   int
	scope *tree_sitter.Node
	deps  []int
}

func ParseEntriesFromReader(r io.Reader) ([]Entry, error) {
	if r == nil {
		return nil, fmt.Errorf("reader is nil")
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	return ParseEntriesFromString(string(data))
}

func ParseEntriesFromString(src string) ([]Entry, error) {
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

	decls := extractModuleDeclarations(root, code)
	nameToID := map[string]int{}
	for i := range decls {
		nameToID[decls[i].name] = decls[i].id
	}

	for i := range decls {
		deps := map[int]struct{}{}
		localBindings := collectLocalBindings(decls[i].scope, code)
		for _, identifier := range collectIdentifierNames(decls[i].scope, code) {
			if _, isLocal := localBindings[identifier]; isLocal {
				continue
			}

			depID, ok := nameToID[identifier]
			if !ok || depID == decls[i].id {
				continue
			}
			deps[depID] = struct{}{}
		}

		depIDs := make([]int, 0, len(deps))
		for depID := range deps {
			depIDs = append(depIDs, depID)
		}
		sort.Ints(depIDs)
		decls[i].deps = depIDs
	}

	entries := make([]Entry, 0, len(decls))
	for _, d := range decls {
		entries = append(entries, Entry{
			Id:   d.id,
			Decl: d.decl,
			Line: d.line,
			Col:  d.col,
			Deps: d.deps,
		})
	}

	return entries, nil
}

func extractModuleDeclarations(root *tree_sitter.Node, code []byte) []declaration {
	decls := make([]declaration, 0)
	nextID := 1

	for i := uint(0); i < root.NamedChildCount(); i++ {
		node := root.NamedChild(i)
		extractTopLevelDeclaration(node, code, &decls, &nextID)
	}

	return decls
}

func extractTopLevelDeclaration(node *tree_sitter.Node, code []byte, decls *[]declaration, nextID *int) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "export_statement":
		// export wrappers contain the actual declaration as named child.
		for i := uint(0); i < node.NamedChildCount(); i++ {
			extractTopLevelDeclaration(node.NamedChild(i), code, decls, nextID)
		}
		return
	case "type_alias_declaration":
		appendNamedDeclaration(node, code, "type", decls, nextID)
		return
	case "interface_declaration":
		appendNamedDeclaration(node, code, "interface", decls, nextID)
		return
	case "enum_declaration":
		appendNamedDeclaration(node, code, "enum", decls, nextID)
		return
	case "function_declaration":
		appendNamedDeclaration(node, code, "function", decls, nextID)
		return
	case "class_declaration":
		appendNamedDeclaration(node, code, "class", decls, nextID)
		return
	case "lexical_declaration":
		if !strings.HasPrefix(strings.TrimSpace(node.Utf8Text(code)), "const") {
			return
		}
		for j := uint(0); j < node.NamedChildCount(); j++ {
			child := node.NamedChild(j)
			if child == nil || child.Kind() != "variable_declarator" {
				continue
			}
			nameNode := child.ChildByFieldName("name")
			if nameNode == nil {
				continue
			}

			bindingNames := collectBindingIdentifiers(nameNode, code)
			if len(bindingNames) == 0 {
				name := strings.TrimSpace(nameNode.Utf8Text(code))
				if name != "" {
					bindingNames = []string{name}
				}
			}

			for _, name := range bindingNames {
				if name == "" {
					continue
				}
				*decls = append(*decls, declaration{
					id:    *nextID,
					name:  name,
					decl:  "const " + name,
					line:  int(child.StartPosition().Row) + 1,
					col:   int(child.StartPosition().Column) + 1,
					scope: child,
				})
				*nextID = *nextID + 1
			}
		}
		return
		return
	default:
		return
	}
}

func appendNamedDeclaration(node *tree_sitter.Node, code []byte, declPrefix string, decls *[]declaration, nextID *int) {
	nameNode := node.ChildByFieldName("name")
	if nameNode == nil {
		return
	}
	name := strings.TrimSpace(nameNode.Utf8Text(code))
	if name == "" {
		return
	}

	*decls = append(*decls, declaration{
		id:    *nextID,
		name:  name,
		decl:  declPrefix + " " + name,
		line:  int(node.StartPosition().Row) + 1,
		col:   int(node.StartPosition().Column) + 1,
		scope: node,
	})
	*nextID = *nextID + 1
}

func collectIdentifierNames(root *tree_sitter.Node, code []byte) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := []string{}

	stack := []*tree_sitter.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}

		kind := n.Kind()
		if kind == "identifier" || kind == "type_identifier" {
			name := strings.TrimSpace(n.Utf8Text(code))
			if name != "" {
				if _, ok := seen[name]; !ok {
					seen[name] = struct{}{}
					out = append(out, name)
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

	return out
}

func collectLocalBindings(root *tree_sitter.Node, code []byte) map[string]struct{} {
	locals := map[string]struct{}{}
	if root == nil {
		return locals
	}

	stack := []*tree_sitter.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}

		if n.Kind() == "variable_declarator" {
			if nameNode := n.ChildByFieldName("name"); nameNode != nil {
				for _, name := range collectBindingIdentifiers(nameNode, code) {
					locals[name] = struct{}{}
				}
			}
		}

		if isFunctionLikeNode(n.Kind()) {
			if params := n.ChildByFieldName("parameters"); params != nil {
				for _, name := range collectBindingIdentifiers(params, code) {
					locals[name] = struct{}{}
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

	return locals
}

func collectBindingIdentifiers(root *tree_sitter.Node, code []byte) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := []string{}
	stack := []*tree_sitter.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}

		if n.Kind() == "identifier" {
			name := strings.TrimSpace(n.Utf8Text(code))
			if name != "" {
				if _, ok := seen[name]; !ok {
					seen[name] = struct{}{}
					out = append(out, name)
				}
			}
			continue
		}

		for i := uint(0); i < n.NamedChildCount(); i++ {
			child := n.NamedChild(i)
			if child != nil {
				stack = append(stack, child)
			}
		}
	}

	return out
}

func isFunctionLikeNode(kind string) bool {
	switch kind {
	case "function_declaration", "function", "arrow_function", "generator_function", "method_definition":
		return true
	default:
		return false
	}
}
