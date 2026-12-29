package svelte

import (
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

var runeNames = map[string]struct{}{
	"$state": {}, "$derived": {}, "$effect": {}, "$props": {}, "$bindable": {}, "$inspect": {}, "$host": {},
}

// storeReferenceEdits spells every `$store` that subscribes to a store the script
// declares as `store`. Svelte rejects a `$store` whose store is shadowed by a
// local variable, so dropping the prefix cannot change what the name refers to.
func storeReferenceEdits(root *tree_sitter.Node, code []byte, declared map[string]struct{}) []sourceEdit {
	edits := make([]sourceEdit, 0)
	walkNamedNodes(root, func(node *tree_sitter.Node) {
		shorthand := node.Kind() == "shorthand_property_identifier" || node.Kind() == "shorthand_property_identifier_pattern"
		if node.Kind() != "identifier" && !shorthand {
			return
		}

		name := nodeText(node, code)
		store, isReference := strings.CutPrefix(name, "$")
		if _, ok := declared[store]; !isReference || !ok || isRuneCall(node, name) {
			return
		}
		if shorthand {
			store = name + ": " + store
		}
		edits = append(edits, sourceEdit{int(node.StartByte()), int(node.EndByte()), store})
	})
	return edits
}

// isRuneCall reports whether the name is a rune being called, directly or through
// a member such as `$state.raw(...)`.
func isRuneCall(node *tree_sitter.Node, name string) bool {
	if _, ok := runeNames[name]; !ok {
		return false
	}

	callee := node
	if parent := node.Parent(); parent != nil && parent.Kind() == "member_expression" {
		callee = parent
	}
	call := callee.Parent()
	if call == nil || call.Kind() != "call_expression" {
		return false
	}
	function := call.ChildByFieldName("function")
	return function != nil && function.StartByte() == callee.StartByte() && function.EndByte() == callee.EndByte()
}
