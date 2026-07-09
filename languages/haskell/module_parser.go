package haskell

import (
	"fmt"
	"sort"
	"strings"

	"ts-cohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_haskell "github.com/tree-sitter/tree-sitter-haskell/bindings/go"
)

// Parser spike node-kind map (tree-sitter-haskell):
// - Root/module structure: haskell -> imports(import*) + declarations(declaration*)
// - Top-level declarations (v1): function, bind, type_synomym, data_type, newtype, class
// - Import extraction: import, import_list, import_name, module, qualified
// - Reference identifiers: variable, name, constructor, qualified
// - Local-scope constructs (for shadowing): patterns on function/bind/lambda,
//   let/let_in local_binds, where/local binds via `binds`, case alternatives,
//   do/generator/bind/pattern_guard patterns, and explicit type params.

type declaration struct {
	id     int
	name   string
	decl   string
	line   int
	col    int
	scopes []*tree_sitter.Node
	deps   []int
}

type moduleParseContext struct {
	code                     []byte
	cursor                   *tree_sitter.TreeCursor
	decls                    []declaration
	nextID                   int
	declIndexByDecl          map[string]int
	signatureScopes          map[string][]*tree_sitter.Node
	explicitChildImportNames map[string]map[string]struct{}
}

func newModuleParseContext(root *tree_sitter.Node, code []byte) *moduleParseContext {
	return &moduleParseContext{
		code:                     code,
		cursor:                   root.Walk(),
		decls:                    make([]declaration, 0),
		nextID:                   1,
		declIndexByDecl:          map[string]int{},
		signatureScopes:          map[string][]*tree_sitter.Node{},
		explicitChildImportNames: map[string]map[string]struct{}{},
	}
}

func ParseEntries(src string) ([]core.Entry, error) {
	code := []byte(src)

	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_haskell.Language())); err != nil {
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

func (ctx *moduleParseContext) extractModuleDeclarations(root *tree_sitter.Node) {
	if root == nil {
		return
	}

	if imports := root.ChildByFieldName("imports"); imports != nil {
		for i := uint(0); i < imports.NamedChildCount(); i++ {
			child := imports.NamedChild(i)
			if child == nil || child.Kind() != "import" {
				continue
			}
			ctx.appendImportDeclarations(child)
		}
	}

	if declarations := root.ChildByFieldName("declarations"); declarations != nil {
		for i := uint(0); i < declarations.NamedChildCount(); i++ {
			ctx.extractTopLevelDeclaration(declarations.NamedChild(i))
		}
		return
	}

	for i := uint(0); i < root.NamedChildCount(); i++ {
		child := root.NamedChild(i)
		if child == nil {
			continue
		}
		if child.Kind() == "import" {
			ctx.appendImportDeclarations(child)
			continue
		}
		ctx.extractTopLevelDeclaration(child)
	}
}

func (ctx *moduleParseContext) extractTopLevelDeclaration(node *tree_sitter.Node) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "declaration", "decl", "class_decl", "instance_decl":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			ctx.extractTopLevelDeclaration(node.NamedChild(i))
		}
		return
	case "function", "bind":
		ctx.appendFunctionDeclaration(node)
		return
	case "signature":
		ctx.registerSignature(node)
		return
	case "type_synomym":
		ctx.appendNamedDeclaration(node, "type")
		return
	case "data_type":
		ctx.appendNamedDeclaration(node, "data")
		return
	case "newtype":
		ctx.appendNamedDeclaration(node, "newtype")
		return
	case "class":
		ctx.appendNamedDeclaration(node, "class")
		return
	case "instance":
		ctx.appendInstanceDeclaration(node)
		return
	}
}

