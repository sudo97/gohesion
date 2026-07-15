package typescript

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"gohesion/frontend"

	tree_sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_typescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// resolveBarrel groups each recognized barrel (an index file that re-exports
// from local siblings) with the files it re-exports. Files that are not part of
// any barrel fall back to their own single-file module, so a tree with no
// barrels produces the same result as file mode.
func (f TSXFrontend) resolveBarrel(fsys frontend.FS, path string) ([]frontend.Module, error) {
	sources, order, err := f.collectSources(fsys, path)
	if err != nil {
		return nil, err
	}

	consumed := map[string]bool{}
	var modules []frontend.Module

	for _, indexPath := range order {
		if !isIndexFile(indexPath) {
			continue
		}
		members := f.barrelMembers(indexPath, sources)
		if len(members) == 0 {
			continue // an index with no local re-exports is just a file
		}

		files := []frontend.SourceFile{{Path: indexPath, Src: sources[indexPath]}}
		consumed[indexPath] = true
		for _, member := range members {
			files = append(files, frontend.SourceFile{Path: member, Src: sources[member]})
			consumed[member] = true
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		modules = append(modules, frontend.Module{Name: indexPath, Mode: modeBarrel, Files: files})
	}

	for _, p := range order {
		if consumed[p] {
			continue
		}
		modules = append(modules, frontend.Module{
			Name:  p,
			Mode:  modeFile,
			Files: []frontend.SourceFile{{Path: p, Src: sources[p]}},
		})
	}

	sort.Slice(modules, func(i, j int) bool { return modules[i].Name < modules[j].Name })
	return modules, nil
}

// collectSources reads every TS file under path into a path->source map, plus a
// sorted slice of paths for deterministic iteration.
func (f TSXFrontend) collectSources(fsys frontend.FS, path string) (map[string]string, []string, error) {
	sources := map[string]string{}
	var order []string
	walkErr := fsys.WalkFiles(path, func(p string) error {
		if !matchesExtension(p, f.Extensions()) {
			return nil
		}
		data, err := fsys.ReadFile(p)
		if err != nil {
			return fmt.Errorf("error reading %q: %w", p, err)
		}
		sources[p] = string(data)
		order = append(order, p)
		return nil
	})
	if walkErr != nil {
		return nil, nil, walkErr
	}
	sort.Strings(order)
	return sources, order, nil
}

// barrelMembers returns the local sibling files an index re-exports from. It
// returns nil when the index re-exports nothing local, which marks it as a
// plain file rather than a barrel.
func (f TSXFrontend) barrelMembers(indexPath string, sources map[string]string) []string {
	specifiers, err := reexportSpecifiers(sources[indexPath])
	if err != nil {
		return nil
	}

	dir := filepath.Dir(indexPath)
	seen := map[string]bool{}
	var members []string
	for _, specifier := range specifiers {
		if !strings.HasPrefix(specifier, ".") {
			continue // external package, not a local re-export
		}
		resolved, ok := f.resolveLocalSpecifier(dir, specifier, sources)
		if !ok || resolved == indexPath || seen[resolved] {
			continue
		}
		seen[resolved] = true
		members = append(members, resolved)
	}
	return members
}

// resolveLocalSpecifier maps a relative re-export specifier to a known TS file
// within the barrel's directory subtree, trying "<spec>.<ext>" then
// "<spec>/index.<ext>". Specifiers that escape the directory are rejected.
func (f TSXFrontend) resolveLocalSpecifier(dir string, specifier string, sources map[string]string) (string, bool) {
	base := filepath.Join(dir, specifier)

	var candidates []string
	for _, ext := range f.Extensions() {
		candidates = append(candidates, base+ext)
	}
	for _, ext := range f.Extensions() {
		candidates = append(candidates, filepath.Join(base, "index"+ext))
	}

	for _, candidate := range candidates {
		if _, ok := sources[candidate]; !ok {
			continue
		}
		if withinDir(dir, candidate) {
			return candidate, true
		}
	}
	return "", false
}

func withinDir(dir string, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isIndexFile(path string) bool {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	return strings.EqualFold(strings.TrimSuffix(name, ext), "index")
}

// reexportSpecifiers returns the module specifier of every
// `export ... from '<specifier>'` statement in src. It covers the `export *`,
// `export * as ns`, `export { a, b as c }`, and `export type { T }` re-export
// forms; plain `export { x }` (no `from`) has no specifier and is ignored.
func reexportSpecifiers(src string) ([]string, error) {
	code := []byte(src)

	parser := tree_sitter.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(tree_sitter.NewLanguage(tree_sitter_typescript.LanguageTSX())); err != nil {
		return nil, err
	}

	tree := parser.Parse(code, nil)
	if tree == nil {
		return nil, fmt.Errorf("failed to parse source")
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed tree has no root")
	}

	var specifiers []string
	for i := uint(0); i < root.NamedChildCount(); i++ {
		node := root.NamedChild(i)
		if node.Kind() != "export_statement" {
			continue
		}
		source := node.ChildByFieldName("source")
		if source == nil {
			continue
		}
		specifier := strings.Trim(strings.TrimSpace(source.Utf8Text(code)), "'\"`")
		if specifier != "" {
			specifiers = append(specifiers, specifier)
		}
	}
	return specifiers, nil
}
