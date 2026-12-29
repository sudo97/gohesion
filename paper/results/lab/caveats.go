package lab

import (
	"os"
	"path/filepath"
	"regexp"

	tree_sitter_svelte "github.com/tree-sitter-grammars/tree-sitter-svelte/bindings/go"
	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_haskell "github.com/tree-sitter/tree-sitter-haskell/bindings/go"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// HasSyntaxError reports whether the grammar gohesion uses for the language
// fails on some part of the file. gohesion analyses such files anyway, so
// declarations or references in the unparsed part can be missing.
func HasSyntaxError(language, project, file string) bool {
	src, err := os.ReadFile(filepath.Join(Src(project), file))
	Check(err)
	parser := tree_sitter.NewParser()
	defer parser.Close()
	switch language {
	case "svelte":
		Check(parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_svelte.Language())))
	case "haskell":
		Check(parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_haskell.Language())))
	default:
		Check(parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())))
	}
	tree := parser.Parse(src, nil)
	defer tree.Close()
	return tree.RootNode().HasError()
}

var reactiveStatement = regexp.MustCompile(`(?m)^\s*\$:`)

// HasReactiveStatement reports whether a Svelte component uses `$:` statements,
// which gohesion's Svelte frontend does not analyse.
func HasReactiveStatement(project, file string) bool {
	src, err := os.ReadFile(filepath.Join(Src(project), file))
	Check(err)
	return reactiveStatement.Match(src)
}
