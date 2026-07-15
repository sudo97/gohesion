package golang

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"gohesion/core"
	"gohesion/frontend"
)

type Frontend struct{}

func NewFrontend() frontend.Frontend {
	return Frontend{}
}

func (Frontend) LanguageID() string {
	return "go"
}

func (Frontend) Extensions() []string {
	return []string{".go"}
}

func (Frontend) Modes() []string {
	return []string{"package"}
}

type packageKey struct {
	dir string
	pkg string
}

// Resolve groups the .go files of each package (a directory + package clause)
// into one module. A directory input yields one module per package found
// beneath it; a single-file input still expands to its whole enclosing package.
// (File exclusion, e.g. of *_test.go, is applied generically upstream via
// frontend.WithIgnore, so it needs no handling here.)
func (f Frontend) Resolve(fsys frontend.FS, path string, _ frontend.ResolveOptions) ([]frontend.Module, error) {
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("error reading input path: %w", err)
	}

	// A Go package is one directory, so a file expands to its own directory.
	filter := walkFilter{root: path, singleDir: false}
	if !info.IsDir() {
		filter.root, filter.singleDir = filepath.Dir(path), true
	}

	groups, order, err := collectPackages(fsys, filter)
	if err != nil {
		return nil, err
	}
	return buildPackageModules(order, groups), nil
}

// walkFilter decides which walked paths belong to the package(s) being resolved.
type walkFilter struct {
	root      string
	singleDir bool
}

func (w walkFilter) includes(path string) bool {
	if !isGoFile(path) {
		return false
	}
	if w.singleDir {
		return filepath.Dir(path) == w.root // a package never spans directories
	}
	return true
}

// collectPackages walks the filter's root and buckets included .go files by
// (directory, package clause).
func collectPackages(fsys frontend.FS, filter walkFilter) (map[packageKey][]frontend.SourceFile, []packageKey, error) {
	groups := map[packageKey][]frontend.SourceFile{}
	var order []packageKey

	err := fsys.WalkFiles(filter.root, func(p string) error {
		if !filter.includes(p) {
			return nil
		}
		src, err := readSource(fsys, p)
		if err != nil {
			return err
		}
		key := packageKey{dir: filepath.Dir(p), pkg: packageName(src)}
		if _, seen := groups[key]; !seen {
			order = append(order, key)
		}
		groups[key] = append(groups[key], frontend.SourceFile{Path: p, Src: src})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return groups, order, nil
}

func buildPackageModules(order []packageKey, groups map[packageKey][]frontend.SourceFile) []frontend.Module {
	sort.Slice(order, func(i, j int) bool {
		if order[i].dir != order[j].dir {
			return order[i].dir < order[j].dir
		}
		return order[i].pkg < order[j].pkg
	})

	packagesPerDir := map[string]int{}
	for _, key := range order {
		packagesPerDir[key.dir]++
	}

	modules := make([]frontend.Module, 0, len(order))
	for _, key := range order {
		files := groups[key]
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		modules = append(modules, frontend.Module{
			Name:  moduleName(key, packagesPerDir[key.dir]),
			Mode:  "package",
			Files: files,
		})
	}
	return modules
}

// moduleName disambiguates the directory with the package clause only when the
// directory holds more than one package (e.g. `foo` alongside external tests
// `foo_test`); otherwise the directory alone is the name.
func moduleName(key packageKey, packagesInDir int) string {
	if packagesInDir > 1 {
		return key.dir + " [" + key.pkg + "]"
	}
	return key.dir
}

func isGoFile(path string) bool {
	return strings.ToLower(filepath.Ext(path)) == ".go"
}

func readSource(fsys frontend.FS, path string) (string, error) {
	data, err := fsys.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("error reading %q: %w", path, err)
	}
	return string(data), nil
}

// Analyze parses every file of the package into one declaration graph.
func (f Frontend) Analyze(m frontend.Module) ([]core.Entry, error) {
	return analyzePackage(m.Files)
}

// packageName extracts the package clause identifier, skipping line and block
// comments (license headers). Returns "" if no clause precedes the first real
// statement.
func packageName(src string) string {
	inBlockComment := false
	for _, raw := range strings.Split(src, "\n") {
		line := stripComments(strings.TrimSpace(raw), &inBlockComment)
		if line == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "package "); ok {
			return strings.TrimSpace(rest)
		}
		return "" // first meaningful line was not a package clause
	}
	return ""
}

// stripComments removes line and block comments from a single line, threading
// the "inside a block comment" state across lines via inBlock.
func stripComments(line string, inBlock *bool) string {
	if *inBlock {
		end := strings.Index(line, "*/")
		if end < 0 {
			return ""
		}
		line = strings.TrimSpace(line[end+2:])
		*inBlock = false
	}
	if idx := strings.Index(line, "//"); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	return stripBlockCommentStart(line, inBlock)
}

// stripBlockCommentStart handles a `/*` opening: either a closed `/* … */` span
// on the same line, or the start of a multi-line block comment.
func stripBlockCommentStart(line string, inBlock *bool) string {
	start := strings.Index(line, "/*")
	if start < 0 {
		return line
	}
	if end := strings.Index(line, "*/"); end > start {
		return strings.TrimSpace(line[:start] + " " + line[end+2:])
	}
	*inBlock = true
	return strings.TrimSpace(line[:start])
}