func (ctx *moduleParseContext) appendImportDeclarations(importNode *tree_sitter.Node) {
	if importNode == nil || importNode.Kind() != "import" {
		return
	}

	qualified := isQualifiedImport(importNode, ctx.code)
	appended := 0
	if !qualified {
		if names := importNode.ChildByFieldName("names"); names != nil {
			for i := uint(0); i < names.NamedChildCount(); i++ {
				importName := names.NamedChild(i)
				if importName == nil || importName.Kind() != "import_name" {
					continue
				}
				if name := ctx.importName(importName); name != "" {
					ctx.appendDeclaration(name, "import "+name, importName)
					for _, childName := range explicitImportChildren(importName, ctx.code) {
						ctx.addExplicitImportChildMapping(childName, name)
					}
					appended++
				}
			}
		}
	}
	if appended > 0 {
		return
	}

	if alias := importNode.ChildByFieldName("alias"); alias != nil {
		if aliasName := ctx.nodeTerminalName(alias); aliasName != "" {
			ctx.appendDeclaration(aliasName, "import "+aliasName, alias)
			return
		}
	}

	if !qualified {
		return
	}

	if moduleNode := importNode.ChildByFieldName("module"); moduleNode != nil {
		if moduleName := ctx.nodeTerminalName(moduleNode); moduleName != "" {
			ctx.appendDeclaration(moduleName, "import "+moduleName, moduleNode)
		}
	}
}

func isQualifiedImport(importNode *tree_sitter.Node, code []byte) bool {
	if importNode == nil || importNode.Kind() != "import" {
		return false
	}
	return strings.Contains(nodeText(importNode, code), "qualified")
}

