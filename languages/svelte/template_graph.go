package svelte

import (
	"regexp"
	"sort"
	"strings"

	"gohesion/core"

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

// templateScope tracks the names a template block binds.
//
// `{@const}` declares a node, so a reference to it resolves to that node's id.
// Every other template binding — an `{#each}` parameter, an `{#await}` then or
// catch binding, a snippet parameter — is not a node, so a reference to it
// resolves to nothing while still shadowing any script declaration of the same
// name.
type templateScope struct {
	constIDs map[string]int
	shadows  map[string]struct{}
}

func newTemplateScope() templateScope {
	return templateScope{
		constIDs: map[string]int{},
		shadows:  map[string]struct{}{},
	}
}

func (s templateScope) clone() templateScope {
	out := templateScope{
		constIDs: make(map[string]int, len(s.constIDs)),
		shadows:  make(map[string]struct{}, len(s.shadows)),
	}
	for name, id := range s.constIDs {
		out.constIDs[name] = id
	}
	for name := range s.shadows {
		out.shadows[name] = struct{}{}
	}
	return out
}

func (s templateScope) addConst(name string, id int) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	s.constIDs[name] = id
	delete(s.shadows, name)
}

func (s templateScope) addShadow(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	s.shadows[name] = struct{}{}
	delete(s.constIDs, name)
}

// templateGraph turns a component template into nodes and edges over the
// declarations the component already has.
//
// The template itself contributes only two kinds of node: `{@const}` bindings
// and named snippets. Elements, components, interpolations and control-flow
// blocks are hyperedges — they connect the declarations referenced inside them
// without becoming nodes themselves.
type templateGraph struct {
	code     []byte
	nameToID map[string]int
	nextID   int
	nodes    []core.Entry
	edges    map[int]map[int]struct{}
}

func buildTemplateGraph(root *tree_sitter.Node, code []byte, nameToID map[string]int, startID int) ([]core.Entry, map[int]map[int]struct{}) {
	graph := &templateGraph{
		code:     code,
		nameToID: cloneNameToID(nameToID),
		nextID:   startID,
		nodes:    make([]core.Entry, 0),
		edges:    map[int]map[int]struct{}{},
	}

	graph.registerSnippetNodes(root)
	graph.visitChildren(root, newTemplateScope(), nil)
	return graph.nodes, graph.edges
}

func cloneNameToID(nameToID map[string]int) map[string]int {
	out := make(map[string]int, len(nameToID))
	for name, id := range nameToID {
		out[name] = id
	}
	return out
}

// registerSnippetNodes allocates a node per named snippet before the template is
// walked, because `{@render row(item)}` may appear above the `{#snippet row}`
// that declares it.
func (g *templateGraph) registerSnippetNodes(root *tree_sitter.Node) {
	walkNamedNodes(root, func(node *tree_sitter.Node) {
		if node == nil || node.Kind() != "snippet_statement" {
			return
		}
		start := namedChildByKind(node, "snippet_start")
		name := nodeText(namedChildByKind(start, "snippet_name"), g.code)
		if name == "" {
			return
		}
		if _, exists := g.nameToID[name]; exists {
			return
		}
		g.nameToID[name] = g.addNode("snippet "+name, start)
	})
}

func (g *templateGraph) addNode(decl string, anchor *tree_sitter.Node) int {
	id := g.nextID
	g.nextID++

	line, col := 0, 0
	if anchor != nil {
		line = int(anchor.StartPosition().Row) + 1
		col = int(anchor.StartPosition().Column) + 1
	}

	g.nodes = append(g.nodes, core.Entry{Id: id, Decl: decl, Line: line, Col: col})
	return id
}

func (g *templateGraph) addEdge(from int, to int) {
	if from <= 0 || to <= 0 || from == to {
		return
	}
	if g.edges[from] == nil {
		g.edges[from] = map[int]struct{}{}
	}
	g.edges[from][to] = struct{}{}
}

