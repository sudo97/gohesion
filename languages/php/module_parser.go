package php

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ts-cohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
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

var (
	docCommentPattern = regexp.MustCompile(`(?s)/\*\*.*?\*/`)
	refTokenPattern   = regexp.MustCompile(`\\?[A-Za-z_][A-Za-z0-9_\\]*`)
)

type moduleParseContext struct {
	code   []byte
	cursor *tree_sitter.TreeCursor
	decls  []declaration
	nextID int
}

func newModuleParseContext(root *tree_sitter.Node, code []byte) *moduleParseContext {
	return &moduleParseContext{
		code:   code,
		cursor: root.Walk(),
		decls:  make([]declaration, 0),
		nextID: 1,
	}
}

func ParseEntries(src string) ([]core.Entry, error) {
	tree, code, err := parsePHPTree(src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed tree has no root")
	}

	ctx := newModuleParseContext(root, code)
	ctx.extractModuleDeclarations(root)
	ctx.resolveDeclarationDeps()
	return ctx.declarationsToEntries(), nil
}

func (ctx *moduleParseContext) extractModuleDeclarations(root *tree_sitter.Node) {
	for i := uint(0); i < root.NamedChildCount(); i++ {
		ctx.extractTopLevelDeclaration(root.NamedChild(i))
	}
}

func (ctx *moduleParseContext) extractTopLevelDeclaration(node *tree_sitter.Node) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "namespace_definition":
		ctx.extractNamespaceDeclarations(node)
		return
	case "compound_statement":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			ctx.extractTopLevelDeclaration(node.NamedChild(i))
		}
		return
	case "namespace_use_declaration":
		ctx.appendUseDeclarations(node)
		return
	case "const_declaration":
		ctx.appendConstDeclarations(node)
		return
	}

	if declPrefix, ok := namedDeclarationPrefix(node.Kind()); ok {
		ctx.appendNamedDeclaration(node, declPrefix)
	}
}

func (ctx *moduleParseContext) extractNamespaceDeclarations(namespaceNode *tree_sitter.Node) {
	if namespaceNode == nil || namespaceNode.Kind() != "namespace_definition" {
		return
	}

	if body := namespaceNode.ChildByFieldName("body"); body != nil {
		ctx.extractTopLevelDeclaration(body)
		return
	}

	for i := uint(0); i < namespaceNode.NamedChildCount(); i++ {
		child := namespaceNode.NamedChild(i)
		if child == nil || child.Kind() == "namespace_name" {
			continue
		}
		ctx.extractTopLevelDeclaration(child)
	}
}

func namedDeclarationPrefix(kind string) (string, bool) {
	switch kind {
	case "function_definition":
		return "function", true
	case "class_declaration":
		return "class", true
	case "interface_declaration":
		return "interface", true
	case "trait_declaration":
		return "trait", true
	case "enum_declaration":
		return "enum", true
	default:
		return "", false
	}
}

func (ctx *moduleParseContext) appendNamedDeclaration(node *tree_sitter.Node, declPrefix string) {
	nameNode := node.ChildByFieldName("name")
	name := nodeName(nameNode, ctx.code)
	if name == "" {
		return
	}

	ctx.decls = append(ctx.decls, declaration{
		id:    ctx.nextID,
		name:  name,
		decl:  declPrefix + " " + name,
		line:  int(node.StartPosition().Row) + 1,
		col:   int(node.StartPosition().Column) + 1,
		scope: node,
	})
	ctx.nextID++
}

func (ctx *moduleParseContext) appendConstDeclarations(node *tree_sitter.Node) {
	if node == nil || node.Kind() != "const_declaration" {
		return
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil || child.Kind() != "const_element" {
			continue
		}

		name := nodeName(child.ChildByFieldName("name"), ctx.code)
		if name == "" {
			for j := uint(0); j < child.NamedChildCount(); j++ {
				part := child.NamedChild(j)
				if part == nil {
					continue
				}
				if part.Kind() == "name" || part.Kind() == "qualified_name" || part.Kind() == "relative_name" {
					name = nodeName(part, ctx.code)
					if name != "" {
						break
					}
				}
			}
		}

		if name == "" {
			continue
		}

		ctx.decls = append(ctx.decls, declaration{
			id:    ctx.nextID,
			name:  name,
			decl:  "const " + name,
			line:  int(child.StartPosition().Row) + 1,
			col:   int(child.StartPosition().Column) + 1,
			scope: child,
		})
		ctx.nextID++
	}
}

func (ctx *moduleParseContext) appendUseDeclarations(node *tree_sitter.Node) {
	if node == nil || node.Kind() != "namespace_use_declaration" {
		return
	}

	walkNamedNodes(node, ctx.cursor, func(n *tree_sitter.Node) {
		if n.Kind() != "namespace_use_clause" {
			return
		}
		ctx.appendUseDeclarationFromClause(n)
	})
}

func (ctx *moduleParseContext) appendUseDeclarationFromClause(clause *tree_sitter.Node) {
	if clause == nil || clause.Kind() != "namespace_use_clause" {
		return
	}

	scope := clause
	name := nodeName(clause.ChildByFieldName("alias"), ctx.code)
	if name != "" {
		scope = clause.ChildByFieldName("alias")
	}

	if name == "" {
		for i := uint(0); i < clause.NamedChildCount(); i++ {
			child := clause.NamedChild(i)
			if child == nil {
				continue
			}
			if child.Kind() != "name" && child.Kind() != "qualified_name" && child.Kind() != "relative_name" {
				continue
			}
			name = nodeName(child, ctx.code)
			if name != "" {
				scope = child
				break
			}
		}
	}

	if name == "" {
		return
	}

	ctx.decls = append(ctx.decls, declaration{
		id:    ctx.nextID,
		name:  name,
		decl:  "import " + name,
		line:  int(scope.StartPosition().Row) + 1,
		col:   int(scope.StartPosition().Column) + 1,
		scope: clause,
	})
	ctx.nextID++
}

