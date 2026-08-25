package svelte

import (
	"fmt"
	"strings"

	"gohesion/core"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

type scriptHookSpec struct {
	decl             string
	includeCalleeDep bool
}

var scriptHookAllowlist = map[string]scriptHookSpec{
	"onMount":      {decl: "hook onMount", includeCalleeDep: true},
	"onDestroy":    {decl: "hook onDestroy", includeCalleeDep: true},
	"beforeUpdate": {decl: "hook beforeUpdate", includeCalleeDep: true},
	"afterUpdate":  {decl: "hook afterUpdate", includeCalleeDep: true},
	"$effect":      {decl: "hook $effect", includeCalleeDep: false},
	"$effect.pre":  {decl: "hook $effect.pre", includeCalleeDep: false},
}

func extractOnMountHookEntries(scriptSource string, lineOffset int, nameToID map[string]int, startID int) ([]core.Entry, error) {
	if strings.TrimSpace(scriptSource) == "" {
		return nil, nil
	}

	code := []byte(scriptSource)
	root, cleanup, err := parseScriptRoot(code)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	hookEntries := make([]core.Entry, 0)
	nextID := startID
	for _, call := range topLevelCallExpressions(root) {
		entry, ok := hookEntryFromCall(call, code, lineOffset, nameToID)
		if !ok {
			continue
		}
		entry.Id = nextID
		hookEntries = append(hookEntries, entry)
		nextID++
	}

	return hookEntries, nil
}

func parseScriptRoot(code []byte) (*tree_sitter.Node, func(), error) {
	parser := tree_sitter.NewParser()
	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())); err != nil {
		parser.Close()
		return nil, nil, err
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		parser.Close()
		return nil, nil, fmt.Errorf("failed to parse script source for hooks")
	}

	root := tree.RootNode()
	if root == nil {
		tree.Close()
		parser.Close()
		return nil, nil, fmt.Errorf("parsed script tree has no root")
	}

	cleanup := func() {
		tree.Close()
		parser.Close()
	}
	return root, cleanup, nil
}

func hookEntryFromCall(call *tree_sitter.Node, code []byte, lineOffset int, nameToID map[string]int) (core.Entry, bool) {
	hookName, hookDecl, includeCalleeDep, ok := scriptHookCallInfo(call, code)
	if !ok {
		return core.Entry{}, false
	}

	callback := firstCallbackArgument(call)
	if callback == nil {
		return core.Entry{}, false
	}

	deps := mergedHookDeps(hookDepsInput{
		hookName:         hookName,
		includeCalleeDep: includeCalleeDep,
		callback:         callback,
		code:             code,
		nameToID:         nameToID,
	})
	if len(deps) == 0 {
		return core.Entry{}, false
	}

	return core.Entry{
		Decl: hookDecl,
		Line: lineOffset + int(call.StartPosition().Row) + 1,
		Col:  int(call.StartPosition().Column) + 1,
		Deps: deps,
	}, true
}

type hookDepsInput struct {
	hookName         string
	includeCalleeDep bool
	callback         *tree_sitter.Node
	code             []byte
	nameToID         map[string]int
}

func mergedHookDeps(input hookDepsInput) []int {
	depsSet := map[int]struct{}{}
	if input.includeCalleeDep {
		if hookImportID, exists := input.nameToID[input.hookName]; exists {
			depsSet[hookImportID] = struct{}{}
		}
	}
	for _, depID := range callbackDeps(input.callback, input.code, input.nameToID) {
		depsSet[depID] = struct{}{}
	}
	return sortedDepIDs(depsSet)
}

func topLevelCallExpressions(root *tree_sitter.Node) []*tree_sitter.Node {
	calls := make([]*tree_sitter.Node, 0)
	if root == nil {
		return calls
	}

	for i := uint(0); i < root.NamedChildCount(); i++ {
		node := root.NamedChild(i)
		if node == nil {
			continue
		}
		if call := callExpressionFromTopLevelNode(node); call != nil {
			calls = append(calls, call)
		}
	}
	return calls
}