// addClique connects every id to every other id. Used for constructs whose
// referenced declarations are all mentioned together: one expression, one
// element's props, one `{@debug}`.
func (g *templateGraph) addClique(ids []int) {
	for _, from := range ids {
		for _, to := range ids {
			g.addEdge(from, to)
			g.addEdge(to, from)
		}
	}
}

// addStar connects each center to each id without connecting the ids to each
// other. Used for control-flow blocks, where the condition connects to
// everything it renders but sibling branches stay apart.
func (g *templateGraph) addStar(centers []int, ids []int) {
	for _, center := range centers {
		for _, id := range ids {
			g.addEdge(center, id)
			g.addEdge(id, center)
		}
	}
}

func (g *templateGraph) visit(node *tree_sitter.Node, scope templateScope, centers []int) templateScope {
	if node == nil {
		return scope
	}

	switch node.Kind() {
	case "script_element", "style_element", "comment":
		return scope
	case "element":
		g.visitElement(node, scope, centers)
		return scope
	case "self_closing_tag":
		g.visitTagOnly(node, scope, centers)
		return scope
	case "if_statement":
		g.visitIfStatement(node, scope, centers)
		return scope
	case "each_statement":
		g.visitEachStatement(node, scope, centers)
		return scope
	case "await_statement":
		g.visitAwaitStatement(node, scope, centers)
		return scope
	case "key_statement":
		g.visitKeyStatement(node, scope, centers)
		return scope
	case "snippet_statement":
		g.visitSnippetStatement(node, scope, centers)
		return scope
	case "const_tag":
		return g.visitConstTag(node, scope, centers)
	case "expression", "render_tag", "html_tag", "debug_tag":
		g.visitExpressionSite(node, scope, centers)
		return scope
	default:
		return g.visitChildren(node, scope, centers)
	}
}

func (g *templateGraph) visitChildren(node *tree_sitter.Node, scope templateScope, centers []int) templateScope {
	current := scope
	for i := uint(0); i < node.NamedChildCount(); i++ {
		current = g.visit(node.NamedChild(i), current, centers)
	}
	return current
}

// visitExpressionSite handles a standalone `{...}`, `{@render ...}`,
// `{@html ...}` or `{@debug ...}`: everything it mentions is mentioned together.
func (g *templateGraph) visitExpressionSite(node *tree_sitter.Node, scope templateScope, centers []int) {
	deps := g.rawTextDeps(node, scope)
	g.addClique(deps)
	g.addStar(centers, deps)
}

// visitElement connects an element's own props to the expressions in its direct
// children, then walks the children.
//
// Nesting deeper than one level is deliberately not connected: two nodes that
// only share an ancestor element are not related. Control-flow blocks are the
// exception and reach their whole subtree.
func (g *templateGraph) visitElement(node *tree_sitter.Node, scope templateScope, centers []int) {
	startTag := namedChildByKind(node, "start_tag")
	deps := g.elementSiteDeps(startTag, node, scope)
	g.addClique(deps)
	g.addStar(centers, deps)

	// A component's children are its `children` snippet prop, so its props reach
	// everything the children render, at any depth. The props become star centres
	// rather than joining the children into a clique: `<Card class={theme}>` ties
	// `theme` to what the card wraps, but two nodes inside the children are no
	// more related to each other than before (D8).
	childCenters := centers
	if isComponentTag(nodeText(namedChildByKind(startTag, "tag_name"), g.code)) {
		childCenters = unionInts(centers, deps)
	}

	current := scope
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "start_tag", "end_tag":
			continue
		case "expression", "render_tag", "html_tag", "debug_tag":
			// Already folded into the element's own hyperedge above.
			continue
		}
		// A direct-child snippet was folded in as a prop above, but unlike an
		// expression it still has a body to walk.
		current = g.visit(child, current, childCenters)
	}
}

func (g *templateGraph) visitTagOnly(node *tree_sitter.Node, scope templateScope, centers []int) {
	deps := g.elementSiteDeps(node, nil, scope)
	g.addClique(deps)
	g.addStar(centers, deps)
}

