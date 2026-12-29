package lab

import (
	"os"
	"path/filepath"

	"gohesion/languages/svelte"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_haskell "github.com/tree-sitter/tree-sitter-haskell/bindings/go"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// HasSyntaxError reports whether gohesion's parser for the language fails on
// some part of the file. gohesion analyses such files anyway, so
// declarations or references in the unparsed part can be missing.
func HasSyntaxError(language, project, file string) bool {
	src, err := os.ReadFile(filepath.Join(Src(project), file))
	Check(err)
	if language == "svelte" {
		// The Svelte frontend rewrites some syntax before parsing, so only it can
		// tell what it fails to parse.
		hasError, err := svelte.HasSyntaxError(string(src))
		Check(err)
		return hasError
	}

	parser := tree_sitter.NewParser()
	defer parser.Close()
	switch language {
	case "haskell":
		Check(parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_haskell.Language())))
	default:
		Check(parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())))
	}
	tree := parser.Parse(src, nil)
	defer tree.Close()
	return tree.RootNode().HasError()
}