func callExpressionFromTopLevelNode(node *tree_sitter.Node) *tree_sitter.Node {
	if node == nil {
		return nil
	}

	switch node.Kind() {
	case "expression_statement":
		return callInExpressionStatement(node)
	case "call_expression":
		return node
	case "export_statement":
		return firstCallInChildren(node)
	default:
		return nil
	}
}

func callInExpressionStatement(node *tree_sitter.Node) *tree_sitter.Node {
	if expr := node.ChildByFieldName("expression"); expr != nil && expr.Kind() == "call_expression" {
		return expr
	}
	for i := uint(0); i < node.NamedChildCount(); i++ {
		child := node.NamedChild(i)
		if child != nil && child.Kind() == "call_expression" {
			return child
		}
	}
	return nil
}

func firstCallInChildren(node *tree_sitter.Node) *tree_sitter.Node {
	for i := uint(0); i < node.NamedChildCount(); i++ {
		if call := callExpressionFromTopLevelNode(node.NamedChild(i)); call != nil {
			return call
		}
	}
	return nil
}

func scriptHookCallInfo(callExpr *tree_sitter.Node, code []byte) (hookName string, hookDecl string, includeCalleeDep bool, ok bool) {
	if callExpr == nil || callExpr.Kind() != "call_expression" {
		return "", "", false, false
	}
	callee := callExpr.ChildByFieldName("function")
	if callee == nil {
		return "", "", false, false
	}

	calleeText := strings.TrimSpace(callee.Utf8Text(code))
	spec, ok := scriptHookAllowlist[calleeText]
	if !ok {
		return "", "", false, false
	}
	return calleeText, spec.decl, spec.includeCalleeDep, true
}

func firstCallbackArgument(callExpr *tree_sitter.Node) *tree_sitter.Node {
	if callExpr == nil {
		return nil
	}
	args := callExpr.ChildByFieldName("arguments")
	if args == nil {
		return nil
	}
	for i := uint(0); i < args.NamedChildCount(); i++ {
		child := args.NamedChild(i)
		if child == nil {
			continue
		}
		switch child.Kind() {
		case "arrow_function", "function", "identifier", "member_expression":
			return child
		}
	}
	return nil
}

func callbackDeps(callback *tree_sitter.Node, code []byte, nameToID map[string]int) []int {
	refs := collectIdentifierNames(callback, code)
	locals := collectLocalBindings(callback, code)

	depsSet := map[int]struct{}{}
	for _, ref := range refs {
		if _, isLocal := locals[ref]; isLocal {
			continue
		}
		depID, ok := nameToID[ref]
		if !ok {
			continue
		}
		depsSet[depID] = struct{}{}
	}
	return sortedDepIDs(depsSet)
}

func collectIdentifierNames(root *tree_sitter.Node, code []byte) []string {
	return collectUniqueNames(root, func(node *tree_sitter.Node) (string, bool) {
		// Object-literal shorthand (`send({ alpha })`) is spelled
		// `shorthand_property_identifier`, a kind distinct from `identifier`, and
		// is a genuine reference to `alpha`.
		if node == nil || !isReferenceIdentifierKind(node.Kind()) {
			return "", false
		}
		return strings.TrimSpace(node.Utf8Text(code)), true
	})
}

func isReferenceIdentifierKind(kind string) bool {
	return kind == "identifier" || kind == "shorthand_property_identifier"
}

func collectLocalBindings(root *tree_sitter.Node, code []byte) map[string]struct{} {
	locals := map[string]struct{}{}
	collectScopedLocalBindings(root, 0, locals, code)
	return locals
}

// collectScopedLocalBindings gathers the names that shadow module-level
// declarations inside a callback, tracking how many nested blocks enclose each node
// relative to the nearest enclosing function. A `const` declared in a nested block
// only shadows within that block, so counting it as a shadow for the whole callback
// drops real references.
func collectScopedLocalBindings(node *tree_sitter.Node, blockDepth int, dst map[string]struct{}, code []byte) {
	if node == nil {
		return
	}

	if blockDepth == 0 {
		switch node.Kind() {
		case "variable_declarator", "function_declaration":
			addBindingNames(dst, node.ChildByFieldName("name"), code)
		}
	}
	if node.Kind() == "catch_clause" {
		addBindingNames(dst, node.ChildByFieldName("parameter"), code)
	}
	if isFunctionLikeNode(node.Kind()) {
		addFunctionParameterBindings(dst, node, code)
	}

	childDepth := childBlockDepth(node, blockDepth)
	for i := uint(0); i < node.NamedChildCount(); i++ {
		collectScopedLocalBindings(node.NamedChild(i), childDepth, dst, code)
	}
}