// elementSiteDeps collects the declarations an element mentions: everything in
// its attributes, props and directives, plus the expressions among its direct
// children.
//
// The tag name is left out on purpose. A component name is not a prop, so two
// `<Counter value={a} />` and `<Counter value={b} />` instances must not be
// joined through the shared import.
func (g *templateGraph) elementSiteDeps(tag *tree_sitter.Node, element *tree_sitter.Node, scope templateScope) []int {
	depSet := map[int]struct{}{}

	if tag != nil {
		for _, attribute := range namedChildrenByKind(tag, "attribute") {
			for _, dep := range g.attributeDeps(&attribute, scope) {
				depSet[dep] = struct{}{}
			}
		}
	}

	if element != nil {
		for i := uint(0); i < element.NamedChildCount(); i++ {
			child := element.NamedChild(i)
			if child == nil {
				continue
			}
			switch child.Kind() {
			case "expression", "render_tag", "html_tag", "debug_tag":
				for _, dep := range g.rawTextDeps(child, scope) {
					depSet[dep] = struct{}{}
				}
			case "snippet_statement":
				// A named snippet declared inside a component is passed to it as
				// a prop of that name, so it belongs to the element's hyperedge
				// alongside the props spelled in the tag.
				if id := g.snippetNodeID(child); id > 0 {
					depSet[id] = struct{}{}
				}
			}
		}
	}

	return sortedDepIDs(depSet)
}

// isComponentTag reports whether a tag renders a component rather than a DOM
// element. Svelte treats a capitalised or dotted name as a component; a DOM
// element's children are markup, not a prop.
func isComponentTag(tagName string) bool {
	tagName = strings.TrimSpace(tagName)
	if tagName == "" {
		return false
	}
	if strings.Contains(tagName, ".") {
		return true
	}
	first := tagName[0]
	return first >= 'A' && first <= 'Z'
}

func (g *templateGraph) snippetNodeID(snippet *tree_sitter.Node) int {
	start := namedChildByKind(snippet, "snippet_start")
	name := nodeText(namedChildByKind(start, "snippet_name"), g.code)
	if name == "" {
		return 0
	}
	return g.nameToID[name]
}

func (g *templateGraph) attributeDeps(attribute *tree_sitter.Node, scope templateScope) []int {
	if attribute == nil {
		return nil
	}

	depSet := map[int]struct{}{}
	hasValue := attributeHasValue(attribute)

	walkNamedNodes(attribute, func(n *tree_sitter.Node) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "expression":
			for _, dep := range g.rawTextDeps(n, scope) {
				depSet[dep] = struct{}{}
			}
		case "attribute_name":
			for _, dep := range g.attributeNameDeps(n, hasValue, scope) {
				depSet[dep] = struct{}{}
			}
		}
	})

	return sortedDepIDs(depSet)
}

// attributeNameDeps resolves the reference an attribute name carries.
//
// The grammar aliases a shorthand `{value}` prop to an attribute name holding an
// expression, so that case reads the expression. A valueless directive
// (`bind:name`, `class:active`) refers to the declaration named after the last
// colon. A directive that does have a value (`bind:value={row}`) refers to
// nothing through its name — the value expression carries the reference.
func (g *templateGraph) attributeNameDeps(name *tree_sitter.Node, hasValue bool, scope templateScope) []int {
	if raw := namedChildByKind(name, "svelte_raw_text"); raw != nil {
		return g.resolveDeps(nodeText(raw, g.code), scope)
	}
	if hasValue {
		return nil
	}

	text := nodeText(name, g.code)
	colon := strings.LastIndex(text, ":")
	if colon < 0 || colon == len(text)-1 {
		return nil
	}
	return g.resolveDeps(text[colon+1:], scope)
}

func attributeHasValue(attribute *tree_sitter.Node) bool {
	for i := uint(0); i < attribute.NamedChildCount(); i++ {
		child := attribute.NamedChild(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "attribute_value", "quoted_attribute_value", "expression":
			return true
		}
	}
	return false
}

