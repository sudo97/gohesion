package svelte

import (
	"regexp"
	"sort"
	"strings"

	"ts-cohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

var identifierPattern = regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)

var keywordSet = map[string]struct{}{
	"as": {}, "await": {}, "break": {}, "case": {}, "catch": {}, "class": {}, "const": {}, "continue": {},
	"debugger": {}, "default": {}, "delete": {}, "do": {}, "else": {}, "enum": {}, "export": {}, "extends": {},
	"false": {}, "finally": {}, "for": {}, "from": {}, "function": {}, "if": {}, "import": {}, "in": {},
	"instanceof": {}, "let": {}, "new": {}, "null": {}, "of": {}, "return": {}, "super": {}, "switch": {},
	"this": {}, "throw": {}, "true": {}, "try": {}, "typeof": {}, "undefined": {}, "var": {}, "void": {}, "while": {},
}

type scopeState struct {
	locals    map[string]struct{}
	localDeps map[string][]int
}

func newEmptyScopeState() scopeState {
	return scopeState{
		locals:    map[string]struct{}{},
		localDeps: map[string][]int{},
	}
}

func cloneScopeState(parent scopeState) scopeState {
	clone := scopeState{
		locals:    make(map[string]struct{}, len(parent.locals)),
		localDeps: make(map[string][]int, len(parent.localDeps)),
	}
	for name := range parent.locals {
		clone.locals[name] = struct{}{}
	}
	for name, deps := range parent.localDeps {
		clone.localDeps[name] = append([]int(nil), deps...)
	}
	return clone
}

func (s *scopeState) addLocal(name string, deps []int) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	s.locals[name] = struct{}{}
	if len(deps) == 0 {
		delete(s.localDeps, name)
		return
	}
	s.localDeps[name] = sortedUniqueInts(deps)
}

func extractTemplateEntries(root *tree_sitter.Node, code []byte, nameToID map[string]int, startID int) []core.Entry {
	collector := templateCollector{
		code:     code,
		nameToID: nameToID,
		nextID:   startID,
		entries:  make([]core.Entry, 0),
	}
	collector.visit(root, newEmptyScopeState(), 0)
	return collector.entries
}

type templateCollector struct {
	code     []byte
	nameToID map[string]int
	nextID   int
	entries  []core.Entry
}

type templateNodeVisitor func(*templateCollector, *tree_sitter.Node, scopeState, int) scopeState

func templateNodeVisitorForKind(kind string) templateNodeVisitor {
	switch kind {
	case "script_element", "style_element":
		return visitIgnoredNode
	case "self_closing_tag":
		return visitSelfClosingTag
	case "element":
		return visitElementTag
	case "if_statement":
		return visitIfBlock
	case "each_statement":
		return visitEachBlock
	case "await_statement":
		return visitAwaitBlock
	case "const_tag":
		return visitConstBlock
	case "expression":
		return visitExprNode
	case "render_tag":
		return visitRenderNode
	case "html_tag":
		return visitHTMLNode
	case "debug_tag":
		return visitDebugNode
	default:
		return nil
	}
}

func visitIgnoredNode(_ *templateCollector, _ *tree_sitter.Node, scope scopeState, _ int) scopeState {
	return scope
}

func visitSelfClosingTag(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.collectElementNode(node, scope, parentElementID)
	return scope
}

func visitElementTag(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	return c.visitElementNode(node, scope, parentElementID)
}

func visitIfBlock(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.visitIfStatement(node, scope, parentElementID)
	return scope
}

func visitEachBlock(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.visitEachStatement(node, scope, parentElementID)
	return scope
}

func visitAwaitBlock(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.visitAwaitStatement(node, scope, parentElementID)
	return scope
}

func visitConstBlock(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	return c.visitConstTag(node, scope, parentElementID)
}

func visitExprNode(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.collectRawTextExpression(node, "expr", scope, parentElementID)
	return scope
}

func visitRenderNode(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.collectRawTextExpression(node, "render", scope, parentElementID)
	return scope
}

func visitHTMLNode(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.collectRawTextExpression(node, "html", scope, parentElementID)
	return scope
}

func visitDebugNode(c *templateCollector, node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	c.collectRawTextExpression(node, "debug", scope, parentElementID)
	return scope
}

func (c *templateCollector) visit(node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	if node == nil {
		return scope
	}
	if visitor := templateNodeVisitorForKind(node.Kind()); visitor != nil {
		return visitor(c, node, scope, parentElementID)
	}
	return c.visitNamedChildren(node, scope, parentElementID)
}

