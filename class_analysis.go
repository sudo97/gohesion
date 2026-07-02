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

type classAnalysisContext struct {
	code   []byte
	cursor *tree_sitter.TreeCursor
}

func newClassAnalysisContext(root *tree_sitter.Node, code []byte) *classAnalysisContext {
	return &classAnalysisContext{
		code:   code,
		cursor: root.Walk(),
	}
}

type classMemberContext struct {
	code      []byte
	cursor    *tree_sitter.TreeCursor
	className string
	nextID    int
	members   []classMember
	seenNames map[string]struct{}
}

func newClassMemberContext(classDecl *tree_sitter.Node, className string, code []byte) *classMemberContext {
	return &classMemberContext{
		code:      code,
		cursor:    classDecl.Walk(),
		className: className,
		nextID:    1,
		members:   make([]classMember, 0),
		seenNames: map[string]struct{}{},
	}
}

func (ctx *classMemberContext) add(name string, decl string, scope *tree_sitter.Node, line int, col int) {
	if name == "" {
		return
	}
	if _, exists := ctx.seenNames[name]; exists {
		return
	}

	ctx.seenNames[name] = struct{}{}
	ctx.members = append(ctx.members, classMember{
		id:   ctx.nextID,
		name: name,
		entry: Entry{
			Id:   ctx.nextID,
			Decl: decl,
			Line: line,
			Col:  col,
		},
		scope: scope,
	})
	ctx.nextID++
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

	analysisCtx := newClassAnalysisContext(root, code)
	classes := analysisCtx.extractTopLevelClasses(root)
	analyses := make([]ClassAnalysis, 0, len(classes))

	for _, c := range classes {
		memberCtx := newClassMemberContext(c.node, c.name, code)
		memberCtx.extractClassMembers(c.node)
		memberCtx.resolveClassMemberDeps()
		entries := memberCtx.entries()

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

func (ctx *classAnalysisContext) extractTopLevelClasses(root *tree_sitter.Node) []classNode {
	classes := make([]classNode, 0)
	for i := uint(0); i < root.NamedChildCount(); i++ {
		ctx.collectClassFromNode(root.NamedChild(i), &classes)
	}
	return classes
}

func (ctx *classAnalysisContext) collectClassFromNode(node *tree_sitter.Node, classes *[]classNode) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "export_statement":
		for i := uint(0); i < node.NamedChildCount(); i++ {
			ctx.collectClassFromNode(node.NamedChild(i), classes)
		}
	case "class_declaration":
		name := nodeName(node.ChildByFieldName("name"), ctx.code)
		if name == "" {
			return
		}
		*classes = append(*classes, classNode{name: name, node: node})
	}
}

func (ctx *classMemberContext) entries() []Entry {
	entries := make([]Entry, 0, len(ctx.members))
	for _, member := range ctx.members {
		entries = append(entries, member.entry)
	}
	return entries
}

func (ctx *classMemberContext) extractClassMembers(classDecl *tree_sitter.Node) {
	body := ctx.classBodyNode(classDecl)
	if body == nil {
		return
	}

	for i := uint(0); i < body.NamedChildCount(); i++ {
		ctx.appendClassMemberFromNode(body.NamedChild(i))
	}
}

func (ctx *classMemberContext) classBodyNode(classDecl *tree_sitter.Node) *tree_sitter.Node {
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

func (ctx *classMemberContext) appendClassMemberFromNode(node *tree_sitter.Node) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "method_definition":
		ctx.appendMethodMember(node)
	case "public_field_definition", "field_definition", "property_definition":
		ctx.appendFieldMember(node)
	}
}

func (ctx *classMemberContext) appendMethodMember(methodNode *tree_sitter.Node) {
	name := nodeName(methodNode.ChildByFieldName("name"), ctx.code)
	if name == "" {
		return
	}

	if name == "constructor" {
		ctx.appendConstructorMembers(methodNode)
		return
	}

	ctx.add(
		name,
		"method "+name,
		methodNode,
		int(methodNode.StartPosition().Row)+1,
		int(methodNode.StartPosition().Column)+1,
	)
}

func (ctx *classMemberContext) appendConstructorMembers(constructorNode *tree_sitter.Node) {
	for _, field := range ctx.extractConstructorParameterProperties(constructorNode) {
		ctx.add(field.name, "field "+field.name, constructorNode, field.line, field.col)
	}

	ctx.add(
		"constructor",
		"constructor",
		constructorNode,
		int(constructorNode.StartPosition().Row)+1,
		int(constructorNode.StartPosition().Column)+1,
	)
}