func (g *templateGraph) visitIfStatement(node *tree_sitter.Node, scope templateScope, centers []int) {
	branchCenters := centers
	branchScope := scope.clone()

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}

		switch child.Kind() {
		case "if_start":
			deps := g.conditionDeps(child.ChildByFieldName("condition"), scope, centers)
			branchCenters = unionInts(centers, deps)
			branchScope = scope.clone()
		case "else_if_block":
			start := namedChildByKind(child, "else_if_start")
			deps := g.conditionDeps(start.ChildByFieldName("condition"), scope, branchCenters)
			branchCenters = unionInts(branchCenters, deps)
			g.visitBlockBody(child, "else_if_start", scope, branchCenters)
		case "else_block":
			g.visitBlockBody(child, "else_start", scope, branchCenters)
		case "if_end":
			continue
		default:
			branchScope = g.visit(child, branchScope, branchCenters)
		}
	}
}

func (g *templateGraph) visitEachStatement(node *tree_sitter.Node, scope templateScope, centers []int) {
	eachStart := namedChildByKind(node, "each_start")
	if eachStart == nil {
		return
	}

	deps := g.conditionDeps(eachStart.ChildByFieldName("identifier"), scope, centers)
	innerCenters := unionInts(centers, deps)

	bodyScope := scope.clone()
	// `{#each items as item (item.id)}` puts both the parameter and the key in
	// the parameter field; neither binds a node.
	for _, name := range extractIdentifiers(nodeText(eachStart.ChildByFieldName("parameter"), g.code)) {
		bodyScope.addShadow(name)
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
			g.visitBlockBody(child, "else_start", scope, innerCenters)
		default:
			bodyScope = g.visit(child, bodyScope, innerCenters)
		}
	}
}

func (g *templateGraph) visitAwaitStatement(node *tree_sitter.Node, scope templateScope, centers []int) {
	awaitStart := namedChildByKind(node, "await_start")
	deps := g.conditionDeps(namedChildByKind(awaitStart, "svelte_raw_text"), scope, centers)
	innerCenters := unionInts(centers, deps)

	pendingScope := scope.clone()
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "await_start", "await_end":
			continue
		case "then_block":
			g.visitBoundBlockBody(child, "then_start", scope, innerCenters)
		case "catch_block":
			g.visitBoundBlockBody(child, "catch_start", scope, innerCenters)
		default:
			pendingScope = g.visit(child, pendingScope, innerCenters)
		}
	}
}

func (g *templateGraph) visitKeyStatement(node *tree_sitter.Node, scope templateScope, centers []int) {
	keyStart := namedChildByKind(node, "key_start")
	deps := g.conditionDeps(namedChildByKind(keyStart, "svelte_raw_text"), scope, centers)
	innerCenters := unionInts(centers, deps)

	bodyScope := scope.clone()
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil || child.Kind() == "key_start" || child.Kind() == "key_end" {
			continue
		}
		bodyScope = g.visit(child, bodyScope, innerCenters)
	}
}

// visitSnippetStatement treats the snippet node as the centre of its body, the
// way a function declaration owns the references in its body.
func (g *templateGraph) visitSnippetStatement(node *tree_sitter.Node, scope templateScope, centers []int) {
	start := namedChildByKind(node, "snippet_start")
	snippetID := g.snippetNodeID(node)

	innerCenters := centers
	if snippetID > 0 {
		g.addStar(centers, []int{snippetID})
		innerCenters = unionInts(centers, []int{snippetID})
	}

	bodyScope := scope.clone()
	for _, param := range extractIdentifiers(nodeText(namedChildByKind(start, "svelte_raw_text"), g.code)) {
		bodyScope.addShadow(param)
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child == nil || child.Kind() == "snippet_start" || child.Kind() == "snippet_end" {
			continue
		}
		bodyScope = g.visit(child, bodyScope, innerCenters)
	}
}

