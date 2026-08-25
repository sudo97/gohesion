package typescript

import (
	"fmt"
	"sort"
	"strings"

	"gohesion/core"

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

func ParseEntries(src string) ([]core.Entry, error) {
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
	ctx.applyStatementCliques(root)
	return ctx.declarationsToEntries(), nil
}

func (ctx *moduleParseContext) resolveDeclarationDeps() {
	nameToID := ctx.declarationNameIndex()
	for i := range ctx.decls {
		deps := map[int]struct{}{}
		localBindings := ctx.collectLocalBindings(ctx.decls[i].scope)

		for _, identifier := range ctx.collectReferenceNames(ctx.decls[i].scope) {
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
		ctx.appendLexicalDeclarations(node)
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
	case "class_declaration", "abstract_class_declaration":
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

func (ctx *moduleParseContext) appendLexicalDeclarations(node *tree_sitter.Node) {
	declKeyword, ok := ctx.lexicalDeclarationKeyword(node)
	if !ok {
		return
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		declarator := node.NamedChild(i)
		if declarator == nil || declarator.Kind() != "variable_declarator" {
			continue
		}
		ctx.appendLexicalDeclaratorDeclarations(declarator, declKeyword)
	}
}

func (ctx *moduleParseContext) lexicalDeclarationKeyword(node *tree_sitter.Node) (string, bool) {
	if node == nil || node.Kind() != "lexical_declaration" {
		return "", false
	}

	raw := strings.TrimSpace(node.Utf8Text(ctx.code))
	switch {
	case strings.HasPrefix(raw, "const"):
		return "const", true
	case strings.HasPrefix(raw, "let"):
		return "let", true
	default:
		return "", false
	}
}

func (ctx *moduleParseContext) appendLexicalDeclaratorDeclarations(declarator *tree_sitter.Node, declKeyword string) {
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
			decl:  declKeyword + " " + name,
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
	return ctx.collectNamesByKind(root, isReferenceIdentifierKind)
}

// collectReferenceNames lists the identifiers a declaration's scope refers to,
// leaving out the positions where its own binding pattern names the
// declarations. `let { min = 0, max = min + 10 }` mentions `min` twice: once as
// a name it binds and once as a reference inside a default value, and only the
// second is a dependency.
func (ctx *moduleParseContext) collectReferenceNames(scope *tree_sitter.Node) []string {
	if scope == nil {
		return nil
	}

	skip := ctx.bindingNamePositions(scope)
	return ctx.collectUniqueNames(isReferenceIdentifierKind, func(visit func(*tree_sitter.Node)) {
		ctx.walkNamedNodes(scope, func(n *tree_sitter.Node) {
			if _, skipped := skip[n.StartByte()]; skipped {
				return
			}
			visit(n)
		})
	})
}

func (ctx *moduleParseContext) bindingNamePositions(scope *tree_sitter.Node) map[uint]struct{} {
	positions := map[uint]struct{}{}
	if scope.Kind() != "variable_declarator" {
		return positions
	}

	ctx.walkBindingPattern(scope.ChildByFieldName("name"), func(n *tree_sitter.Node) {
		if isBindingIdentifierKind(n.Kind()) {
			positions[n.StartByte()] = struct{}{}
		}
	})
	return positions
}

func (ctx *moduleParseContext) collectBindingIdentifiers(root *tree_sitter.Node) []string {
	return ctx.collectUniqueNames(isBindingIdentifierKind, func(visit func(*tree_sitter.Node)) {
		ctx.walkBindingPattern(root, visit)
	})
}

// walkBindingPattern visits the nodes of a binding pattern but does not descend
// into the value side of a pattern default (`{ value = THRESHOLD }`,
// `[value = THRESHOLD]`). The default expression is a reference resolved in the
// enclosing scope, not a name the pattern binds.
func (ctx *moduleParseContext) walkBindingPattern(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	visit(root)

	if bound, isDefault := patternDefaultBoundSide(root); isDefault {
		ctx.walkBindingPattern(bound, visit)
		return
	}

	children := root.NamedChildren(ctx.cursor)
	for i := range children {
		ctx.walkBindingPattern(&children[i], visit)
	}
}

func (ctx *moduleParseContext) collectNamesByKind(root *tree_sitter.Node, includeKind func(string) bool) []string {
	if root == nil {
		return nil
	}

	return ctx.collectUniqueNames(includeKind, func(visit func(*tree_sitter.Node)) {
		ctx.walkNamedNodes(root, visit)
	})
}

func (ctx *moduleParseContext) collectUniqueNames(includeKind func(string) bool, walk func(func(*tree_sitter.Node))) []string {
	seen := map[string]struct{}{}
	out := []string{}

	walk(func(n *tree_sitter.Node) {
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
	ctx.collectScopedLocalBindings(root, 0, locals)

	// A declarator's own pattern names must not shadow inside its own
	// initialiser, otherwise a default value that refers to a sibling binding
	// resolves to nothing. Those name positions are excluded as references in
	// collectReferenceNames instead.
	if root != nil && root.Kind() == "variable_declarator" {
		for _, name := range ctx.collectBindingIdentifiers(root.ChildByFieldName("name")) {
			delete(locals, name)
		}
	}
	return locals
}

// collectScopedLocalBindings gathers the names that shadow module-level
// declarations inside a declaration's scope, tracking how many nested blocks
// enclose each node relative to the nearest enclosing function. A `const`
// declared in a nested block only shadows within that block, so counting it as a
// shadow for the whole declaration drops real references — see the sibling-block
// and precedes-the-shadow cases in the tests. Full lexical resolution would need a
// scope chain; block depth covers the common cases without one.
func (ctx *moduleParseContext) collectScopedLocalBindings(node *tree_sitter.Node, blockDepth int, dst map[string]struct{}) {
	if node == nil {
		return
	}

	if node.Kind() == "variable_declarator" && blockDepth == 0 {
		ctx.addBindingNames(dst, node.ChildByFieldName("name"))
	}
	if isFunctionLikeNode(node.Kind()) {
		ctx.addFunctionParameterBindingNames(dst, node)
	}

	childDepth := childBlockDepth(node, blockDepth)
	children := node.NamedChildren(ctx.cursor)
	for i := range children {
		ctx.collectScopedLocalBindings(&children[i], childDepth, dst)
	}
}

// childBlockDepth reports the block depth that a node's children sit at. A
// function body resets the depth because it starts a fresh statement list; any
// other block (a bare block, an `if`/`for`/`try` body) nests one level deeper.
func childBlockDepth(node *tree_sitter.Node, blockDepth int) int {
	if node.Kind() != "statement_block" {
		return blockDepth
	}
	if isFunctionBodyBlock(node) {
		return 0
	}
	return blockDepth + 1
}

func isFunctionBodyBlock(block *tree_sitter.Node) bool {
	parent := block.Parent()
	return parent != nil && isFunctionLikeNode(parent.Kind())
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
