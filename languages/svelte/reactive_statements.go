package svelte

import (
	"fmt"
	"sort"
	"strings"

	"gohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// reactiveStandInPrefix names the declarations that stand in for an assignment
// to a name that already has a declaration of its own.
const reactiveStandInPrefix = "$$reactive"

// scriptRewrite is an instance script whose Svelte-only syntax has been spelled
// as the TypeScript it is equivalent to, so the TypeScript frontend resolves its
// references by the same rules as everything else.
//
//   - `$: x = expr` declares x when nothing else does: `let x = expr`.
//   - `$: x = expr` for an x declared elsewhere becomes a stand-in declaration,
//     whose references restore then hands to x.
//   - Any other statement becomes a call taking the statement as a callback,
//     which connects everything it mentions, like `$effect`.
//   - `$store` becomes `store` when the script declares store.
//
// Line breaks are kept, and restore undoes the column shifts.
type scriptRewrite struct {
	source   string
	standIns map[string]string
	shifts   []columnShift
}

// columnShift records that text from column on has moved right by delta.
type columnShift struct {
	line   int
	column int
	delta  int
}

type sourceEdit struct {
	start, end int
	text       string
}

func rewriteInstanceScript(source string, moduleNames map[string]struct{}) (scriptRewrite, error) {
	unchanged := scriptRewrite{source: source}
	if !strings.Contains(source, "$") {
		return unchanged, nil
	}

	code := []byte(source)
	tree, err := parseTypeScriptTree(code)
	if err != nil {
		return scriptRewrite{}, err
	}
	defer tree.Close()

	root := tree.RootNode()
	statements := reactiveStatements(root, code)
	rewriter := reactiveRewriter{
		code:     code,
		linkable: scriptEntryNames(source),
		foreign:  unlinkableNames(root, code, source, moduleNames),
		standIns: map[string]string{},
	}
	for i := range statements {
		rewriter.rewrite(&statements[i])
	}
	rewriter.edits = append(rewriter.edits, storeReferenceEdits(root, code, rewriter.linkable)...)
	if len(rewriter.edits) == 0 {
		return unchanged, nil
	}

	rewritten, shifts := applySourceEdits(source, rewriter.edits)
	return scriptRewrite{source: rewritten, standIns: rewriter.standIns, shifts: shifts}, nil
}

func parseTypeScriptTree(code []byte) (*tree_sitter.Tree, error) {
	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())); err != nil {
		return nil, err
	}
	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, fmt.Errorf("failed to parse <script> block")
	}
	return tree, nil
}

func reactiveStatements(root *tree_sitter.Node, code []byte) []tree_sitter.Node {
	statements := make([]tree_sitter.Node, 0)
	for _, statement := range namedChildrenByKind(root, "labeled_statement") {
		if nodeText(statement.ChildByFieldName("label"), code) == "$" {
			statements = append(statements, statement)
		}
	}
	return statements
}

// moduleScriptNames lists the names the module scripts declare. They are in
// scope in the instance script, so `$:` assigning to one declares nothing.
func moduleScriptNames(blocks []scriptBlock) (map[string]struct{}, error) {
	names := map[string]struct{}{}
	for _, block := range blocks {
		if !block.isModuleCtx {
			continue
		}
		entries, err := parseTypeScript(block.source)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			names[declarationName(entry.Decl)] = struct{}{}
		}
	}
	return names, nil
}

// scriptEntryNames lists the names in the script that are nodes of the graph.
func scriptEntryNames(source string) map[string]struct{} {
	names := map[string]struct{}{}
	entries, err := parseTypeScript(source)
	if err != nil {
		return names
	}
	for _, entry := range dropNonRuntimeEntries(entries) {
		names[declarationName(entry.Decl)] = struct{}{}
	}
	return names
}