func (ctx *moduleParseContext) resolveDeclarationDeps() {
	nameToID := ctx.declarationNameIndex()
	for i := range ctx.decls {
		deps := map[int]struct{}{}
		localBindings := ctx.collectLocalBindings(ctx.decls[i].scope)

		references := make([]string, 0)
		references = append(references, ctx.collectReferenceNames(ctx.decls[i].scope)...)
		references = append(references, ctx.collectCommentReferenceNames(ctx.decls[i].scope)...)
		references = append(references, collectReferenceNamesFromText(leadingDocCommentText(ctx.decls[i].scope, ctx.code))...)

		for _, identifier := range references {
			if _, isLocal := localBindings[identifier]; isLocal {
				continue
			}
			depID, ok := nameToID[identifier]
			if !ok || depID == ctx.decls[i].id {
				continue
			}
			deps[depID] = struct{}{}
		}

		depIDs := make([]int, 0, len(deps))
		for depID := range deps {
			depIDs = append(depIDs, depID)
		}
		sort.Ints(depIDs)
		ctx.decls[i].deps = depIDs
	}
}

func (ctx *moduleParseContext) declarationNameIndex() map[string]int {
	nameToID := map[string]int{}
	for i := range ctx.decls {
		nameToID[ctx.decls[i].name] = ctx.decls[i].id
	}
	return nameToID
}

func (ctx *moduleParseContext) collectReferenceNames(root *tree_sitter.Node) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := []string{}

	walkNamedNodes(root, ctx.cursor, func(n *tree_sitter.Node) {
		if !isReferenceNodeKind(n.Kind()) {
			return
		}

		name := nodeName(n, ctx.code)
		if name == "" || isBuiltinReferenceName(name) {
			return
		}
		if _, exists := seen[name]; exists {
			return
		}

		seen[name] = struct{}{}
		out = append(out, name)
	})

	return out
}

func (ctx *moduleParseContext) collectCommentReferenceNames(root *tree_sitter.Node) []string {
	if root == nil {
		return nil
	}
	return collectReferenceNamesFromText(extractCommentText(root.Utf8Text(ctx.code)))
}

func collectReferenceNamesFromText(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, token := range refTokenPattern.FindAllString(text, -1) {
		name := terminalQualifiedName(token)
		if name == "" || isBuiltinReferenceName(name) {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func extractCommentText(text string) string {
	if text == "" {
		return ""
	}
	return strings.Join(docCommentPattern.FindAllString(text, -1), "\n")
}

func leadingDocCommentText(node *tree_sitter.Node, code []byte) string {
	if node == nil || len(code) == 0 {
		return ""
	}

	start := int(node.StartByte())
	if start <= 0 || start > len(code) {
		return ""
	}

	prefix := string(code[:start])
	i := len(prefix) - 1
	for i >= 0 && isWhitespace(prefix[i]) {
		i--
	}
	if i < 1 || prefix[i-1:i+1] != "*/" {
		return ""
	}

	end := i + 1
	begin := strings.LastIndex(prefix[:end], "/**")
	if begin < 0 {
		return ""
	}

	between := prefix[end:start]
	if strings.TrimSpace(between) != "" {
		return ""
	}

	return prefix[begin:end]
}

func isWhitespace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	default:
		return false
	}
}

func isReferenceNodeKind(kind string) bool {
	return kind == "name" || kind == "qualified_name" || kind == "relative_name"
}

func isBuiltinReferenceName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "self", "static", "parent", "true", "false", "null", "int", "string", "float", "bool", "array", "callable", "iterable", "object", "mixed", "void", "never":
		return true
	default:
		return false
	}
}

func (ctx *moduleParseContext) collectLocalBindings(root *tree_sitter.Node) map[string]struct{} {
	locals := map[string]struct{}{}
	if root == nil {
		return locals
	}

	walkNamedNodes(root, ctx.cursor, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "method_declaration", "function_definition", "property_element", "simple_parameter", "variadic_parameter", "property_promotion_parameter", "catch_clause":
			ctx.addLocalBindingFromField(locals, n, "name")
		case "namespace_use_clause":
			ctx.addLocalBindingFromField(locals, n, "alias")
			for i := uint(0); i < n.NamedChildCount(); i++ {
				child := n.NamedChild(i)
				if child == nil {
					continue
				}
				if child.Kind() == "name" || child.Kind() == "qualified_name" || child.Kind() == "relative_name" {
					ctx.addLocalBinding(locals, nodeName(child, ctx.code))
				}
			}
		}
	})

	return locals
}

func (ctx *moduleParseContext) addLocalBindingFromField(dst map[string]struct{}, node *tree_sitter.Node, field string) {
	if node == nil {
		return
	}
	ctx.addLocalBinding(dst, nodeName(node.ChildByFieldName(field), ctx.code))
}

func (ctx *moduleParseContext) addLocalBinding(dst map[string]struct{}, name string) {
	if name == "" {
		return
	}
	dst[name] = struct{}{}
}

func (ctx *moduleParseContext) declarationsToEntries() []core.Entry {
	entries := make([]core.Entry, 0, len(ctx.decls))
	for _, d := range ctx.decls {
		entries = append(entries, core.Entry{
			Id:   d.id,
			Decl: d.decl,
			Line: d.line,
			Col:  d.col,
			Deps: d.deps,
		})
	}
	return entries
}
