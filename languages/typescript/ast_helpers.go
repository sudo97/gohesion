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

func isBindingPatternKind(kind string) bool {
	switch kind {
	case "identifier", "object_pattern", "array_pattern", "assignment_pattern", "rest_pattern":
		return true
	default:
		return false
	}
}
