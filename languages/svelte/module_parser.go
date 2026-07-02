package svelte

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ts-cohesion/core"
	"ts-cohesion/languages/typescript"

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

type entryBuildResult struct {
	entries              []core.Entry
	allNameToID          map[string]int
	instanceScriptNameID map[string]int
	nextID               int
}

func ParseEntries(src string) ([]core.Entry, error) {
	tree, code, err := parseSvelteTree(src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed svelte tree has no root")
	}

	scriptBlocks := extractScriptBlocks(root, code)
	built, err := buildEntriesFromScriptBlocks(scriptBlocks)
	if err != nil {
		return nil, err
	}

	templateEntries := extractTemplateEntries(root, code, built.instanceScriptNameID, built.nextID)
	all := make([]core.Entry, 0, len(built.entries)+len(templateEntries))
	all = append(all, built.entries...)
	all = append(all, templateEntries...)
	return all, nil
}

func buildEntriesFromScriptBlocks(blocks []scriptBlock) (entryBuildResult, error) {
	entries := make([]core.Entry, 0)
	allNameToID := map[string]int{}
	instanceNameToID := map[string]int{}
	nextID := 1

	for _, block := range blocks {
		if strings.TrimSpace(block.source) == "" {
			continue
		}

		parsed, err := typescript.ParseEntries(block.source)
		if err != nil {
			return entryBuildResult{}, fmt.Errorf("error parsing <script> block: %w", err)
		}

		idMap := make(map[int]int, len(parsed))
		adjusted := make([]core.Entry, 0, len(parsed))
		for _, entry := range parsed {
			newID := nextID
			nextID++
			idMap[entry.Id] = newID

			adjusted = append(adjusted, core.Entry{
				Id:   newID,
				Decl: entry.Decl,
				Line: block.lineOffset + entry.Line,
				Col:  entry.Col,
			})
		}

		for i := range adjusted {
			original := parsed[i]
			deps := make([]int, 0, len(original.Deps))
			for _, depID := range original.Deps {
				mapped, ok := idMap[depID]
				if !ok {
					continue
				}
				deps = append(deps, mapped)
			}
			sort.Ints(deps)
			adjusted[i].Deps = deps
		}

		entries = append(entries, adjusted...)

		for _, entry := range adjusted {
			name := declarationName(entry.Decl)
			if name == "" {
				continue
			}
			if _, exists := allNameToID[name]; !exists {
				allNameToID[name] = entry.Id
			}
			if !block.isModuleCtx {
				if _, exists := instanceNameToID[name]; !exists {
					instanceNameToID[name] = entry.Id
				}
			}
		}
	}

	return entryBuildResult{
		entries:              entries,
		allNameToID:          allNameToID,
		instanceScriptNameID: instanceNameToID,
		nextID:               nextID,
	}, nil
}

func declarationName(decl string) string {
	parts := strings.Fields(strings.TrimSpace(decl))
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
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

func (c *templateCollector) visit(node *tree_sitter.Node, scope scopeState, parentElementID int) scopeState {
	if node == nil {
		return scope
	}

	switch node.Kind() {
	case "script_element", "style_element":
		return scope
	case "self_closing_tag":
		c.collectElementNode(node, scope, parentElementID)
		return scope
	case "element":
		return c.visitElementNode(node, scope, parentElementID)
	case "if_statement":
		c.visitIfStatement(node, scope, parentElementID)
		return scope
	case "each_statement":
		c.visitEachStatement(node, scope, parentElementID)
		return scope
	case "await_statement":
		c.visitAwaitStatement(node, scope, parentElementID)
		return scope
	case "const_tag":
		return c.visitConstTag(node, scope)
	case "expression":
		c.collectRawTextExpression(node, "expr", scope)
	case "render_tag":
		c.collectRawTextExpression(node, "render", scope)
	case "html_tag":
		c.collectRawTextExpression(node, "html", scope)
	case "debug_tag":
		c.collectRawTextExpression(node, "debug", scope)
	}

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
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "if_start", "else_if_start":
			condition := child.ChildByFieldName("condition")
			c.collectRawNode(condition, "if", child, scope)
		case "if_end", "else_start":
			continue
		default:
			c.visit(child, cloneScopeState(scope), parentElementID)
		}
	}
}

func (c *templateCollector) visitEachStatement(node *tree_sitter.Node, scope scopeState, parentElementID int) {
	eachStart := namedChildByKind(node, "each_start")
	eachScope := cloneScopeState(scope)
	if eachStart != nil {
		identifier := eachStart.ChildByFieldName("identifier")
		c.collectRawNode(identifier, "each", eachStart, scope)
		iterableDeps := c.resolveDeps(nodeText(identifier, c.code), scope)

		parameter := eachStart.ChildByFieldName("parameter")
		if parameter != nil {
			for _, name := range extractIdentifiers(nodeText(parameter, c.code)) {
				eachScope.addLocal(name, iterableDeps)
			}
		}
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "each_start", "each_end":
			continue
		case "else_block":
			c.visitElseBlock(child, cloneScopeState(scope), parentElementID)
		default:
			eachScope = c.visit(child, eachScope, parentElementID)
		}
	}
}

