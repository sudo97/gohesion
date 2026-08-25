package golang

import (
	"fmt"
	"sort"

	"gohesion/core"
	"gohesion/frontend"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_go "github.com/tree-sitter/tree-sitter-go/bindings/go"
)

type goDecl struct {
	id           int
	name         string
	label        string
	line         int
	col          int
	node         *tree_sitter.Node
	code         []byte
	isMethod     bool
	receiverType string
	deps         []int
}

// analyzePackage parses every file of a Go package into one declaration graph.
// Nodes are the package-level declarations (funcs, methods, types, consts, vars)
// unioned across files; edges connect A to B when B's name appears in A's
// signature or body, plus every method to its receiver type. Imports are not
// nodes, so cross-package selectors resolve to nothing and drop out.
func analyzePackage(files []frontend.SourceFile) ([]core.Entry, error) {
	parser := tree_sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_go.Language())); err != nil {
		return nil, err
	}

	// tree-sitter nodes stay valid only while their tree is alive, so keep every
	// tree open until all reference resolution is done.
	var trees []*tree_sitter.Tree
	defer func() {
		for _, tree := range trees {
			tree.Close()
		}
	}()

	builder := &packageBuilder{nextID: 1}
	for _, file := range files {
		code := []byte(file.Src)
		tree := parser.Parse(code, nil)
		if tree == nil {
			return nil, fmt.Errorf("failed to parse %q", file.Path)
		}
		trees = append(trees, tree)

		root := tree.RootNode()
		if root == nil {
			return nil, fmt.Errorf("parsed tree for %q has no root", file.Path)
		}
		builder.extractFile(root, code)
	}

	nameToIDs := declarationNameIndex(builder.decls)
	for _, decl := range builder.decls {
		decl.deps = resolveDeclDeps(decl, nameToIDs)
	}
	return builder.entries(), nil
}

// packageBuilder accumulates the package-level declarations across a package's
// files, giving each a unique id. `code` holds the source of the file currently
// being extracted.
type packageBuilder struct {
	decls  []*goDecl
	nextID int
	code   []byte
}

// declInfo describes one declaration to record, bundling the fields add needs.
type declInfo struct {
	name     string
	label    string
	scope    *tree_sitter.Node
	posNode  *tree_sitter.Node
	isMethod bool
	receiver string
}

func (b *packageBuilder) entries() []core.Entry {
	entries := make([]core.Entry, 0, len(b.decls))
	for _, decl := range b.decls {
		entries = append(entries, core.Entry{
			Id:   decl.id,
			Decl: decl.label,
			Line: decl.line,
			Col:  decl.col,
			Deps: decl.deps,
		})
	}
	return entries
}

func (b *packageBuilder) extractFile(root *tree_sitter.Node, code []byte) {
	b.code = code
	for i := uint(0); i < root.NamedChildCount(); i++ {
		b.extractDeclaration(root.NamedChild(i))
	}
}

func (b *packageBuilder) extractDeclaration(node *tree_sitter.Node) {
	switch node.Kind() {
	case "function_declaration":
		b.addFunction(node)
	case "method_declaration":
		b.addMethod(node)
	case "type_declaration":
		b.addTypes(node)
	case "const_declaration":
		b.addValues(node, "const")
	case "var_declaration":
		b.addValues(node, "var")
	}
}

func (b *packageBuilder) addFunction(node *tree_sitter.Node) {
	name := fieldText(node, "name", b.code)
	b.add(declInfo{name: name, label: "func " + name, scope: node, posNode: node.ChildByFieldName("name")})
}

func (b *packageBuilder) addMethod(node *tree_sitter.Node) {
	name := fieldText(node, "name", b.code)
	receiver := receiverBaseType(node, b.code)
	b.add(declInfo{
		name:     name,
		label:    methodLabel(name, receiver),
		scope:    node,
		posNode:  node.ChildByFieldName("name"),
		isMethod: true,
		receiver: receiver,
	})
}

func methodLabel(name string, receiver string) string {
	if receiver == "" {
		return "method " + name
	}
	return "method (" + receiver + ") " + name
}