// unlinkableNames lists the names that are declared but are not nodes of the
// instance script: imports, `var` declarations and module script names.
func unlinkableNames(root *tree_sitter.Node, code []byte, source string, moduleNames map[string]struct{}) map[string]struct{} {
	names := map[string]struct{}{}
	for name := range moduleNames {
		names[name] = struct{}{}
	}

	if entries, err := parseTypeScript(source); err == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Decl, "import ") {
				names[declarationName(entry.Decl)] = struct{}{}
			}
		}
	}

	for _, declaration := range namedChildrenByKind(root, "variable_declaration") {
		for _, declarator := range namedChildrenByKind(&declaration, "variable_declarator") {
			targets, _ := assignmentTargets(declarator.ChildByFieldName("name"))
			for _, target := range targets {
				names[nodeText(&target, code)] = struct{}{}
			}
		}
	}
	return names
}

type reactiveRewriter struct {
	code     []byte
	linkable map[string]struct{}
	foreign  map[string]struct{}
	standIns map[string]string
	edits    []sourceEdit
}

func (r *reactiveRewriter) rewrite(statement *tree_sitter.Node) {
	body := statement.ChildByFieldName("body")
	if body == nil {
		return
	}
	if assignment := reactiveAssignment(body); assignment != nil && r.rewriteAssignment(statement, assignment) {
		return
	}
	r.rewriteAsCallback(statement, body)
}

// reactiveAssignment returns the assignment a statement consists of. Svelte
// ignores parentheses around it, which destructuring an object requires.
func reactiveAssignment(body *tree_sitter.Node) *tree_sitter.Node {
	if body.Kind() != "expression_statement" {
		return nil
	}
	expression := body.NamedChild(0)
	for expression != nil && expression.Kind() == "parenthesized_expression" {
		expression = expression.NamedChild(0)
	}
	if expression == nil {
		return nil
	}
	switch expression.Kind() {
	case "assignment_expression", "augmented_assignment_expression":
		return expression
	default:
		return nil
	}
}

// rewriteAssignment reports false when a target is not a name that can be a
// node, such as `object.field`, `$store` or an imported name.
func (r *reactiveRewriter) rewriteAssignment(statement *tree_sitter.Node, assignment *tree_sitter.Node) bool {
	left := assignment.ChildByFieldName("left")
	right := assignment.ChildByFieldName("right")
	if left == nil || right == nil {
		return false
	}
	targets, ok := assignmentTargets(left)
	if !ok || !r.canLink(targets) {
		return false
	}

	r.replaceLead(statement, left, "let ")
	for i := range targets {
		r.bindTarget(&targets[i])
	}
	r.edits = append(r.edits,
		sourceEdit{int(left.EndByte()), int(right.StartByte()), " = " + r.lineBreaks(int(left.EndByte()), int(right.StartByte()))},
		sourceEdit{int(right.EndByte()), int(statement.EndByte()), ";" + r.lineBreaks(int(right.EndByte()), int(statement.EndByte()))},
	)
	return true
}

func (r *reactiveRewriter) canLink(targets []tree_sitter.Node) bool {
	for i := range targets {
		name := nodeText(&targets[i], r.code)
		if _, foreign := r.foreign[name]; foreign || strings.HasPrefix(name, "$") {
			return false
		}
	}
	return len(targets) > 0
}

// bindTarget keeps a target that the statement declares and replaces one that is
// already a node with a stand-in.
func (r *reactiveRewriter) bindTarget(target *tree_sitter.Node) {
	name := nodeText(target, r.code)
	if _, declared := r.linkable[name]; !declared {
		r.linkable[name] = struct{}{}
		return
	}

	standIn := fmt.Sprintf("%s%d", reactiveStandInPrefix, len(r.standIns))
	r.standIns[standIn] = name
	if target.Kind() == "shorthand_property_identifier_pattern" {
		standIn = name + ": " + standIn
	}
	r.edits = append(r.edits, sourceEdit{int(target.StartByte()), int(target.EndByte()), standIn})
}

func (r *reactiveRewriter) rewriteAsCallback(statement *tree_sitter.Node, body *tree_sitter.Node) {
	open, end := "$(() => {", "});"
	if body.Kind() == "statement_block" {
		// The block is the callback's own body, so that its declarations shadow
		// the way a function's do.
		open, end = "$(() => ", ");"
	}
	r.replaceLead(statement, body, open)
	r.edits = append(r.edits, sourceEdit{int(statement.EndByte()), int(statement.EndByte()), end})
}