func (c *templateCollector) visitAwaitStatement(node *tree_sitter.Node, scope scopeState, parentElementID int) {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "await_start":
			raw := namedChildByKind(child, "svelte_raw_text")
			c.collectRawNode(raw, "await", child, scope)
		case "then_block":
			c.visitThenOrCatchBlock(child, scope, "then", parentElementID)
		case "catch_block":
			c.visitThenOrCatchBlock(child, scope, "catch", parentElementID)
		case "await_end":
			continue
		default:
			c.visit(child, cloneScopeState(scope), parentElementID)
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

func (c *templateCollector) visitConstTag(node *tree_sitter.Node, scope scopeState) scopeState {
	updatedScope := cloneScopeState(scope)
	rawNode := namedChildByKind(node, "svelte_raw_text")
	raw := nodeText(rawNode, c.code)
	if raw == "" {
		return updatedScope
	}

	lhs, rhs, ok := splitConstAssignment(raw)
	if !ok {
		c.collectRawNode(rawNode, "const", node, scope)
		return updatedScope
	}

	rhsDeps := c.resolveDeps(rhs, scope)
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
		if n == nil || n.Kind() != "expression" {
			return
		}
		raw := nodeText(namedChildByKind(n, "svelte_raw_text"), c.code)
		for _, dep := range c.resolveDeps(raw, scope) {
			depsSet[dep] = struct{}{}
		}
	})
	return sortedDepIDs(depsSet)
}

func (c *templateCollector) resolveIdentifierRef(ref string, scope scopeState) []int {
	candidates := referenceCandidates(ref)
	if len(candidates) == 0 {
		return nil
	}

	for _, candidate := range candidates {
		if deps, ok := scope.localDeps[candidate]; ok {
			return append([]int(nil), deps...)
		}
	}
	for _, candidate := range candidates {
		if _, isLocal := scope.locals[candidate]; isLocal {
			return nil
		}
	}
	for _, candidate := range candidates {
		if _, keyword := keywordSet[candidate]; keyword {
			return nil
		}
	}
	for _, candidate := range candidates {
		depID, ok := c.nameToID[candidate]
		if ok {
			return []int{depID}
		}
	}
	return nil
}

func (c *templateCollector) collectRawTextExpression(node *tree_sitter.Node, label string, scope scopeState) {
	raw := namedChildByKind(node, "svelte_raw_text")
	c.collectRawNode(raw, label, node, scope)
}

func (c *templateCollector) collectRawNode(rawNode *tree_sitter.Node, label string, anchor *tree_sitter.Node, scope scopeState) {
	raw := nodeText(rawNode, c.code)
	if raw == "" {
		return
	}
	deps := c.resolveDeps(raw, scope)
	if len(deps) == 0 {
		return
	}
	c.addTemplateEntry(anchor, label, deps)
}

func (c *templateCollector) resolveDeps(raw string, scope scopeState) []int {
	refs := extractIdentifiers(raw)
	deps := make([]int, 0, len(refs))
	seen := map[int]struct{}{}

	for _, ref := range refs {
		candidates := referenceCandidates(ref)
		if len(candidates) == 0 {
			continue
		}

		resolvedFromLocalDeps := false
		for _, candidate := range candidates {
			localDeps, hasLocalDeps := scope.localDeps[candidate]
			if !hasLocalDeps {
				continue
			}
			for _, depID := range localDeps {
				if _, exists := seen[depID]; exists {
					continue
				}
				seen[depID] = struct{}{}
				deps = append(deps, depID)
			}
			resolvedFromLocalDeps = true
			break
		}
		if resolvedFromLocalDeps {
			continue
		}

		shadowedLocal := false
		for _, candidate := range candidates {
			if _, isLocal := scope.locals[candidate]; isLocal {
				shadowedLocal = true
				break
			}
		}
		if shadowedLocal {
			continue
		}

		skippedKeyword := false
		for _, candidate := range candidates {
			if _, keyword := keywordSet[candidate]; keyword {
				skippedKeyword = true
				break
			}
		}
		if skippedKeyword {
			continue
		}

		for _, candidate := range candidates {
			depID, ok := c.nameToID[candidate]
			if !ok {
				continue
			}
			if _, exists := seen[depID]; exists {
				continue
			}
			seen[depID] = struct{}{}
			deps = append(deps, depID)
			break
		}
	}

	sort.Ints(deps)
	return deps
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
