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

	cursor := root.Walk()
	decls := extractModuleDeclarations(root, cursor, code)
	resolveDeclarationDeps(decls, cursor, code)
	return declarationsToEntries(decls), nil
}

func resolveDeclarationDeps(decls []declaration, cursor *tree_sitter.TreeCursor, code []byte) {
	nameToID := declarationNameIndex(decls)
	for i := range decls {
		deps := map[int]struct{}{}
		localBindings := collectLocalBindings(decls[i].scope, cursor, code)

		for _, identifier := range collectIdentifierNames(decls[i].scope, cursor, code) {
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
}

func declarationNameIndex(decls []declaration) map[string]int {
	nameToID := map[string]int{}
	for i := range decls {
		nameToID[decls[i].name] = decls[i].id
	}
	return nameToID
}

func declarationsToEntries(decls []declaration) []Entry {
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
	return entries
}

func extractModuleDeclarations(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) []declaration {
	decls := make([]declaration, 0)
	nextID := 1

	for _, ch := range root.NamedChildren(cursor) {
		extractTopLevelDeclaration(&ch, cursor, code, &decls, &nextID)
	}

	return decls
}

func extractTopLevelDeclaration(node *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "export_statement":
		extractExportedTopLevelDeclarations(node, cursor, code, decls, nextID)
		return
	case "import_statement":
		appendImportDeclarations(node, cursor, code, decls, nextID)
		return
	case "lexical_declaration":
		appendConstDeclarations(node, cursor, code, decls, nextID)
		return
	}

	if declPrefix, ok := namedDeclarationPrefix(node.Kind()); ok {
		appendNamedDeclaration(node, code, declPrefix, decls, nextID)
	}
}

func extractExportedTopLevelDeclarations(node *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	for _, ch := range node.NamedChildren(cursor) {
		extractTopLevelDeclaration(&ch, cursor, code, decls, nextID)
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

func appendImportDeclarations(node *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	if node == nil || node.Kind() != "import_statement" {
		return
	}

	importClause := childByKindOrField(node, cursor, "clause", "import_clause")
	if importClause == nil {
		return
	}

	appendDefaultImportDeclaration(importClause, cursor, code, decls, nextID)
	appendNamespaceImportDeclaration(importClause, cursor, code, decls, nextID)
	appendNamedImportDeclarations(importClause, cursor, code, decls, nextID)
}

func appendDefaultImportDeclaration(importClause *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	for _, child := range importClause.NamedChildren(cursor) {
		if child.Kind() != "identifier" {
			continue
		}
		appendImportDeclarationForName(nodeName(&child, code), &child, decls, nextID)
		return
	}
}

func appendNamespaceImportDeclaration(importClause *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	ns := childByKindOrField(importClause, cursor, "namespace_import", "namespace_import")
	if ns == nil {
		return
	}

	for _, child := range ns.NamedChildren(cursor) {
		if child.Kind() != "identifier" {
			continue
		}
		appendImportDeclarationForName(nodeName(&child, code), &child, decls, nextID)
		return
	}
	for i := uint(0); i < ns.NamedChildCount(); i++ {
	}
}

func appendNamedImportDeclarations(importClause *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	namedImports := childByKindOrField(importClause, cursor, "named_imports", "named_imports")
	if namedImports == nil {
		return
	}

	for _, spec := range namedImports.NamedChildren(cursor) {
		if spec.Kind() != "import_specifier" {
			continue
		}

		alias := nodeName(spec.ChildByFieldName("alias"), code)
		if alias != "" {
			appendImportDeclarationForName(alias, &spec, decls, nextID)
			continue
		}

		name := nodeName(spec.ChildByFieldName("name"), code)
		appendImportDeclarationForName(name, &spec, decls, nextID)
	}
}

func appendImportDeclarationForName(name string, scope *tree_sitter.Node, decls *[]declaration, nextID *int) {
	if name == "" {
		return
	}

	*decls = append(*decls, declaration{
		id:    *nextID,
		name:  name,
		decl:  "import " + name,
		line:  int(scope.StartPosition().Row) + 1,
		col:   int(scope.StartPosition().Column) + 1,
		scope: scope,
	})
	*nextID = *nextID + 1
}

func childByKindOrField(node *tree_sitter.Node, cursor *tree_sitter.TreeCursor, fieldName string, kind string) *tree_sitter.Node {
	if node == nil {
		return nil
	}
	if byField := node.ChildByFieldName(fieldName); byField != nil {
		return byField
	}

	for _, child := range node.NamedChildren(cursor) {
		if child.Kind() == kind {
			return &child
		}
	}
	return nil
}

func appendConstDeclarations(node *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	if !isConstLexicalDeclaration(node, code) {
		return
	}

	for _, declarator := range node.NamedChildren(cursor) {
		if declarator.Kind() != "variable_declarator" {
			continue
		}
		appendConstDeclaratorDeclarations(&declarator, cursor, code, decls, nextID)
	}
}

func isConstLexicalDeclaration(node *tree_sitter.Node, code []byte) bool {
	if node == nil || node.Kind() != "lexical_declaration" {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(node.Utf8Text(code)), "const")
}

func appendConstDeclaratorDeclarations(declarator *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, decls *[]declaration, nextID *int) {
	nameNode := declarator.ChildByFieldName("name")
	if nameNode == nil {
		return
	}

	for _, name := range extractDeclaratorBindingNames(nameNode, cursor, code) {
		if name == "" {
			continue
		}

		*decls = append(*decls, declaration{
			id:    *nextID,
			name:  name,
			decl:  "const " + name,
			line:  int(declarator.StartPosition().Row) + 1,
			col:   int(declarator.StartPosition().Column) + 1,
			scope: declarator,
		})
		*nextID = *nextID + 1
	}
}

func extractDeclaratorBindingNames(nameNode *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) []string {
	bindingNames := collectBindingIdentifiers(nameNode, cursor, code)
	if len(bindingNames) > 0 {
		return bindingNames
	}

	fallback := strings.TrimSpace(nameNode.Utf8Text(code))
	if fallback == "" {
		return nil
	}

	return []string{fallback}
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

func collectIdentifierNames(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) []string {
	return collectNamesByKind(root, cursor, code, func(kind string) bool {
		return kind == "identifier" || kind == "type_identifier"
	})
}

func collectBindingIdentifiers(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) []string {
	return collectNamesByKind(root, cursor, code, func(kind string) bool {
		return kind == "identifier"
	})
}

func collectNamesByKind(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte, includeKind func(string) bool) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	out := []string{}

	walkNamedNodes(root, cursor, func(n *tree_sitter.Node) {
		if !includeKind(n.Kind()) {
			return
		}

		name := strings.TrimSpace(n.Utf8Text(code))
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

func collectLocalBindings(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) map[string]struct{} {
	locals := map[string]struct{}{}
	if root == nil {
		return locals
	}

	walkNamedNodes(root, cursor, func(n *tree_sitter.Node) {
		switch n.Kind() {
		case "variable_declarator":
			addBindingNames(locals, n.ChildByFieldName("name"), cursor, code)
		default:
			if isFunctionLikeNode(n.Kind()) {
				addFunctionParameterBindingNames(locals, n, cursor, code)
			}
		}
	})

	return locals
}

func addFunctionParameterBindingNames(dst map[string]struct{}, fn *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) {
	if fn == nil {
		return
	}

	if params := fn.ChildByFieldName("parameters"); params != nil {
		for _, param := range params.NamedChildren(cursor) {
			if pattern := param.ChildByFieldName("pattern"); pattern != nil {
				addBindingNames(dst, pattern, cursor, code)
				continue
			}

			if name := param.ChildByFieldName("name"); name != nil {
				addBindingNames(dst, name, cursor, code)
				continue
			}

			if isBindingPatternKind(param.Kind()) {
				addBindingNames(dst, &param, cursor, code)
			}
		}
	}

	if singleParam := fn.ChildByFieldName("parameter"); singleParam != nil {
		addBindingNames(dst, singleParam, cursor, code)
	}
}

func addBindingNames(dst map[string]struct{}, root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, code []byte) {
	for _, name := range collectBindingIdentifiers(root, cursor, code) {
		dst[name] = struct{}{}
	}
}

func walkNamedNodes(root *tree_sitter.Node, cursor *tree_sitter.TreeCursor, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	stack := []*tree_sitter.Node{root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == nil {
			continue
		}

		visit(n)

		for _, child := range n.NamedChildren(cursor) {
			stack = append(stack, &child)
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