func (c *templateCollector) visitNamedChildren(node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	currentScope := scope
	for i := uint(0); i < node.NamedChildCount(); i++ {
		currentScope = c.visit(node.NamedChild(i), currentScope, parentElementID)
	}
	return currentScope
}

func (c *templateCollector) visitElementNode(node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	if node == nil {
		return scope
	}

	startTag := namedChildByKind(node, "start_tag")
	currentElementID := parentElementID
	if startTag != nil {
		if createdID := c.collectElementNode(startTag, scope, parentElementID); createdID > 0 {
			currentElementID = createdID
		}
	}

	currentScope := scope
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}
		if child.Kind() == "start_tag" || child.Kind() == "end_tag" {
			continue
		}
		currentScope = c.visit(child, currentScope, currentElementID)
	}
	return currentScope
}

func (c *templateCollector) visitIfStatement(node *tree_sitter.Node, scope scopeState, parentElementID int) {
	branchParentID := parentElementID
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "if_start", "else_if_start":
			condition := child.ChildByFieldName("condition")
			ifEntryID := c.collectRawNode(condition, rawCollectOptions{
				label:           "if",
				anchor:          child,
				scope:           scope,
				parentElementID: parentElementID,
			})
			if ifEntryID > 0 {
				branchParentID = ifEntryID
			} else {
				branchParentID = parentElementID
			}
		case "if_end", "else_start":
			continue
		default:
			c.visit(child, cloneScopeState(scope), branchParentID)
		}
	}
}

type eachContext struct {
	scope    scopeState
	parentID int
}

func (c *templateCollector) visitEachStatement(node *tree_sitter.Node, scope scopeState, parentElementID int) {
	ctx := c.buildEachContext(node, scope, parentElementID)

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "each_start", "each_end":
			continue
		case "else_block":
			c.visitElseBlock(child, cloneScopeState(scope), ctx.parentID)
		default:
			ctx.scope = c.visit(child, ctx.scope, ctx.parentID)
		}
	}
}

func (c *templateCollector) buildEachContext(node *tree_sitter.Node, scope scopeState, parentElementID int) eachContext {
	ctx := eachContext{scope: cloneScopeState(scope), parentID: parentElementID}
	eachStart := namedChildByKind(node, "each_start")
	if eachStart == nil {
		return ctx
	}

	identifier := eachStart.ChildByFieldName("identifier")
	eachEntryID := c.collectRawNode(identifier, rawCollectOptions{
		label:           "each",
		anchor:          eachStart,
		scope:           scope,
		parentElementID: parentElementID,
	})
	if eachEntryID > 0 {
		ctx.parentID = eachEntryID
	}

	iterableDeps := c.resolveDeps(nodeText(identifier, c.code), scope)
	parameter := eachStart.ChildByFieldName("parameter")
	if parameter == nil {
		return ctx
	}
	for _, name := range extractIdentifiers(nodeText(parameter, c.code)) {
		ctx.scope.addLocal(name, iterableDeps)
	}
	return ctx
}

func (c *templateCollector) visitAwaitStatement(node *tree_sitter.Node, scope scopeState, parentElementID int) {
	awaitParentID := parentElementID
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "await_start":
			raw := namedChildByKind(child, "svelte_raw_text")
			awaitEntryID := c.collectRawNode(raw, rawCollectOptions{
				label:           "await",
				anchor:          child,
				scope:           scope,
				parentElementID: parentElementID,
			})
			if awaitEntryID > 0 {
				awaitParentID = awaitEntryID
			}
		case "then_block":
			c.visitThenOrCatchBlock(child, scope, "then", awaitParentID)
		case "catch_block":
			c.visitThenOrCatchBlock(child, scope, "catch", awaitParentID)
		case "await_end":
			continue
		default:
			c.visit(child, cloneScopeState(scope), awaitParentID)
		}
	}
}

func (c *templateCollector) visitThenOrCatchBlock(block *tree_sitter.Node, parentScope scopeState, label string, parentElementID int) {
	startKind := "then_start"
	if label == "catch" {
		startKind = "catch_start"
	}

	blockScope := cloneScopeState(parentScope)
	start := namedChildByKind(block, startKind)
	if start != nil {
		raw := namedChildByKind(start, "svelte_raw_text")
		for _, name := range extractIdentifiers(nodeText(raw, c.code)) {
			blockScope.addLocal(name, nil)
		}
	}

	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == startKind {
			continue
		}
		blockScope = c.visit(child, blockScope, parentElementID)
	}
}