func (ctx *classMemberContext) appendFieldMember(fieldNode *tree_sitter.Node) {
	name := nodeName(fieldNode.ChildByFieldName("name"), ctx.code)
	ctx.add(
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

func (ctx *classMemberContext) extractConstructorParameterProperties(method *tree_sitter.Node) []parameterPropertyField {
	params := ctx.constructorParameters(method)
	if params == nil {
		return nil
	}

	fields := make([]parameterPropertyField, 0)
	seen := map[string]struct{}{}

	for i := uint(0); i < params.NamedChildCount(); i++ {
		param := params.NamedChild(i)
		if !ctx.isParameterProperty(param) {
			continue
		}
		ctx.appendParameterPropertyFields(&fields, seen, param)
	}

	return fields
}

func (ctx *classMemberContext) constructorParameters(method *tree_sitter.Node) *tree_sitter.Node {
	if method == nil {
		return nil
	}
	if nodeName(method.ChildByFieldName("name"), ctx.code) != "constructor" {
		return nil
	}
	return method.ChildByFieldName("parameters")
}

func (ctx *classMemberContext) appendParameterPropertyFields(fields *[]parameterPropertyField, seen map[string]struct{}, param *tree_sitter.Node) {
	if param == nil {
		return
	}

	pattern := param.ChildByFieldName("pattern")
	if pattern == nil {
		return
	}

	for _, paramName := range ctx.collectBindingIdentifiers(pattern) {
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

func (ctx *classMemberContext) isParameterProperty(param *tree_sitter.Node) bool {
	if param == nil {
		return false
	}

	if hasNamedChildKind(param, "accessibility_modifier") {
		return true
	}

	raw := strings.TrimSpace(param.Utf8Text(ctx.code))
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

func (ctx *classMemberContext) resolveClassMemberDeps() {
	nameToID := ctx.classMemberNameIndex()

	for i := range ctx.members {
		refs := ctx.classMemberReferenceNames(ctx.members[i])
		ctx.members[i].entry.Deps = depIDsForRefs(refs, ctx.members[i].id, nameToID)
	}
}

func (ctx *classMemberContext) classMemberNameIndex() map[string]int {
	nameToID := map[string]int{}
	for _, member := range ctx.members {
		if _, exists := nameToID[member.name]; !exists {
			nameToID[member.name] = member.id
		}
	}
	return nameToID
}

func (ctx *classMemberContext) classMemberReferenceNames(member classMember) []string {
	refs := ctx.collectClassMemberReferences(member.scope)
	if member.name != "constructor" {
		return refs
	}

	for _, field := range ctx.extractConstructorParameterProperties(member.scope) {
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

func (ctx *classMemberContext) collectClassMemberReferences(root *tree_sitter.Node) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	refs := make([]string, 0)

	ctx.walkNamedNodes(root, func(n *tree_sitter.Node) {
		name, ok := ctx.referencedClassMemberName(n)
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

func (ctx *classMemberContext) referencedClassMemberName(node *tree_sitter.Node) (string, bool) {
	if node == nil || !isMemberExpressionNode(node.Kind()) {
		return "", false
	}

	obj := node.ChildByFieldName("object")
	if !ctx.isThisOrClassRef(obj) {
		return "", false
	}

	name := nodeName(node.ChildByFieldName("property"), ctx.code)
	if name == "" {
		return "", false
	}

	return name, true
}

func isMemberExpressionNode(kind string) bool {
	return kind == "member_expression" || kind == "optional_member_expression"
}

func (ctx *classMemberContext) isThisOrClassRef(node *tree_sitter.Node) bool {
	if node == nil {
		return false
	}

	objName := strings.TrimSpace(node.Utf8Text(ctx.code))
	return objName == "this" || objName == ctx.className
}

func (ctx *classMemberContext) collectBindingIdentifiers(root *tree_sitter.Node) []string {
	return ctx.collectNamesByKind(root, func(kind string) bool {
		return kind == "identifier"
	})
}

func (ctx *classMemberContext) collectNamesByKind(root *tree_sitter.Node, includeKind func(string) bool) []string {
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

func (ctx *classMemberContext) walkNamedNodes(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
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
