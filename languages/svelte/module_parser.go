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
var propsDestructureLetPattern = regexp.MustCompile(`(?s)\blet(\s*\{[^}]+\}\s*=\s*\$props(?:\s*<[^>]*>)?\s*\(\s*\)\s*;?)`)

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

		normalizedSource := normalizeScriptForTypeScript(block.source)
		parsed, err := typescript.ParseEntries(normalizedSource)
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

func normalizeScriptForTypeScript(src string) string {
	if strings.TrimSpace(src) == "" {
		return src
	}
	return propsDestructureLetPattern.ReplaceAllString(src, "const$1")
}

func declarationName(decl string) string {
	parts := strings.Fields(strings.TrimSpace(decl))
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

type scopeSet map[string]struct{}

func newScopeSet(parent scopeSet) scopeSet {
	copied := make(scopeSet, len(parent))
	for key := range parent {
		copied[key] = struct{}{}
	}
	return copied
}

func extractTemplateEntries(root *tree_sitter.Node, code []byte, nameToID map[string]int, startID int) []core.Entry {
	collector := templateCollector{
		code:     code,
		nameToID: nameToID,
		nextID:   startID,
		entries:  make([]core.Entry, 0),
	}
	collector.visit(root, scopeSet{})
	return collector.entries
}

type templateCollector struct {
	code     []byte
	nameToID map[string]int
	nextID   int
	entries  []core.Entry
}

func (c *templateCollector) visit(node *tree_sitter.Node, scope scopeSet) {
	if node == nil {
		return
	}

	switch node.Kind() {
	case "script_element", "style_element", "start_tag", "end_tag", "self_closing_tag", "tag_name":
		if node.Kind() == "start_tag" || node.Kind() == "self_closing_tag" {
			c.collectTagNameRef(node, scope)
		}
		if node.Kind() == "script_element" || node.Kind() == "style_element" {
			return
		}
	case "if_statement":
		c.visitIfStatement(node, scope)
		return
	case "each_statement":
		c.visitEachStatement(node, scope)
		return
	case "await_statement":
		c.visitAwaitStatement(node, scope)
		return
	case "expression":
		c.collectRawTextExpression(node, "expr", scope)
	case "render_tag":
		c.collectRawTextExpression(node, "render", scope)
	case "html_tag":
		c.collectRawTextExpression(node, "html", scope)
	case "const_tag":
		c.collectRawTextExpression(node, "const", scope)
	case "debug_tag":
		c.collectRawTextExpression(node, "debug", scope)
	}

	for i := uint(0); i < node.NamedChildCount(); i++ {
		c.visit(node.NamedChild(i), scope)
	}
}

func (c *templateCollector) visitIfStatement(node *tree_sitter.Node, scope scopeSet) {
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
			c.visit(child, scope)
		}
	}
}

func (c *templateCollector) visitEachStatement(node *tree_sitter.Node, scope scopeSet) {
	eachStart := namedChildByKind(node, "each_start")
	eachScope := scope
	if eachStart != nil {
		identifier := eachStart.ChildByFieldName("identifier")
		c.collectRawNode(identifier, "each", eachStart, scope)

		parameter := eachStart.ChildByFieldName("parameter")
		if parameter != nil {
			eachScope = newScopeSet(scope)
			for _, name := range extractIdentifiers(nodeText(parameter, c.code)) {
				eachScope[name] = struct{}{}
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
			c.visitElseBlock(child, scope)
		default:
			c.visit(child, eachScope)
		}
	}
}

func (c *templateCollector) visitAwaitStatement(node *tree_sitter.Node, scope scopeSet) {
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
			c.visitThenOrCatchBlock(child, scope, "then")
		case "catch_block":
			c.visitThenOrCatchBlock(child, scope, "catch")
		case "await_end":
			continue
		default:
			c.visit(child, scope)
		}
	}
}

func (c *templateCollector) visitThenOrCatchBlock(block *tree_sitter.Node, parentScope scopeSet, label string) {
	startKind := "then_start"
	if label == "catch" {
		startKind = "catch_start"
	}
	start := namedChildByKind(block, startKind)
	blockScope := parentScope
	if start != nil {
		raw := namedChildByKind(start, "svelte_raw_text")
		if raw != nil {
			blockScope = newScopeSet(parentScope)
			for _, name := range extractIdentifiers(nodeText(raw, c.code)) {
				blockScope[name] = struct{}{}
			}
		}
	}

	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == startKind {
			continue
		}
		c.visit(child, blockScope)
	}
}

func (c *templateCollector) visitElseBlock(block *tree_sitter.Node, scope scopeSet) {
	for i := uint(0); i < block.NamedChildCount(); i++ {
		child := block.NamedChild(i)
		if child == nil || child.Kind() == "else_start" {
			continue
		}
		c.visit(child, scope)
	}
}

func (c *templateCollector) collectTagNameRef(node *tree_sitter.Node, scope scopeSet) {
	tagNode := namedChildByKind(node, "tag_name")
	raw := nodeText(tagNode, c.code)
	if raw == "" {
		return
	}

	if _, ok := scope[raw]; ok {
		return
	}
	depID, ok := c.nameToID[raw]
	if !ok {
		return
	}

	c.addTemplateEntry(node, "tag", []int{depID})
}

func (c *templateCollector) collectRawTextExpression(node *tree_sitter.Node, label string, scope scopeSet) {
	raw := namedChildByKind(node, "svelte_raw_text")
	c.collectRawNode(raw, label, node, scope)
}

func (c *templateCollector) collectRawNode(rawNode *tree_sitter.Node, label string, anchor *tree_sitter.Node, scope scopeSet) {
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

func (c *templateCollector) resolveDeps(raw string, scope scopeSet) []int {
	refs := extractIdentifiers(raw)
	deps := make([]int, 0, len(refs))
	seen := map[int]struct{}{}
	for _, ref := range refs {
		if _, isLocal := scope[ref]; isLocal {
			continue
		}
		if _, keyword := keywordSet[ref]; keyword {
			continue
		}
		depID, ok := c.nameToID[ref]
		if !ok {
			continue
		}
		if _, exists := seen[depID]; exists {
			continue
		}
		seen[depID] = struct{}{}
		deps = append(deps, depID)
	}
	sort.Ints(deps)
	return deps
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

func (c *templateCollector) addTemplateEntry(anchor *tree_sitter.Node, label string, deps []int) {
	if anchor == nil || len(deps) == 0 {
		return
	}
	c.entries = append(c.entries, core.Entry{
		Id:   c.nextID,
		Decl: "template " + label,
		Line: int(anchor.StartPosition().Row) + 1,
		Col:  int(anchor.StartPosition().Column) + 1,
		Deps: deps,
	})
	c.nextID++
}
