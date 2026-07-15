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
func (f Frontend) Resolve(fsys frontend.FS, path string, _ string) ([]frontend.Module, error) {
	info, err := fsys.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("error reading input path: %w", err)
	}

	// A Go package is one directory, so a file expands to its own directory.
	root, singleDir := path, false
	if !info.IsDir() {
		root, singleDir = filepath.Dir(path), true
	}

	groups, order, err := collectPackages(fsys, root, singleDir)
	if err != nil {
		return nil, err
	}
	return buildPackageModules(order, groups), nil
}

// collectPackages walks root and buckets .go files by (directory, package
// clause). When singleDir is set (single-file input), only files directly in
// root are kept, since a package never spans directories.
func collectPackages(fsys frontend.FS, root string, singleDir bool) (map[packageKey][]frontend.SourceFile, []packageKey, error) {
	groups := map[packageKey][]frontend.SourceFile{}
	var order []packageKey

	err := fsys.WalkFiles(root, func(p string) error {
		dir := filepath.Dir(p)
		if !includeGoFile(p, dir, root, singleDir) {
			return nil
		}
		src, err := readSource(fsys, p)
		if err != nil {
			return err
		}
		key := packageKey{dir: dir, pkg: packageName(src)}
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

	modules := make([]frontend.Module, 0, len(order))
	for _, key := range order {
		files := groups[key]
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		modules = append(modules, frontend.Module{Name: key.dir, Mode: "package", Files: files})
	}
	return modules
}

func isGoFile(path string) bool {
	return strings.ToLower(filepath.Ext(path)) == ".go"
}

// includeGoFile reports whether a walked path belongs to the package being
// resolved: it must be a .go file, and for single-file input it must live
// directly in the target directory (a package never spans directories).
func includeGoFile(path string, dir string, root string, singleDir bool) bool {
	if !isGoFile(path) {
		return false
	}
	if singleDir {
		return dir == root
	}
	return true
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