// visitConstTag declares a node per name the `{@const}` binds and returns the
// scope its siblings see.
func (g *templateGraph) visitConstTag(node *tree_sitter.Node, scope templateScope, centers []int) templateScope {
	updated := scope.clone()

	rawNode := namedChildByKind(node, "svelte_raw_text")
	raw := nodeText(rawNode, g.code)
	if raw == "" {
		return updated
	}

	lhs, rhs, ok := splitConstAssignment(raw)
	if !ok {
		g.visitExpressionSite(node, scope, centers)
		return updated
	}

	rhsDeps := g.resolveDeps(rhs, scope)
	g.addClique(rhsDeps)

	for _, name := range constBindingNames(lhs) {
		id := g.addNode("const "+name, node)
		updated.addConst(name, id)
		g.addStar([]int{id}, rhsDeps)
		g.addStar(centers, []int{id})
	}
	return updated
}

// visitBlockBody walks a branch that carries no bindings of its own.
func (g *templateGraph) visitBlockBody(block *tree_sitter.Node, startKind string, scope templateScope, centers []int) {
	bodyScope := scope.clone()
	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == startKind {
			continue
		}
		bodyScope = g.visit(child, bodyScope, centers)
	}
}

// visitBoundBlockBody walks an `{:then value}` or `{:catch error}` branch, whose
// start tag binds a name that is not a node.
func (g *templateGraph) visitBoundBlockBody(block *tree_sitter.Node, startKind string, scope templateScope, centers []int) {
	bodyScope := scope.clone()

	if start := namedChildByKind(block, startKind); start != nil {
		for _, name := range extractIdentifiers(nodeText(namedChildByKind(start, "svelte_raw_text"), g.code)) {
			bodyScope.addShadow(name)
		}
	}

	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == startKind {
			continue
		}
		bodyScope = g.visit(child, bodyScope, centers)
	}
}

// conditionDeps resolves a block's condition, connects the names inside it to
// each other, and hangs the whole condition off any enclosing block.
func (g *templateGraph) conditionDeps(condition *tree_sitter.Node, scope templateScope, centers []int) []int {
	deps := g.rawDeps(nodeText(condition, g.code), scope)
	g.addClique(deps)
	g.addStar(centers, deps)
	return deps
}

func (g *templateGraph) rawTextDeps(node *tree_sitter.Node, scope templateScope) []int {
	return g.rawDeps(nodeText(namedChildByKind(node, "svelte_raw_text"), g.code), scope)
}

func (g *templateGraph) rawDeps(raw string, scope templateScope) []int {
	return g.resolveDeps(raw, scope)
}

func (g *templateGraph) resolveDeps(raw string, scope templateScope) []int {
	refs := extractIdentifiers(raw)
	if len(refs) == 0 {
		return nil
	}

	depSet := map[int]struct{}{}
	for _, ref := range refs {
		if id, ok := g.resolveRef(ref, scope); ok {
			depSet[id] = struct{}{}
		}
	}
	return sortedDepIDs(depSet)
}

func (g *templateGraph) resolveRef(ref string, scope templateScope) (int, bool) {
	for _, candidate := range referenceCandidates(ref) {
		if id, ok := scope.constIDs[candidate]; ok {
			return id, true
		}
		if _, shadowed := scope.shadows[candidate]; shadowed {
			return 0, false
		}
		if _, keyword := keywordSet[candidate]; keyword {
			return 0, false
		}
		if id, ok := g.nameToID[candidate]; ok {
			return id, true
		}
	}
	return 0, false
}

// referenceCandidates expands `$store` to also try `store`, so a store
// auto-subscription resolves to the declaration that imported it.
func referenceCandidates(ref string) []string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil
	}
	if strings.HasPrefix(ref, "$") && len(ref) > 1 {
		return []string{ref, ref[1:]}
	}
	return []string{ref}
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

func constBindingNames(lhs string) []string {
	out := make([]string, 0, 1)
	for _, name := range extractIdentifiers(lhs) {
		if _, keyword := keywordSet[name]; keyword {
			continue
		}
		out = append(out, name)
	}
	return out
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

func unionInts(left []int, right []int) []int {
	if len(right) == 0 {
		return left
	}
	set := map[int]struct{}{}
	for _, id := range left {
		set[id] = struct{}{}
	}
	for _, id := range right {
		set[id] = struct{}{}
	}
	return sortedDepIDs(set)
}