func (b *packageBuilder) addTypes(node *tree_sitter.Node) {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		spec := node.NamedChild(i)
		if spec.Kind() != "type_spec" && spec.Kind() != "type_alias" {
			continue
		}
		name := fieldText(spec, "name", b.code)
		b.add(declInfo{name: name, label: "type " + name, scope: spec, posNode: spec.ChildByFieldName("name")})
	}
}

func (b *packageBuilder) addValues(node *tree_sitter.Node, kind string) {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		b.addSpecNames(node.NamedChild(i), kind)
	}
}

// addSpecNames turns each declared name in a const/var spec into its own node
// (handles grouped `const ( … )` blocks and `var a, b = …`).
func (b *packageBuilder) addSpecNames(spec *tree_sitter.Node, kind string) {
	for i := uint(0); i < spec.NamedChildCount(); i++ {
		child := spec.NamedChild(i)
		if child.Kind() != "identifier" {
			continue // types and value expressions are not names
		}
		name := child.Utf8Text(b.code)
		b.add(declInfo{name: name, label: kind + " " + name, scope: spec, posNode: child})
	}
}

func (b *packageBuilder) add(info declInfo) {
	position := info.posNode
	if position == nil {
		position = info.scope
	}
	pos := position.StartPosition()

	b.decls = append(b.decls, &goDecl{
		id:           b.nextID,
		name:         info.name,
		label:        info.label,
		line:         int(pos.Row) + 1,
		col:          int(pos.Column) + 1,
		node:         info.scope,
		code:         b.code,
		isMethod:     info.isMethod,
		receiverType: info.receiver,
	})
	b.nextID++
}

// declarationNameIndex maps a referenceable package-level name to the ids that
// declare it. It is usually one id per name, but build tags are ignored, so a
// name can have several build-variant declarations; a reference links to all of
// them. Methods are excluded: they are reachable only through a receiver, never
// a bare name, so they never resolve as a dependency target.
func declarationNameIndex(decls []*goDecl) map[string][]int {
	nameToIDs := map[string][]int{}
	for _, decl := range decls {
		if decl.isMethod || decl.name == "" {
			continue
		}
		nameToIDs[decl.name] = append(nameToIDs[decl.name], decl.id)
	}
	return nameToIDs
}

func resolveDeclDeps(decl *goDecl, nameToIDs map[string][]int) []int {
	deps := depSet{self: decl.id, ids: map[int]struct{}{}}

	locals := collectLocalBindings(decl.node, decl.code)
	for _, ref := range collectReferenceNames(decl.node, decl.code) {
		if ref != decl.name && !locals[ref] {
			deps.addName(ref, nameToIDs)
		}
	}

	// A method is always connected to its receiver type ("" is a harmless no-op).
	if decl.isMethod {
		deps.addName(decl.receiverType, nameToIDs)
	}

	return deps.sorted()
}

// depSet collects unique dependency ids, ignoring self-references and names that
// are not package-level declarations.
type depSet struct {
	self int
	ids  map[int]struct{}
}

func (d depSet) addName(name string, nameToIDs map[string][]int) {
	for _, id := range nameToIDs[name] {
		if id != d.self {
			d.ids[id] = struct{}{}
		}
	}
}