// replaceLead replaces everything from the `$` label to the start of next.
func (r *reactiveRewriter) replaceLead(statement *tree_sitter.Node, next *tree_sitter.Node, text string) {
	start, end := int(statement.StartByte()), int(next.StartByte())
	lead := string(r.code[start:end])
	if lastBreak := strings.LastIndexByte(lead, '\n'); lastBreak >= 0 {
		text = r.lineBreaks(start, end) + lead[lastBreak+1:] + text
	}
	r.edits = append(r.edits, sourceEdit{start, end, text})
}

func (r *reactiveRewriter) lineBreaks(start int, end int) string {
	return strings.Repeat("\n", strings.Count(string(r.code[start:end]), "\n"))
}

// assignmentTargets lists the names an assignment target or binding pattern
// binds, or reports false when it also writes to something that is not a name.
func assignmentTargets(pattern *tree_sitter.Node) ([]tree_sitter.Node, bool) {
	if pattern == nil {
		return nil, false
	}

	switch pattern.Kind() {
	case "identifier", "shorthand_property_identifier_pattern":
		return []tree_sitter.Node{*pattern}, true
	case "object_assignment_pattern", "assignment_pattern":
		return assignmentTargets(pattern.ChildByFieldName("left"))
	case "pair_pattern":
		return assignmentTargets(pattern.ChildByFieldName("value"))
	case "object_pattern", "array_pattern", "rest_pattern":
		targets := make([]tree_sitter.Node, 0)
		for i := uint(0); i < pattern.NamedChildCount(); i++ {
			child := pattern.NamedChild(i)
			if child == nil || child.Kind() == "comment" {
				continue
			}
			nested, ok := assignmentTargets(child)
			if !ok {
				return nil, false
			}
			targets = append(targets, nested...)
		}
		return targets, true
	default:
		return nil, false
	}
}

// applySourceEdits applies non-overlapping edits and reports how they moved the
// text that follows each of them on its line.
func applySourceEdits(source string, edits []sourceEdit) (string, []columnShift) {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start < edits[j].start })

	var out strings.Builder
	shifts := make([]columnShift, 0, len(edits))
	copied := 0
	for _, edit := range edits {
		out.WriteString(source[copied:edit.start])
		out.WriteString(edit.text)
		copied = edit.end

		line, column := endPosition(out.String())
		_, original := endPosition(source[:edit.end])
		shifts = append(shifts, columnShift{line: line, column: column, delta: column - original})
	}
	out.WriteString(source[copied:])
	return out.String(), shifts
}

// endPosition returns the 1-based line and column just after text.
func endPosition(text string) (int, int) {
	return strings.Count(text, "\n") + 1, len(text) - strings.LastIndexByte(text, '\n')
}

// restore moves the entries of the rewritten script back to their original
// columns and folds every stand-in into the declaration it stands for.
func (r scriptRewrite) restore(entries []core.Entry) []core.Entry {
	if len(r.shifts) == 0 {
		return entries
	}

	idByName := map[string]int{}
	for _, entry := range entries {
		idByName[declarationName(entry.Decl)] = entry.Id
	}

	kept := make([]core.Entry, 0, len(entries))
	added := map[int]map[int]struct{}{}
	for _, entry := range entries {
		target, isStandIn := r.standIns[declarationName(entry.Decl)]
		if !isStandIn {
			entry.Col = r.originalColumn(entry.Line, entry.Col)
			kept = append(kept, entry)
			continue
		}

		id := idByName[target]
		if added[id] == nil {
			added[id] = map[int]struct{}{}
		}
		for _, dep := range entry.Deps {
			if dep != id {
				added[id][dep] = struct{}{}
			}
		}
	}

	for i := range kept {
		if deps, ok := added[kept[i].Id]; ok {
			kept[i].Deps = mergeDeps(kept[i].Deps, deps)
		}
	}
	return kept
}

func (r scriptRewrite) originalColumn(line int, column int) int {
	delta := 0
	for _, shift := range r.shifts {
		if shift.line == line && shift.column <= column {
			delta = shift.delta
		}
	}
	return column - delta
}