func (c *templateCollector) visitElseBlock(block *tree_sitter.Node, scope scopeState, parentElementID int) {
	currentScope := scope
	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == "else_start" {
			continue
		}
		currentScope = c.visit(child, currentScope, parentElementID)
	}
}

func (c *templateCollector) visitConstTag(node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	updatedScope := cloneScopeState(scope)
	rawNode := namedChildByKind(node, "svelte_raw_text")
	raw := nodeText(rawNode, c.code)
	if raw == "" {
		return updatedScope
	}

	lhs, rhs, ok := splitConstAssignment(raw)
	if !ok {
		c.collectRawNode(rawNode, rawCollectOptions{
			label:           "const",
			anchor:          node,
			scope:           scope,
			parentElementID: parentElementID,
		})
		return updatedScope
	}

	rhsDeps := c.resolveDeps(rhs, scope)
	rhsDeps = depsWithParent(rhsDeps, parentElementID)
	if len(rhsDeps) > 0 {
		c.addTemplateEntry(node, "const", rhsDeps)
	}

	for _, name := range extractConstBindingNames(lhs) {
		updatedScope.addLocal(name, rhsDeps)
	}
	return updatedScope
}

func splitConstAssignment(raw string) (string, string, bool) {
	idx := strings.Index(raw, "=")
	if idx < 0 {
		return "", "", false
	}
	lhs := strings.TrimSpace(raw[:idx])
	rhs := strings.TrimSpace(raw[idx+1:])
	if lhs == "" || rhs == "" {
		return "", "", false
	}
	return lhs, rhs, true
}

func extractConstBindingNames(lhs string) []string {
	names := extractIdentifiers(lhs)
	if len(names) == 0 {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if _, keyword := keywordSet[name]; keyword {
			continue
		}
		out = append(out, name)
	}
	return out
}

func (c *templateCollector) collectElementNode(node *tree_sitter.Node, scope scopeState, parentElementID int) int {
	depsSet := map[int]struct{}{}

	tagName := nodeText(namedChildByKind(node, "tag_name"), c.code)
	for _, dep := range c.resolveIdentifierRef(tagName, scope) {
		depsSet[dep] = struct{}{}
	}

	for _, attribute := range namedChildrenByKind(node, "attribute") {
		for _, dep := range c.collectDepsInAttribute(&attribute, scope) {
			depsSet[dep] = struct{}{}
		}
	}

	if parentElementID > 0 {
		depsSet[parentElementID] = struct{}{}
	}

	deps := sortedDepIDs(depsSet)
	if len(deps) == 0 {
		return 0
	}
	return c.addTemplateEntry(node, "element", deps)
}

func (c *templateCollector) collectDepsInAttribute(attribute *tree_sitter.Node, scope scopeState) []int {
	if attribute == nil {
		return nil
	}
	depsSet := map[int]struct{}{}
	walkNamedNodes(attribute, func(n *tree_sitter.Node) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "expression":
			raw := nodeText(namedChildByKind(n, "svelte_raw_text"), c.code)
			for _, dep := range c.resolveDeps(raw, scope) {
				depsSet[dep] = struct{}{}
			}
		case "attribute_name":
			raw := nodeText(namedChildByKind(n, "svelte_raw_text"), c.code)
			for _, dep := range c.resolveDeps(raw, scope) {
				depsSet[dep] = struct{}{}
			}
		}
	})
	return sortedDepIDs(depsSet)
}

func (c *templateCollector) resolveIdentifierRef(ref string, scope scopeState) []int {
	candidates := referenceCandidates(ref)
	if len(candidates) == 0 {
		return nil
	}

	if deps, ok := firstLocalDeps(candidates, scope.localDeps); ok {
		return deps
	}
	if hasLocalShadow(candidates, scope.locals) {
		return nil
	}
	if hasKeywordCandidate(candidates) {
		return nil
	}
	if depID, ok := firstMappedDepID(candidates, c.nameToID); ok {
		return []int{depID}
	}
	return nil
}

func firstLocalDeps(candidates []string, localDeps map[string][]int) ([]int, bool) {
	for _, candidate := range candidates {
		deps, ok := localDeps[candidate]
		if ok {
			return append([]int(nil), deps...), true
		}
	}
	return nil, false
}

func hasLocalShadow(candidates []string, locals map[string]struct{}) bool {
	for _, candidate := range candidates {
		if _, isLocal := locals[candidate]; isLocal {
			return true
		}
	}
	return false
}

func hasKeywordCandidate(candidates []string) bool {
	for _, candidate := range candidates {
		if _, keyword := keywordSet[candidate]; keyword {
			return true
		}
	}
	return false
}

