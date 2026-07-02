package main

import (
	"fmt"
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

func ParseEntries(src string) ([]Entry, error) {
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

	ctx := newModuleParseContext(root, code)
	ctx.extractModuleDeclarations(root)
	ctx.resolveDeclarationDeps()
	return ctx.declarationsToEntries(), nil
}

func (ctx *moduleParseContext) resolveDeclarationDeps() {
	nameToID := ctx.declarationNameIndex()
	for i := range ctx.decls {
		deps := map[int]struct{}{}
		localBindings := ctx.collectLocalBindings(ctx.decls[i].scope)

		for _, identifier := range ctx.collectIdentifierNames(ctx.decls[i].scope) {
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

func (ctx *moduleParseContext) declarationsToEntries() []Entry {
	entries := make([]Entry, 0, len(ctx.decls))
	for _, d := range ctx.decls {
		entries = append(entries, Entry{
			Id:   d.id,
			Decl: d.decl,
			Line: d.line,
			Col:  d.col,
			Deps: d.deps,
		})
	}
	return entries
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
	case "export_statement":
		ctx.extractExportedTopLevelDeclarations(node)
		return
	case "import_statement":
		ctx.appendImportDeclarations(node)
		return
	case "lexical_declaration":
		ctx.appendConstDeclarations(node)
		return
	}

	if declPrefix, ok := namedDeclarationPrefix(node.Kind()); ok {
		ctx.appendNamedDeclaration(node, declPrefix)
	}
}

func (ctx *moduleParseContext) extractExportedTopLevelDeclarations(node *tree_sitter.Node) {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		ctx.extractTopLevelDeclaration(node.NamedChild(i))
	}
}

func namedDeclarationPrefix(kind string) (string, bool) {
	switch kind {
	case "type_alias_declaration":
		return "type", true
	case "interface_declaration":
		return "interface", true
	case "enum_declaration":
		return "enum", true
	case "function_declaration":
		return "function", true
	case "class_declaration":
		return "class", true
	default:
		return "", false
	}
}

func (ctx *moduleParseContext) appendImportDeclarations(node *tree_sitter.Node) {
	if node == nil || node.Kind() != "import_statement" {
		return
	}

	importClause := ctx.childByKindOrField(node, "clause", "import_clause")
	if importClause == nil {
		return
	}

	ctx.appendDefaultImportDeclaration(importClause)
	ctx.appendNamespaceImportDeclaration(importClause)
	ctx.appendNamedImportDeclarations(importClause)
}

func (ctx *moduleParseContext) appendDefaultImportDeclaration(importClause *tree_sitter.Node) {
	for i := uint(0); i < importClause.NamedChildCount(); i++ {
		child := importClause.NamedChild(i)
		if child == nil || child.Kind() != "identifier" {
			continue
		}
		ctx.appendImportDeclarationForName(nodeName(child, ctx.code), child)
		return
	}
}

func (ctx *moduleParseContext) appendNamespaceImportDeclaration(importClause *tree_sitter.Node) {
	ns := ctx.childByKindOrField(importClause, "namespace_import", "namespace_import")
	if ns == nil {
		return
	}

	for i := uint(0); i < ns.NamedChildCount(); i++ {
		child := ns.NamedChild(i)
		if child == nil || child.Kind() != "identifier" {
			continue
		}
		ctx.appendImportDeclarationForName(nodeName(child, ctx.code), child)
		return
	}
}

func (ctx *moduleParseContext) appendNamedImportDeclarations(importClause *tree_sitter.Node) {
	namedImports := ctx.childByKindOrField(importClause, "named_imports", "named_imports")
	if namedImports == nil {
		return
	}

	for i := uint(0); i < namedImports.NamedChildCount(); i++ {
		spec := namedImports.NamedChild(i)
		if spec == nil || spec.Kind() != "import_specifier" {
			continue
		}

		alias := nodeName(spec.ChildByFieldName("alias"), ctx.code)
		if alias != "" {
			ctx.appendImportDeclarationForName(alias, spec)
			continue
		}

		name := nodeName(spec.ChildByFieldName("name"), ctx.code)
		ctx.appendImportDeclarationForName(name, spec)
	}
}

func (ctx *moduleParseContext) appendImportDeclarationForName(name string, scope *tree_sitter.Node) {
	if name == "" {
		return
	}

	ctx.decls = append(ctx.decls, declaration{
		id:    ctx.nextID,
		name:  name,
		decl:  "import " + name,
		line:  int(scope.StartPosition().Row) + 1,
		col:   int(scope.StartPosition().Column) + 1,
		scope: scope,
	})
	ctx.nextID++
}

func (ctx *moduleParseContext) childByKindOrField(node *tree_sitter.Node, fieldName string, kind string) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	if byField := node.ChildByFieldName(fieldName); byField != nil {
		return byField
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child != nil && child.Kind() == kind {
			return child
		}
	}
	return nil
}

func (ctx *moduleParseContext) appendConstDeclarations(node *tree_sitter.Node) {
	if !ctx.isConstLexicalDeclaration(node) {
		return
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		declarator := node.NamedChild(i)
		if declarator == nil || declarator.Kind() != "variable_declarator" {
			continue
		}
		ctx.appendConstDeclaratorDeclarations(declarator)
	}
}

func (ctx *moduleParseContext) isConstLexicalDeclaration(node *tree_sitter.Node) bool {
	if node == nil || node.Kind() != "lexical_declaration" {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(node.Utf8Text(ctx.code)), "const")
}

func (ctx *moduleParseContext) appendConstDeclaratorDeclarations(declarator *tree_sitter.Node) {
	nameNode := declarator.ChildByFieldName("name")
	if nameNode == nil {
		return
	}

	for _, name := range ctx.extractDeclaratorBindingNames(nameNode) {
		if name == "" {
			continue
		}

		ctx.decls = append(ctx.decls, declaration{
			id:    ctx.nextID,
			name:  name,
			decl:  "const " + name,
			line:  int(declarator.StartPosition().Row) + 1,
			col:   int(declarator.StartPosition().Column) + 1,
			scope: declarator,
		})
		ctx.nextID++
	}
}

func (ctx *moduleParseContext) extractDeclaratorBindingNames(nameNode *tree_sitter.Node) []string {
	bindingNames := ctx.collectBindingIdentifiers(nameNode)
	if len(bindingNames) > 0 {
		return bindingNames
	}

	fallback := strings.TrimSpace(nameNode.Utf8Text(ctx.code))
	if fallback == "" {
		return nil
	}

	return []string{fallback}
}

func (ctx *moduleParseContext) appendNamedDeclaration(node *tree_sitter.Node, declPrefix string) {
	nameNode := node.ChildByFieldName("name")
	if nameNode == nil {
		return
	}

	name := strings.TrimSpace(nameNode.Utf8Text(ctx.code))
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

func (ctx *moduleParseContext) collectIdentifierNames(root *tree_sitter.Node) []string {
	return ctx.collectNamesByKind(root, func(kind string) bool {
		return kind == "identifier" || kind == "type_identifier"
	})
}

func (ctx *moduleParseContext) collectBindingIdentifiers(root *tree_sitter.Node) []string {
	return ctx.collectNamesByKind(root, func(kind string) bool {
		return kind == "identifier"
	})
}

func (ctx *moduleParseContext) collectNamesByKind(root *tree_sitter.Node, includeKind func(string) bool) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := []string{}

	ctx.walkNamedNodes(root, func(n *tree_sitter.Node) {
		if !includeKind(n.Kind()) {
			return
		}

		name := strings.TrimSpace(n.Utf8Text(ctx.code))
		if name == "" {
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

func (ctx *moduleParseContext) collectLocalBindings(root *tree_sitter.Node) map[string]struct{} {
	locals := map[string]struct{}{}
	if root == nil {
		return locals
	}

	ctx.walkNamedNodes(root, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "variable_declarator":
			ctx.addBindingNames(locals, n.ChildByFieldName("name"))
		default:
			if isFunctionLikeNode(n.Kind()) {
				ctx.addFunctionParameterBindingNames(locals, n)
			}
		}
	})

	return locals
}

func (ctx *moduleParseContext) addFunctionParameterBindingNames(dst map[string]struct{}, fn *tree_sitter.Node) {
	if fn == nil {
		return
	}

	if params := fn.ChildByFieldName("parameters"); params != nil {
		for i := uint(0); i < params.NamedChildCount(); i++ {
			param := params.NamedChild(i)
			if param == nil {
				continue
			}

			if pattern := param.ChildByFieldName("pattern"); pattern != nil {
				ctx.addBindingNames(dst, pattern)
				continue
			}

			if name := param.ChildByFieldName("name"); name != nil {
				ctx.addBindingNames(dst, name)
				continue
			}

			if isBindingPatternKind(param.Kind()) {
				ctx.addBindingNames(dst, param)
			}
		}
	}

	if singleParam := fn.ChildByFieldName("parameter"); singleParam != nil {
		ctx.addBindingNames(dst, singleParam)
	}
}

func (ctx *moduleParseContext) addBindingNames(dst map[string]struct{}, root *tree_sitter.Node) {
	for _, name := range ctx.collectBindingIdentifiers(root) {
		dst[name] = struct{}{}
	}
}

func (ctx *moduleParseContext) walkNamedNodes(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	stack := []tree_sitter.Node{*root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		visit(&n)

		children := n.NamedChildren(ctx.cursor)
		for i := range children {
			stack = append(stack, children[i])
		}
	}
}

func isFunctionLikeNode(kind string) bool {
	switch kind {
	case "function_declaration", "function", "arrow_function", "generator_function", "method_definition":
		return true
	default:
		return false
	}
}

func isBindingPatternKind(kind string) bool {
	switch kind {
	case "identifier", "object_pattern", "array_pattern", "assignment_pattern", "rest_pattern":
		return true
	default:
		return false
	}
}
