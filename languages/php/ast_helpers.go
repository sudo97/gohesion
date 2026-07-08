package php

import (
	"fmt"
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_php "github.com/tree-sitter/tree-sitter-php/bindings/go"
)

func parsePHPTree(src string) (*tree_sitter.Tree, []byte, error) {
	code := []byte(src)

	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_php.LanguagePHP())); err != nil {
		return nil, nil, err
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, nil, fmt.Errorf("failed to parse source")
	}

	root := tree.RootNode()
	if root == nil {
		tree.Close()
		return nil, nil, fmt.Errorf("parsed tree has no root")
	}

	return tree, code, nil
}

func nodeName(n *tree_sitter.Node, code []byte) string {
	if n == nil {
		return ""
	}

	raw := strings.TrimSpace(n.Utf8Text(code))
	if raw == "" {
		return ""
	}

	switch n.Kind() {
	case "qualified_name", "relative_name", "namespace_name":
		return terminalQualifiedName(raw)
	default:
		return normalizeIdentifier(raw)
	}
}

func normalizeIdentifier(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "...")
	raw = strings.TrimPrefix(raw, "&")
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "$")
	return strings.TrimSpace(raw)
}

func terminalQualifiedName(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "\\")

	if strings.HasPrefix(raw, "namespace\\") {
		raw = strings.TrimPrefix(raw, "namespace\\")
	}

	parts := strings.Split(raw, "\\")
	for i := len(parts) - 1; i >= 0; i-- {
		part := normalizeIdentifier(parts[i])
		if part != "" {
			return part
		}
	}
	return ""
}

func walkNamedNodes(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	stack := []tree_sitter.Node{*root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		visit(&n)

		children := n.NamedChildren(cursor)
		for i := range children {
			stack = append(stack, children[i])
		}
	}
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