func (d depSet) sorted() []int {
	ids := make([]int, 0, len(d.ids))
	for id := range d.ids {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func fieldText(node *tree_sitter.Node, field string, code []byte) string {
	child := node.ChildByFieldName(field)
	if child == nil {
		return ""
	}
	return child.Utf8Text(code)
}

// receiverBaseType returns the base type name of a method receiver, unwrapping
// pointer and generic wrappers (e.g. `*Stack[T]` -> "Stack").
func receiverBaseType(method *tree_sitter.Node, code []byte) string {
	receiver := method.ChildByFieldName("receiver")
	if receiver == nil {
		return ""
	}
	if base := firstNodeOfKind(receiver, "type_identifier"); base != nil {
		return base.Utf8Text(code)
	}
	return ""
}

func firstNodeOfKind(node *tree_sitter.Node, kind string) *tree_sitter.Node {
	if node.Kind() == kind {
		return node
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		if found := firstNodeOfKind(node.NamedChild(i), kind); found != nil {
			return found
		}
	}
	return nil
}

// collectReferenceNames gathers every identifier and type name used anywhere in
// a declaration's subtree (its own name and locals are filtered by the caller).
// Selector fields like the `Println` in `fmt.Println` are `field_identifier`s
// and are intentionally not collected.
func collectReferenceNames(node *tree_sitter.Node, code []byte) []string {
	var names []string
	var walk func(n *tree_sitter.Node)
	walk = func(n *tree_sitter.Node) {
		if kind := n.Kind(); kind == "identifier" || kind == "type_identifier" {
			names = append(names, n.Utf8Text(code))
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i))
		}
	}
	walk(node)
	return names
}

// collectLocalBindings gathers names introduced locally within a declaration
// (parameters, receivers, results, type params, and locals from `:=`, `var`,
// `const`, and `range`), so references to them are not mistaken for edges to
// package-level declarations of the same name.
// Bindings are only counted as shadowing when they sit at scope depth 0 — the
// statement list of the declaration's own function. A `:=` inside an `if`, a
// `for`, or a bare block is scoped to that statement, so counting it as a shadow
// for the whole declaration drops real references to a package-level name of the
// same spelling.
func collectLocalBindings(node *tree_sitter.Node, code []byte) map[string]bool {
	locals := map[string]bool{}
	var walk func(n *tree_sitter.Node, depth int)
	walk = func(n *tree_sitter.Node, depth int) {
		addLocalBindings(n, depth, code, locals)
		childDepth := childScopeDepth(n, depth)
		for i := uint(0); i < n.NamedChildCount(); i++ {
			walk(n.NamedChild(i), childDepth)
		}
	}
	walk(node, 0)
	return locals
}

// childScopeDepth reports the scope depth a node's children sit at, measured from
// the nearest enclosing function. A function body resets the depth because it
// starts a fresh statement list; every other scope-introducing statement nests one
// level deeper.
func childScopeDepth(node *tree_sitter.Node, depth int) int {
	if isFunctionBodyBlock(node) {
		return 0
	}
	if introducesScope(node.Kind()) {
		return depth + 1
	}
	return depth
}

func isFunctionBodyBlock(node *tree_sitter.Node) bool {
	if node.Kind() != "block" {
		return false
	}
	parent := node.Parent()
	return parent != nil && isFunctionLikeKind(parent.Kind())
}

func isFunctionLikeKind(kind string) bool {
	switch kind {
	case "function_declaration", "method_declaration", "func_literal":
		return true
	default:
		return false
	}
}

func introducesScope(kind string) bool {
	switch kind {
	case "block", "if_statement", "for_statement", "expression_switch_statement", "type_switch_statement", "select_statement":
		return true
	default:
		return false
	}
}

func addLocalBindings(node *tree_sitter.Node, depth int, code []byte, into map[string]bool) {
	switch node.Kind() {
	case "parameter_list", "type_parameter_list":
		// Parameters shadow throughout their function wherever that function
		// appears, so they are not depth-gated.
		collectIdentifiers(node, code, into)
	case "short_var_declaration", "range_clause":
		if depth > 0 {
			return
		}
		if left := node.ChildByFieldName("left"); left != nil {
			collectIdentifiers(left, code, into)
		}
	case "var_spec", "const_spec":
		if depth > 0 {
			return
		}
		collectDirectIdentifiers(node, code, into)
	}
}

func collectIdentifiers(node *tree_sitter.Node, code []byte, into map[string]bool) {
	if node.Kind() == "identifier" {
		into[node.Utf8Text(code)] = true
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		collectIdentifiers(node.NamedChild(i), code, into)
	}
}

func collectDirectIdentifiers(node *tree_sitter.Node, code []byte, into map[string]bool) {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child.Kind() == "identifier" {
			into[child.Utf8Text(code)] = true
		}
	}
}