// childBlockDepth reports the block depth that a node's children sit at. A
// function body resets the depth because it starts a fresh statement list; any
// other block (a bare block, an `if`/`for`/`try` body) nests one level deeper.
func childBlockDepth(node *tree_sitter.Node, blockDepth int) int {
	if node.Kind() != "statement_block" {
		return blockDepth
	}
	if isFunctionBodyBlock(node) {
		return 0
	}
	return blockDepth + 1
}

func isFunctionBodyBlock(block *tree_sitter.Node) bool {
	parent := block.Parent()
	return parent != nil && isFunctionLikeNode(parent.Kind())
}

func isFunctionLikeNode(kind string) bool {
	switch kind {
	case "function_declaration", "function", "arrow_function", "generator_function", "method_definition":
		return true
	default:
		return false
	}
}

func addFunctionParameterBindings(dst map[string]struct{}, fn *tree_sitter.Node, code []byte) {
	if fn == nil {
		return
	}
	if params := fn.ChildByFieldName("parameters"); params != nil {
		for i := uint(0); i < params.NamedChildCount(); i++ {
			param := params.NamedChild(i)
			if param == nil {
				continue
			}
			if pattern := param.ChildByFieldName("pattern"); pattern != nil {
				addBindingNames(dst, pattern, code)
				continue
			}
			if name := param.ChildByFieldName("name"); name != nil {
				addBindingNames(dst, name, code)
				continue
			}
			addBindingNames(dst, param, code)
		}
	}
	if singleParam := fn.ChildByFieldName("parameter"); singleParam != nil {
		addBindingNames(dst, singleParam, code)
	}
}

func addBindingNames(dst map[string]struct{}, root *tree_sitter.Node, code []byte) {
	for _, name := range collectBindingIdentifiers(root, code) {
		dst[name] = struct{}{}
	}
}

func collectBindingIdentifiers(root *tree_sitter.Node, code []byte) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)

	walkBindingPattern(root, func(node *tree_sitter.Node) {
		if !isBindingIdentifierKind(node.Kind()) {
			return
		}
		name := strings.TrimSpace(node.Utf8Text(code))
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

func isBindingIdentifierKind(kind string) bool {
	return kind == "identifier" || kind == "shorthand_property_identifier_pattern"
}

// walkBindingPattern visits the nodes of a binding pattern but does not descend
// into the value side of a pattern default (`{ value = THRESHOLD }`,
// `[value = THRESHOLD]`). The default expression is a reference resolved in the
// enclosing scope, not a name the pattern binds.
func walkBindingPattern(root *tree_sitter.Node, visit func(*tree_sitter.Node)) {
	if root == nil {
		return
	}

	visit(root)

	if bound, isDefault := patternDefaultBoundSide(root); isDefault {
		walkBindingPattern(bound, visit)
		return
	}

	for i := uint(0); i < root.NamedChildCount(); i++ {
		walkBindingPattern(root.NamedChild(i), visit)
	}
}

// patternDefaultBoundSide returns the side of a pattern default that actually
// binds names, and whether the node is a pattern default at all.
func patternDefaultBoundSide(node *tree_sitter.Node) (*tree_sitter.Node, bool) {
	switch node.Kind() {
	case "object_assignment_pattern", "assignment_pattern":
		if left := node.ChildByFieldName("left"); left != nil {
			return left, true
		}
		return node.NamedChild(0), true
	default:
		return nil, false
	}
}

func collectUniqueNames(root *tree_sitter.Node, extract func(*tree_sitter.Node) (string, bool)) []string {
	if root == nil {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0)
	walkNamedNodes(root, func(node *tree_sitter.Node) {
		name, ok := extract(node)
		if !ok || name == "" {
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