func explicitImportChildren(importNameNode *tree_sitter.Node, code []byte) []string {
	if importNameNode == nil || importNameNode.Kind() != "import_name" {
		return nil
	}

	var childrenNode *tree_sitter.Node
	for i := uint(0); i < importNameNode.NamedChildCount(); i++ {
		child := importNameNode.NamedChild(i)
		if child != nil && child.Kind() == "children" {
			childrenNode = child
			break
		}
	}
	if childrenNode == nil {
		return nil
	}

	childrenText := strings.TrimSpace(nodeText(childrenNode, code))
	if childrenText == "" {
		return nil
	}
	if !strings.HasPrefix(childrenText, "(") || !strings.HasSuffix(childrenText, ")") {
		return nil
	}

	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(childrenText, "("), ")"))
	if inner == "" || inner == ".." {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, part := range strings.Split(inner, ",") {
		name := normalizeName(part)
		if name == "" || name == ".." {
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

func (ctx *moduleParseContext) addExplicitImportChildMapping(childName string, importName string) {
	if childName == "" || importName == "" {
		return
	}
	if _, exists := ctx.explicitChildImportNames[childName]; !exists {
		ctx.explicitChildImportNames[childName] = map[string]struct{}{}
	}
	ctx.explicitChildImportNames[childName][importName] = struct{}{}
}

func (ctx *moduleParseContext) importName(node *tree_sitter.Node) string {
	if node == nil {
		return ""
	}

	for _, field := range []string{"variable", "type", "operator"} {
		if named := node.ChildByFieldName(field); named != nil {
			if name := ctx.nodeTerminalName(named); name != "" {
				return name
			}
		}
	}

	name := ""
	ctx.walkNamedNodes(node, func(n *tree_sitter.Node) {
		if name != "" {
			return
		}
		switch n.Kind() {
		case "variable", "name", "constructor", "qualified", "prefix_id":
			name = ctx.nodeTerminalName(n)
		}
	})
	return name
}

func (ctx *moduleParseContext) appendFunctionDeclaration(node *tree_sitter.Node) {
	name := ctx.functionDeclarationName(node)
	if name == "" {
		return
	}

	ctx.appendDeclaration(name, "function "+name, node)
}

func (ctx *moduleParseContext) appendNamedDeclaration(node *tree_sitter.Node, prefix string) {
	if node == nil {
		return
	}
	nameNode := node.ChildByFieldName("name")
	name := ctx.nodeTerminalName(nameNode)
	if name == "" {
		return
	}

	ctx.appendDeclaration(name, prefix+" "+name, node)
}

func (ctx *moduleParseContext) appendInstanceDeclaration(node *tree_sitter.Node) {
	if node == nil || node.Kind() != "instance" {
		return
	}

	line := int(node.StartPosition().Row) + 1
	col := int(node.StartPosition().Column) + 1
	instanceName := fmt.Sprintf("__instance_%d_%d", line, col)
	instanceDecl := ctx.instanceDeclLabel(node)
	ctx.appendSyntheticDeclaration(instanceName, instanceDecl, line, col, node)
}

func (ctx *moduleParseContext) instanceDeclLabel(node *tree_sitter.Node) string {
	if node == nil {
		return "instance"
	}

	raw := strings.TrimSpace(nodeText(node, ctx.code))
	if raw == "" {
		return "instance"
	}

	firstLine := strings.Split(raw, "\n")[0]
	firstLine = strings.Join(strings.Fields(firstLine), " ")
	firstLine = strings.TrimSpace(strings.TrimSuffix(firstLine, " where"))
	if firstLine == "" {
		return "instance"
	}
	if strings.HasPrefix(firstLine, "instance") {
		return firstLine
	}
	return "instance " + firstLine
}

func (ctx *moduleParseContext) registerSignature(node *tree_sitter.Node) {
	for _, name := range ctx.signatureNames(node) {
		if name == "" {
			continue
		}
		ctx.signatureScopes[name] = append(ctx.signatureScopes[name], node)
	}
}

func (ctx *moduleParseContext) signatureNames(node *tree_sitter.Node) []string {
	if node == nil || node.Kind() != "signature" {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]string, 0)
	add := func(name string) {
		if name == "" {
			return
		}
		if _, exists := seen[name]; exists {
			return
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}

	add(ctx.nodeTerminalName(node.ChildByFieldName("name")))

	if names := node.ChildByFieldName("names"); names != nil {
		for i := uint(0); i < names.NamedChildCount(); i++ {
			add(ctx.nodeTerminalName(names.NamedChild(i)))
		}
	}

	return out
}

func (ctx *moduleParseContext) functionDeclarationName(node *tree_sitter.Node) string {
	if node == nil {
		return ""
	}

	if named := ctx.nodeTerminalName(node.ChildByFieldName("name")); named != "" {
		return named
	}

	if pattern := node.ChildByFieldName("pattern"); pattern != nil {
		if fromPattern := ctx.firstVariableFromPattern(pattern); fromPattern != "" {
			return fromPattern
		}
	}

	if patterns := node.ChildByFieldName("patterns"); patterns != nil {
		for i := uint(0); i < patterns.NamedChildCount(); i++ {
			if fromPattern := ctx.firstVariableFromPattern(patterns.NamedChild(i)); fromPattern != "" {
				return fromPattern
			}
		}
	}

	return ""
}

func (ctx *moduleParseContext) firstVariableFromPattern(pattern *tree_sitter.Node) string {
	name := ""
	ctx.walkNamedNodes(pattern, func(n *tree_sitter.Node) {
		if name != "" {
			return
		}
		if n.Kind() != "variable" {
			return
		}
		name = ctx.nodeTerminalName(n)
	})
	return name
}

func (ctx *moduleParseContext) appendDeclaration(name string, declLabel string, scope *tree_sitter.Node) {
	if name == "" || declLabel == "" || scope == nil {
		return
	}
	ctx.appendSyntheticDeclaration(name, declLabel, int(scope.StartPosition().Row)+1, int(scope.StartPosition().Column)+1, scope)
}

func (ctx *moduleParseContext) appendSyntheticDeclaration(name string, declLabel string, line int, col int, scopes ...*tree_sitter.Node) {
	if name == "" || declLabel == "" {
		return
	}

	if idx, exists := ctx.declIndexByDecl[declLabel]; exists {
		if len(scopes) > 0 {
			ctx.decls[idx].scopes = append(ctx.decls[idx].scopes, scopes...)
		}
		return
	}

	ctx.decls = append(ctx.decls, declaration{
		id:     ctx.nextID,
		name:   name,
		decl:   declLabel,
		line:   line,
		col:    col,
		scopes: append([]*tree_sitter.Node(nil), scopes...),
	})
	ctx.declIndexByDecl[declLabel] = len(ctx.decls) - 1
	ctx.nextID++
}

func (ctx *moduleParseContext) resolveDeclarationDeps() {
	nameToID := ctx.declarationNameIndex()
	explicitChildImportIDs := ctx.explicitChildImportIDIndex()

	pendingExternalByDecl := map[int]map[string]struct{}{}
	externalFirstPos := map[string]struct {
		line int
		col  int
	}{}

	for i := range ctx.decls {
		if strings.HasPrefix(ctx.decls[i].decl, "import ") || strings.HasPrefix(ctx.decls[i].decl, "external ") {
			ctx.decls[i].deps = nil
			continue
		}

		deps := map[int]struct{}{}
		locals := map[string]struct{}{}
		references := make([]string, 0)

		for _, scope := range ctx.decls[i].scopes {
			mergeNameSet(locals, ctx.collectLocalBindings(scope))
			references = append(references, ctx.collectReferenceNames(scope)...)
		}

		for _, sigScope := range ctx.signatureScopes[ctx.decls[i].name] {
			mergeNameSet(locals, ctx.collectLocalBindings(sigScope))
			references = append(references, ctx.collectReferenceNames(sigScope)...)
		}

		pending := map[string]struct{}{}
		for _, refName := range references {
			if refName == "" {
				continue
			}
			if _, isLocal := locals[refName]; isLocal {
				continue
			}
			depID, ok := nameToID[refName]
			if ok {
				if depID != ctx.decls[i].id {
					deps[depID] = struct{}{}
				}
				continue
			}

			if importIDs := explicitChildImportIDs[refName]; len(importIDs) == 1 {
				deps[importIDs[0]] = struct{}{}
				continue
			}

			if !shouldCreateExternalDependency(refName) {
				continue
			}
			pending[refName] = struct{}{}
			if _, exists := externalFirstPos[refName]; !exists {
				externalFirstPos[refName] = struct {
					line int
					col  int
				}{
					line: ctx.decls[i].line,
					col:  ctx.decls[i].col,
				}
			}
		}

		if len(pending) > 0 {
			pendingExternalByDecl[i] = pending
		}
		ctx.decls[i].deps = sortedDepIDs(deps)
	}

	if len(externalFirstPos) == 0 {
		return
	}

	names := make([]string, 0, len(externalFirstPos))
	for name := range externalFirstPos {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		pos := externalFirstPos[name]
		ctx.appendSyntheticDeclaration(name, "external "+name, pos.line, pos.col)
	}

	nameToID = ctx.declarationNameIndex()
	for declIndex, pending := range pendingExternalByDecl {
		deps := map[int]struct{}{}
		for _, depID := range ctx.decls[declIndex].deps {
			deps[depID] = struct{}{}
		}
		for unresolvedName := range pending {
			depID, ok := nameToID[unresolvedName]
			if !ok || depID == ctx.decls[declIndex].id {
				continue
			}
			deps[depID] = struct{}{}
		}
		ctx.decls[declIndex].deps = sortedDepIDs(deps)
	}
}

func sortedDepIDs(deps map[int]struct{}) []int {
	depIDs := make([]int, 0, len(deps))
	for depID := range deps {
		depIDs = append(depIDs, depID)
	}
	sort.Ints(depIDs)
	return depIDs
}

func shouldCreateExternalDependency(name string) bool {
	if name == "" {
		return false
	}
	if isKnownBuiltinName(name) {
		return false
	}
	return isLikelyReferenceIdentifier(name)
}

func isLikelyReferenceIdentifier(name string) bool {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return false
	}
	first := runes[0]
	isLower := first >= 'a' && first <= 'z'
	isUpper := first >= 'A' && first <= 'Z'
	return isLower || isUpper
}

func isKnownBuiltinName(name string) bool {
	switch strings.TrimSpace(name) {
	case
		// Common Prelude functions/operators
		"pure", "return", "fmap", "id", "const", "fst", "snd", "map", "filter", "foldl", "foldr", "null", "elem", "length", "show", "read", "print", "putStr", "putStrLn", "getLine", "error", "undefined", "otherwise", "max", "min", "succ", "pred", "even", "odd", "compare", "fromIntegral", "mod", "div",
		// Common Prelude/base types and classes
		"Int", "Integer", "Float", "Double", "Char", "String", "Bool", "Maybe", "Either", "Ordering", "IO",
		// Common Prelude/base constructors
		"True", "False", "Just", "Nothing", "Left", "Right", "LT", "EQ", "GT":
		return true
	default:
		return false
	}
}

func mergeNameSet(dst map[string]struct{}, src map[string]struct{}) {
	for name := range src {
		dst[name] = struct{}{}
	}
}

func (ctx *moduleParseContext) declarationNameIndex() map[string]int {
	nameToID := map[string]int{}
	for _, d := range ctx.decls {
		if d.name == "" {
			continue
		}
		nameToID[d.name] = d.id
	}
	return nameToID
}

func (ctx *moduleParseContext) importNameIDIndex() map[string][]int {
	index := map[string][]int{}
	for _, d := range ctx.decls {
		if !strings.HasPrefix(d.decl, "import ") {
			continue
		}
		if d.name == "" {
			continue
		}
		index[d.name] = append(index[d.name], d.id)
	}
	for name := range index {
		sort.Ints(index[name])
	}
	return index
}

func (ctx *moduleParseContext) explicitChildImportIDIndex() map[string][]int {
	importNameIDs := ctx.importNameIDIndex()
	childToIDs := map[string][]int{}

	for childName, importNames := range ctx.explicitChildImportNames {
		idSet := map[int]struct{}{}
		for importName := range importNames {
			for _, id := range importNameIDs[importName] {
				idSet[id] = struct{}{}
			}
		}
		if len(idSet) == 0 {
			continue
		}
		ids := make([]int, 0, len(idSet))
		for id := range idSet {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		childToIDs[childName] = ids
	}

	return childToIDs
}

func (ctx *moduleParseContext) collectReferenceNames(root *tree_sitter.Node) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]string, 0)
	add := func(refName string) {
		if refName == "" {
			return
		}
		if _, exists := seen[refName]; exists {
			return
		}
		seen[refName] = struct{}{}
		out = append(out, refName)
	}

	ctx.walkNamedNodes(root, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "variable", "name", "constructor", "operator", "infix_id", "prefix_id":
			if shouldSkipReferenceNode(n) {
				return
			}
			add(ctx.nodeTerminalName(n))
		case "qualified":
			for _, refName := range ctx.qualifiedReferenceNames(n) {
				add(refName)
			}
		}
	})

	return out
}

