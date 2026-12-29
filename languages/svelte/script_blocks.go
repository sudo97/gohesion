package svelte

import (
	"fmt"
	"strings"

	tree_sitter_svelte "github.com/tree-sitter-grammars/tree-sitter-svelte/bindings/go"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type scriptBlock struct {
	source      string
	lineOffset  int
	isModuleCtx bool
}

func parseSvelteTree(src string) (*tree_sitter.Tree, []byte, error) {
	code := normalizeMarkup([]byte(src))
	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_svelte.Language())); err != nil {
		return nil, nil, err
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, nil, fmt.Errorf("failed to parse svelte source")
	}
	return tree, code, nil
}

func extractScriptBlocks(root *tree_sitter.Node, code []byte) []scriptBlock {
	blocks := make([]scriptBlock, 0)
	walkNamedNodes(root, func(node *tree_sitter.Node) {
		if node == nil || node.Kind() != "script_element" {
			return
		}

		block, ok := scriptBlockFromNode(node, code)
		if !ok {
			return
		}
		blocks = append(blocks, block)
	})
	return blocks
}

func scriptBlockFromNode(node *tree_sitter.Node, code []byte) (scriptBlock, bool) {
	if node == nil || node.Kind() != "script_element" {
		return scriptBlock{}, false
	}

	startTag := namedChildByKind(node, "start_tag")
	rawText := namedChildByKind(node, "raw_text")

	src := ""
	lineOffset := int(node.StartPosition().Row)
	if rawText != nil {
		src = rawText.Utf8Text(code)
		lineOffset = int(rawText.StartPosition().Row)
	}

	return scriptBlock{
		source:      src,
		lineOffset:  lineOffset,
		isModuleCtx: isModuleScriptStartTag(startTag, code),
	}, true
}

func isModuleScriptStartTag(startTag *tree_sitter.Node, code []byte) bool {
	if startTag == nil {
		return false
	}

	for i := uint(0); i < startTag.NamedChildCount(); i++ {
		child := startTag.NamedChild(i)
		if child == nil || child.Kind() != "attribute" {
			continue
		}

		name, value, hasValue := parseAttribute(child, code)
		if name != "context" {
			continue
		}
		if hasValue && normalizeAttributeValue(value) == "module" {
			return true
		}
	}

	return false
}

func parseAttribute(attribute *tree_sitter.Node, code []byte) (name string, value string, hasValue bool) {
	if attribute == nil || attribute.Kind() != "attribute" {
		return "", "", false
	}

	nameNode := namedChildByKind(attribute, "attribute_name")
	name = normalizeAttributeValue(nodeText(nameNode, code))
	if name == "" {
		return "", "", false
	}

	for i := uint(0); i < attribute.NamedChildCount(); i++ {
		child := attribute.NamedChild(i)
		if child == nil || child.Kind() == "attribute_name" {
			continue
		}

		switch child.Kind() {
		case "attribute_value", "quoted_attribute_value", "expression":
			return name, nodeText(child, code), true
		}
	}

	return name, "", false
}

func normalizeAttributeValue(v string) string {
	trimmed := strings.TrimSpace(v)
	trimmed = strings.TrimPrefix(trimmed, "{")
	trimmed = strings.TrimSuffix(trimmed, "}")
	trimmed = strings.Trim(trimmed, "\"'")
	return strings.TrimSpace(trimmed)
}

func nodeText(node *tree_sitter.Node, code []byte) string {
	if node == nil {
		return ""
	}
	return strings.TrimSpace(node.Utf8Text(code))
}

func namedChildByKind(node *tree_sitter.Node, kind string) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child != nil && child.Kind() == kind {
			return child
		}
	}
	return nil
}

func namedChildrenByKind(node *tree_sitter.Node, kind string) []tree_sitter.Node {
	children := make([]tree_sitter.Node, 0)
	if node == nil {
		return children
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child != nil && child.Kind() == kind {
			children = append(children, *child)
		}
	}
	return children
}

func walkNamedNodes(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	stack := []tree_sitter.Node{*root}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		visit(&node)
		for i := int(node.NamedChildCount()) - 1; i >= 0; i-- {
			child := node.NamedChild(uint(i))
			if child != nil {
				stack = append(stack, *child)
			}
		}
	}
}