func firstMappedDepID(candidates []string, nameToID map[string]int) (int, bool) {
	for _, candidate := range candidates {
		depID, ok := nameToID[candidate]
		if ok {
			return depID, true
		}
	}
	return 0, false
}

func (c *templateCollector) collectRawTextExpression(node *tree_sitter.Node, label string, scope scopeState, parentElementID int) {
	raw := namedChildByKind(node, "svelte_raw_text")
	c.collectRawNode(raw, rawCollectOptions{
		label:           label,
		anchor:          node,
		scope:           scope,
		parentElementID: parentElementID,
	})
}

type rawCollectOptions struct {
	label           string
	anchor          *tree_sitter.Node
	scope           scopeState
	parentElementID int
}

func (c *templateCollector) collectRawNode(rawNode *tree_sitter.Node, opts rawCollectOptions) int {
	raw := nodeText(rawNode, c.code)
	if raw == "" {
		return 0
	}
	deps := c.resolveDeps(raw, opts.scope)
	deps = depsWithParent(deps, opts.parentElementID)
	if len(deps) == 0 {
		return 0
	}
	return c.addTemplateEntry(opts.anchor, opts.label, deps)
}

func (c *templateCollector) resolveDeps(raw string, scope scopeState) []int {
	refs := extractIdentifiers(raw)
	if len(refs) == 0 {
		return nil
	}

	deps := make([]int, 0, len(refs))
	seen := map[int]struct{}{}
	for _, ref := range refs {
		c.collectDepsForRef(ref, scope, seen, &deps)
	}
	sort.Ints(deps)
	return deps
}

func (c *templateCollector) collectDepsForRef(ref string, scope scopeState, seen map[int]struct{}, deps *[]int) {
	candidates := referenceCandidates(ref)
	if len(candidates) == 0 {
		return
	}

	if localDeps, ok := firstLocalDeps(candidates, scope.localDeps); ok {
		appendUniqueDeps(deps, seen, localDeps)
		return
	}
	if hasLocalShadow(candidates, scope.locals) || hasKeywordCandidate(candidates) {
		return
	}
	if depID, ok := firstMappedDepID(candidates, c.nameToID); ok {
		appendUniqueDep(deps, seen, depID)
	}
}

func appendUniqueDeps(dst *[]int, seen map[int]struct{}, deps []int) {
	for _, dep := range deps {
		appendUniqueDep(dst, seen, dep)
	}
}

func appendUniqueDep(dst *[]int, seen map[int]struct{}, dep int) {
	if _, exists := seen[dep]; exists {
		return
	}
	seen[dep] = struct{}{}
	*dst = append(*dst, dep)
}

func referenceCandidates(ref string) []string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	candidates := []string{ref}
	if strings.HasPrefix(ref, "$") && len(ref) > 1 {
		candidates = append(candidates, ref[1:])
	}
	return candidates
}

func extractIdentifiers(raw string) []string {
	matches := identifierPattern.FindAllString(raw, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if _, exists := seen[m]; exists {
			continue
		}
		seen[m] = struct{}{}
		out = append(out, m)
	}
	return out
}

func depsWithParent(deps []int, parentID int) []int {
	if parentID <= 0 {
		return deps
	}
	set := map[int]struct{}{parentID: {}}
	for _, dep := range deps {
		set[dep] = struct{}{}
	}
	return sortedDepIDs(set)
}

func sortedDepIDs(set map[int]struct{}) []int {
	if len(set) == 0 {
		return nil
	}
	out := make([]int, 0, len(set))
	for dep := range set {
		out = append(out, dep)
	}
	sort.Ints(out)
	return out
}

func sortedUniqueInts(ids []int) []int {
	if len(ids) == 0 {
		return nil
	}
	sorted := append([]int(nil), ids...)
	sort.Ints(sorted)
	uniq := sorted[:0]
	last := -1
	for i, id := range sorted {
		if i == 0 || id != last {
			uniq = append(uniq, id)
			last = id
		}
	}
	return append([]int(nil), uniq...)
}

func (c *templateCollector) addTemplateEntry(anchor *tree_sitter.Node, label string, deps []int) int {
	if anchor == nil || len(deps) == 0 {
		return 0
	}
	entryID := c.nextID
	c.entries = append(c.entries, core.Entry{
		Id:   entryID,
		Decl: "template " + label,
		Line: int(anchor.StartPosition().Row) + 1,
		Col:  int(anchor.StartPosition().Column) + 1,
		Deps: deps,
	})
	c.nextID++
	return entryID
}
