package typescript

import (
	"strings"
	"testing"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

func TestNodeName_NilNodeReturnsEmpty(t *testing.T) {
	if got := nodeName(nil, []byte("const x = 1;")); got != "" {
		t.Fatalf("expected empty name for nil node, got %q", got)
	}
}

func TestNodeName_TrimsIdentifierAndRejectsArrayPatternText(t *testing.T) {
	src := `
	const [a] = input;
	const value = 1;
	`

	tree, code, root := parseTS(t, src)
	defer tree.Close()

	declarators := nodesByKind(root, "variable_declarator")
	if len(declarators) != 2 {
		t.Fatalf("expected 2 variable declarators, got %d", len(declarators))
	}

	sawArrayPattern := false
	sawIdentifier := false
	for _, decl := range declarators {
		nameNode := decl.ChildByFieldName("name")
		rawName := strings.TrimSpace(nameNode.Utf8Text(code))
		got := nodeName(nameNode, code)

		if strings.HasPrefix(rawName, "[") {
			sawArrayPattern = true
			if got != "" {
				t.Fatalf("array pattern name should be ignored, got %q", got)
			}
		}
		if rawName == "value" {
			sawIdentifier = true
			if got != "value" {
				t.Fatalf("expected identifier name 'value', got %q", got)
			}
		}
	}

	if !sawArrayPattern {
		t.Fatalf("expected to find array-pattern declarator")
	}
	if !sawIdentifier {
		t.Fatalf("expected to find identifier declarator")
	}
}

func TestIsFunctionLikeNode(t *testing.T) {
	truthy := []string{"function_declaration", "function", "arrow_function", "generator_function", "method_definition"}
	for _, kind := range truthy {
		if !isFunctionLikeNode(kind) {
			t.Fatalf("expected %q to be function-like", kind)
		}
	}

	falsy := []string{"class_declaration", "identifier", "import_statement"}
	for _, kind := range falsy {
		if isFunctionLikeNode(kind) {
			t.Fatalf("did not expect %q to be function-like", kind)
		}
	}
}

func TestIsBindingPatternKind(t *testing.T) {
	truthy := []string{"identifier", "object_pattern", "array_pattern", "assignment_pattern", "rest_pattern"}
	for _, kind := range truthy {
		if !isBindingPatternKind(kind) {
			t.Fatalf("expected %q to be a binding pattern kind", kind)
		}
	}

	falsy := []string{"type_identifier", "member_expression", "call_expression"}
	for _, kind := range falsy {
		if isBindingPatternKind(kind) {
			t.Fatalf("did not expect %q to be a binding pattern kind", kind)
		}
	}
}

func parseTS(t *testing.T, src string) (*tree_sitter.Tree, []byte, *tree_sitter.Node) {
	t.Helper()
	code := []byte(src)
	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())); err != nil {
		t.Fatalf("set language failed: %v", err)
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		t.Fatalf("expected non-nil parse tree")
	}
	root := tree.RootNode()
	if root == nil {
		t.Fatalf("expected non-nil root node")
	}
	return tree, code, root
}

func nodesByKind(root *tree_sitter.Node, kind string) []*tree_sitter.Node {
	if root == nil {
		return nil
	}

	result := make([]*tree_sitter.Node, 0)
	cursor := root.Walk()
	stack := []tree_sitter.Node{*root}

	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if n.Kind() == kind {
			nCopy := n
			result = append(result, &nCopy)
		}

		children := n.NamedChildren(cursor)
		for i := range children {
			stack = append(stack, children[i])
		}
	}

	return result
}