func shouldSkipReferenceNode(n *tree_sitter.Node) bool {
	if n == nil {
		return true
	}
	parent := n.Parent()
	if parent == nil {
		return false
	}

	switch parent.Kind() {
	case "qualified", "field_name":
		return true
	default:
		return false
	}
}

func (ctx *moduleParseContext) qualifiedReferenceNames(n *tree_sitter.Node) []string {
	if n == nil || n.Kind() != "qualified" {
		return nil
	}

	moduleName := ctx.nodeTerminalName(n.ChildByFieldName("module"))
	if moduleName != "" {
		return []string{moduleName}
	}

	fallback := ctx.nodeTerminalName(n)
	if fallback == "" {
		return nil
	}
	return []string{fallback}
}

func (ctx *moduleParseContext) collectLocalBindings(root *tree_sitter.Node) map[string]struct{} {
	locals := map[string]struct{}{}
	if root == nil {
		return locals
	}

	ctx.walkNamedNodes(root, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "function", "bind":
			ctx.addBindingFromNodeField(locals, n, "name")
			ctx.addPatternBindings(locals, n.ChildByFieldName("pattern"))
			ctx.addPatternBindings(locals, n.ChildByFieldName("patterns"))
			ctx.addPatternBindings(locals, n.ChildByFieldName("parameter"))
			ctx.addBindingsFromLocalBinds(locals, n.ChildByFieldName("binds"))
		case "signature":
			ctx.addBindingFromNodeField(locals, n, "name")
			if names := n.ChildByFieldName("names"); names != nil {
				for i := uint(0); i < names.NamedChildCount(); i++ {
					ctx.addBinding(locals, ctx.nodeTerminalName(names.NamedChild(i)))
				}
			}
		case "lambda":
			ctx.addPatternBindings(locals, n.ChildByFieldName("patterns"))
		case "let", "let_in":
			ctx.addBindingsFromLocalBinds(locals, n.ChildByFieldName("binds"))
		case "alternative", "generator", "pattern_guard":
			ctx.addPatternBindings(locals, n.ChildByFieldName("pattern"))
			ctx.addPatternBindings(locals, n.ChildByFieldName("patterns"))
		case "as":
			ctx.addPatternBindings(locals, n.ChildByFieldName("bind"))
		case "forall", "forall_required":
			ctx.addPatternBindings(locals, n.ChildByFieldName("variables"))
		case "type_param", "type_params", "quantified_variables":
			ctx.addTypeParamBindings(locals, n)
		}
	})

	return locals
}

