package typescript

import (
	"strings"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
)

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

func isFunctionLikeNode(kind string) bool {
	switch kind {
	case "function_declaration", "function", "arrow_function", "generator_function", "method_definition":
		return true
	default:
		return false
	}
}

// isReferenceIdentifierKind reports whether a node kind names something the
// declaration refers to. Object-literal shorthand (`{ alpha }`) is spelled
// `shorthand_property_identifier`, a kind distinct from `identifier`, and is a
// genuine reference to `alpha`.
func isReferenceIdentifierKind(kind string) bool {
	switch kind {
	case "identifier", "type_identifier", "shorthand_property_identifier":
		return true
	default:
		return false
	}
}

// isBindingIdentifierKind reports whether a node kind names something a binding
// pattern introduces. The pattern-side shorthand (`const { alpha } = x`) is
// spelled `shorthand_property_identifier_pattern`.
func isBindingIdentifierKind(kind string) bool {
	switch kind {
	case "identifier", "shorthand_property_identifier_pattern":
		return true
	default:
		return false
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

func isBindingPatternKind(kind string) bool {
	switch kind {
	case "identifier", "object_pattern", "array_pattern", "assignment_pattern", "rest_pattern":
		return true
	default:
		return false
	}
}
