package php

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	"ts-cohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

type ClassAnalysis struct {
	ClassName string
	Members   []core.Entry
	Islands   core.Islands
	Seams     []core.Islands
}

func (c ClassAnalysis) Cohesion() float64 {
	return c.Islands.Cohesion()
}

type classMember struct {
	id    int
	name  string
	entry core.Entry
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
		entry: core.Entry{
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
	tree, code, err := parsePHPTree(src)
	if err != nil {
		return nil, err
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

		islands := core.GroupIslands(entries)
		seams := make([]core.Islands, 0)
		for _, island := range islands {
			seams = append(seams, core.FindEdgeSeams(island, maxCutSize, minClusterSize)...)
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
	case "namespace_definition":
		if body := node.ChildByFieldName("body"); body != nil {
			ctx.collectClassFromNode(body, classes)
			return
		}
		for i := uint(0); i < node.NamedChildCount(); i++ {
			child := node.NamedChild(i)
			if child == nil || child.Kind() == "namespace_name" {
				continue
			}
			ctx.collectClassFromNode(child, classes)
		}
	case "compound_statement":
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

func (ctx *classMemberContext) entries() []core.Entry {
	entries := make([]core.Entry, 0, len(ctx.members))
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
		if child != nil && child.Kind() == "declaration_list" {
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
	case "method_declaration":
		ctx.appendMethodMember(node)
	case "property_declaration":
		ctx.appendPropertyMembers(node)
	}
}

func (ctx *classMemberContext) appendMethodMember(methodNode *tree_sitter.Node) {
	name := nodeName(methodNode.ChildByFieldName("name"), ctx.code)
	if name == "" {
		return
	}

	if strings.EqualFold(name, "__construct") {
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

func (ctx *classMemberContext) appendPropertyMembers(propertyNode *tree_sitter.Node) {
	if propertyNode == nil || propertyNode.Kind() != "property_declaration" {
		return
	}

	for i := uint(0); i < propertyNode.NamedChildCount(); i++ {
		element := propertyNode.NamedChild(i)
		if element == nil || element.Kind() != "property_element" {
			continue
		}
		name := nodeName(element.ChildByFieldName("name"), ctx.code)
		ctx.add(
			name,
			"field "+name,
			element,
			int(element.StartPosition().Row)+1,
			int(element.StartPosition().Column)+1,
		)
	}
}

type promotedField struct {
	name string
	line int
	col  int
}

func (ctx *classMemberContext) appendConstructorMembers(constructorNode *tree_sitter.Node) {
	for _, field := range ctx.extractConstructorPromotedFields(constructorNode) {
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

func (ctx *classMemberContext) extractConstructorPromotedFields(method *tree_sitter.Node) []promotedField {
	params := ctx.constructorParameters(method)
	if params == nil {
		return nil
	}

	fields := make([]promotedField, 0)
	seen := map[string]struct{}{}
	for i := uint(0); i < params.NamedChildCount(); i++ {
		param := params.NamedChild(i)
		if param == nil || param.Kind() != "property_promotion_parameter" {
			continue
		}

		nameNode := param.ChildByFieldName("name")
		name := nodeName(nameNode, ctx.code)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}

		seen[name] = struct{}{}
		line, col := int(param.StartPosition().Row)+1, int(param.StartPosition().Column)+1
		if nameNode != nil {
			line, col = int(nameNode.StartPosition().Row)+1, int(nameNode.StartPosition().Column)+1
		}

		fields = append(fields, promotedField{name: name, line: line, col: col})
	}

	return fields
}

func (ctx *classMemberContext) constructorParameters(method *tree_sitter.Node) *tree_sitter.Node {
	if method == nil {
		return nil
	}
	if !strings.EqualFold(nodeName(method.ChildByFieldName("name"), ctx.code), "__construct") {
		return nil
	}
	return method.ChildByFieldName("parameters")
}

func (ctx *classMemberContext) resolveClassMemberDeps() {
	nameToID := ctx.classMemberNameIndex()
	idToMemberIndex := map[int]int{}
	for i := range ctx.members {
		idToMemberIndex[ctx.members[i].id] = i
	}

	depSets := make([]map[int]struct{}, len(ctx.members))
	sharedTypeRefMembers := map[string]map[int]struct{}{}

	for i := range ctx.members {
		depSets[i] = map[int]struct{}{}

		refs := ctx.classMemberReferenceNames(ctx.members[i])
		for _, depID := range depIDsForRefs(refs, ctx.members[i].id, nameToID) {
			depSets[i][depID] = struct{}{}
		}

		for _, extRef := range ctx.externalTypeLikeReferences(ctx.members[i].scope) {
			if _, exists := sharedTypeRefMembers[extRef]; !exists {
				sharedTypeRefMembers[extRef] = map[int]struct{}{}
			}
			sharedTypeRefMembers[extRef][ctx.members[i].id] = struct{}{}
		}
	}

	for _, membersByID := range sharedTypeRefMembers {
		if len(membersByID) < 2 {
			continue
		}

		memberIDs := make([]int, 0, len(membersByID))
		for memberID := range membersByID {
			memberIDs = append(memberIDs, memberID)
		}
		sort.Ints(memberIDs)

		for _, fromID := range memberIDs {
			fromIndex, ok := idToMemberIndex[fromID]
			if !ok {
				continue
			}
			for _, toID := range memberIDs {
				if fromID == toID {
					continue
				}
				depSets[fromIndex][toID] = struct{}{}
			}
		}
	}

	for i := range ctx.members {
		ctx.members[i].entry.Deps = sortedDepIDs(depSets[i])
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

	for _, field := range ctx.extractConstructorPromotedFields(member.scope) {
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

	return sortedDepIDs(deps)
}

func sortedDepIDs(deps map[int]struct{}) []int {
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

	walkNamedNodes(root, ctx.cursor, func(n *tree_sitter.Node) {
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
	if node == nil {
		return "", false
	}

	switch node.Kind() {
	case "member_access_expression", "member_call_expression", "nullsafe_member_access_expression", "nullsafe_member_call_expression":
		obj := node.ChildByFieldName("object")
		if !ctx.isThisRef(obj) {
			return "", false
		}
		name := nodeName(node.ChildByFieldName("name"), ctx.code)
		if name == "" {
			return "", false
		}
		return name, true
	case "scoped_call_expression", "scoped_property_access_expression":
		scope := node.ChildByFieldName("scope")
		if !ctx.isClassScopeRef(scope) {
			return "", false
		}
		name := nodeName(node.ChildByFieldName("name"), ctx.code)
		if name == "" {
			return "", false
		}
		return name, true
	default:
		return "", false
	}
}

func (ctx *classMemberContext) isThisRef(node *tree_sitter.Node) bool {
	if node == nil {
		return false
	}
	return strings.EqualFold(nodeName(node, ctx.code), "this")
}

func (ctx *classMemberContext) isClassScopeRef(node *tree_sitter.Node) bool {
	if node == nil {
		return false
	}

	raw := strings.ToLower(strings.TrimSpace(node.Utf8Text(ctx.code)))
	if raw == "self" || raw == "static" || raw == "parent" {
		return true
	}

	return strings.EqualFold(nodeName(node, ctx.code), ctx.className)
}

func (ctx *classMemberContext) externalTypeLikeReferences(root *tree_sitter.Node) []string {
	if root == nil {
		return nil
	}

	seen := map[string]struct{}{}
	refs := make([]string, 0)

	walkNamedNodes(root, ctx.cursor, func(n *tree_sitter.Node) {
		if !isExternalTypeReferenceNode(n) {
			return
		}

		name := nodeName(n, ctx.code)
		if !isTypeLikeExternalName(name, ctx.className) {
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

func isExternalTypeReferenceNode(node *tree_sitter.Node) bool {
	if node == nil {
		return false
	}

	kind := node.Kind()
	if kind != "name" && kind != "qualified_name" && kind != "relative_name" {
		return false
	}

	parent := node.Parent()
	if parent == nil {
		return false
	}

	switch parent.Kind() {
	case "object_creation_expression":
		return true
	case "scoped_call_expression", "scoped_property_access_expression":
		scope := parent.ChildByFieldName("scope")
		return scope != nil && scope.Equals(*node)
	case "class_constant_access_expression":
		// This node type lacks stable fields in the grammar bindings; we accept name-like children
		// and rely on name filtering to avoid constants like STATUS_*.
		return true
	default:
		return false
	}
}

func isTypeLikeExternalName(name string, className string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}

	lower := strings.ToLower(name)
	if lower == "self" || lower == "static" || lower == "parent" || lower == strings.ToLower(strings.TrimSpace(className)) {
		return false
	}
	if isBuiltinReferenceName(name) {
		return false
	}

	r := []rune(name)
	if len(r) == 0 || !unicode.IsUpper(r[0]) {
		return false
	}
	if isAllUpperSnake(name) {
		return false
	}

	return true
}

func isAllUpperSnake(name string) bool {
	hasLetter := false
	for _, r := range name {
		switch {
		case unicode.IsUpper(r):
			hasLetter = true
		case unicode.IsDigit(r) || r == '_':
			continue
		case unicode.IsLower(r):
			return false
		default:
			return false
		}
	}
	return hasLetter
}