func (ctx *moduleParseContext) addBindingsFromLocalBinds(dst map[string]struct{}, localBinds *tree_sitter.Node) {
	if localBinds == nil || localBinds.Kind() != "local_binds" {
		return
	}

	ctx.walkNamedNodes(localBinds, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "function", "bind":
			ctx.addBinding(dst, ctx.functionDeclarationName(n))
		case "signature":
			for _, name := range ctx.signatureNames(n) {
				ctx.addBinding(dst, name)
			}
		}
	})
}

func (ctx *moduleParseContext) addBindingFromNodeField(dst map[string]struct{}, node *tree_sitter.Node, field string) {
	if node == nil {
		return
	}
	ctx.addBinding(dst, ctx.nodeTerminalName(node.ChildByFieldName(field)))
}

func (ctx *moduleParseContext) addPatternBindings(dst map[string]struct{}, pattern *tree_sitter.Node) {
	if pattern == nil {
		return
	}

	ctx.walkNamedNodes(pattern, func(n *tree_sitter.Node) {
		if n.Kind() != "variable" {
			return
		}
		ctx.addBinding(dst, ctx.nodeTerminalName(n))
	})
}

func (ctx *moduleParseContext) addTypeParamBindings(dst map[string]struct{}, typeParam *tree_sitter.Node) {
	if typeParam == nil {
		return
	}

	ctx.walkNamedNodes(typeParam, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "variable", "name":
			ctx.addBinding(dst, ctx.nodeTerminalName(n))
		}
	})
}

func (ctx *moduleParseContext) addBinding(dst map[string]struct{}, name string) {
	if name == "" {
		return
	}
	dst[name] = struct{}{}
}

func (ctx *moduleParseContext) nodeTerminalName(n *tree_sitter.Node) string {
	if n == nil {
		return ""
	}

	switch n.Kind() {
	case "qualified":
		if id := n.ChildByFieldName("id"); id != nil {
			if terminal := ctx.nodeTerminalName(id); terminal != "" {
				return terminal
			}
		}
		return terminalQualifiedName(nodeText(n, ctx.code))
	case "module":
		return terminalModuleName(nodeText(n, ctx.code))
	}

	text := nodeText(n, ctx.code)
	if text == "" {
		return ""
	}

	if n.Kind() == "prefix_id" || n.Kind() == "infix_id" {
		if n.NamedChildCount() > 0 {
			if terminal := ctx.nodeTerminalName(n.NamedChild(0)); terminal != "" {
				return terminal
			}
		}
	}

	return normalizeName(text)
}

func nodeText(n *tree_sitter.Node, code []byte) string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.Utf8Text(code))
}

func normalizeName(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.Trim(raw, "()")
	raw = strings.Trim(raw, "`")
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	if strings.Contains(raw, ".") {
		parts := strings.Split(raw, ".")
		raw = strings.TrimSpace(parts[len(parts)-1])
	}

	return raw
}

func terminalQualifiedName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	raw = strings.Trim(raw, "()")
	parts := strings.Split(raw, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		if part := normalizeName(parts[i]); part != "" {
			return part
		}
	}
	return ""
}

func terminalModuleName(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		if part := strings.TrimSpace(parts[i]); part != "" {
			return part
		}
	}
	return ""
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
