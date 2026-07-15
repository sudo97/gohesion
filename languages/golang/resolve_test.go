package golang

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"gohesion/frontend"
)

func TestGoModes_PackageOnly(t *testing.T) {
	modes := Frontend{}.Modes()
	if len(modes) != 1 || modes[0] != "package" {
		t.Fatalf("expected exactly [\"package\"], got %v", modes)
	}
}

func TestGoResolve_SingleFileInputExpandsToWholePackage(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.go")
	fileB := filepath.Join(dir, "b.go")
	writeGo(t, fileA, "package p\nfunc A() { B() }\n")
	writeGo(t, fileB, "package p\nfunc B() {}\n")

	// Pointing at a single file must still resolve the whole enclosing package.
	modules := resolveGo(t, fileA)
	if len(modules) != 1 {
		t.Fatalf("expected 1 package module, got %d: %v", len(modules), moduleNamesGo(modules))
	}
	if got := filePathsGo(modules[0]); !equalStrings(got, []string{fileA, fileB}) {
		t.Fatalf("expected the module to hold both package files, got %v", got)
	}
	if modules[0].Mode != "package" {
		t.Fatalf("expected module mode \"package\", got %q", modules[0].Mode)
	}
}

func TestGoResolve_DirectoryGroupsFilesIntoOnePackage(t *testing.T) {
	dir := t.TempDir()
	fileA := filepath.Join(dir, "a.go")
	fileB := filepath.Join(dir, "b.go")
	writeGo(t, fileA, "package p\nfunc A() {}\n")
	writeGo(t, fileB, "package p\nfunc B() {}\n")

	modules := resolveGo(t, dir)
	if len(modules) != 1 {
		t.Fatalf("expected 1 package module, got %d: %v", len(modules), moduleNamesGo(modules))
	}
	if got := filePathsGo(modules[0]); !equalStrings(got, []string{fileA, fileB}) {
		t.Fatalf("expected both files in one package module, got %v", got)
	}
}

func TestGoResolve_EachDirectoryIsItsOwnPackage(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "one", "one.go")
	two := filepath.Join(root, "two", "two.go")
	writeGo(t, one, "package one\nfunc One() {}\n")
	writeGo(t, two, "package two\nfunc Two() {}\n")

	modules := resolveGo(t, root)
	if len(modules) != 2 {
		t.Fatalf("expected 2 package modules (one per directory), got %d: %v", len(modules), moduleNamesGo(modules))
	}
	for _, m := range modules {
		if len(m.Files) != 1 {
			t.Fatalf("expected each package module to hold its single file, got %d for %q", len(m.Files), m.Name)
		}
	}
}

func TestGoResolve_DisambiguatesMultiplePackagesInOneDir(t *testing.T) {
	dir := t.TempDir()
	writeGo(t, filepath.Join(dir, "a.go"), "package p\nfunc A() {}\n")
	writeGo(t, filepath.Join(dir, "a_test.go"), "package p_test\nfunc TestA() {}\n")

	modules := resolveGo(t, dir)
	if len(modules) != 2 {
		t.Fatalf("expected 2 modules (p and p_test), got %d: %v", len(modules), moduleNamesGo(modules))
	}

	names := moduleNamesGo(modules)
	sort.Strings(names)
	// Both share the directory, so each must be disambiguated by package clause.
	if names[0] != dir+" [p]" || names[1] != dir+" [p_test]" {
		t.Fatalf("expected names disambiguated by package clause, got %v", names)
	}
}

func TestGoResolve_SinglePackageDirIsNotDisambiguated(t *testing.T) {
	dir := t.TempDir()
	writeGo(t, filepath.Join(dir, "a.go"), "package p\nfunc A() {}\n")

	modules := resolveGo(t, dir)
	if len(modules) != 1 || modules[0].Name != dir {
		t.Fatalf("expected a single module named %q, got %v", dir, moduleNamesGo(modules))
	}
}

func TestGoResolve_IgnorePatternExcludesTestFiles(t *testing.T) {
	dir := t.TempDir()
	prod := filepath.Join(dir, "a.go")
	writeGo(t, prod, "package p\nfunc A() {}\n")
	writeGo(t, filepath.Join(dir, "a_test.go"), "package p\nfunc TestA() {}\n")      // in-package test
	writeGo(t, filepath.Join(dir, "b_test.go"), "package p_test\nfunc TestB() {}\n") // external test package

	// Default includes tests: the in-package test merges into p, the external
	// test package is its own module -> 2 modules.
	if got := len(resolveGo(t, dir)); got != 2 {
		t.Fatalf("expected 2 modules with tests included, got %d", got)
	}

	// The generic WithIgnore wrapper drops every *_test.go, so only production
	// a.go survives and the external test package disappears.
	fsys := frontend.WithIgnore(frontend.OSFileSystem(), []string{"*_test.go"})
	modules, err := Frontend{}.Resolve(fsys, dir, frontend.ResolveOptions{Mode: "package"})
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if len(modules) != 1 {
		t.Fatalf("expected 1 module once *_test.go is ignored, got %d: %v", len(modules), moduleNamesGo(modules))
	}
	if got := filePathsGo(modules[0]); !equalStrings(got, []string{prod}) {
		t.Fatalf("expected only the production file, got %v", got)
	}
	if modules[0].Name != dir {
		t.Fatalf("expected clean name %q once the external test package is gone, got %q", dir, modules[0].Name)
	}
}

// --- helpers ---

func resolveGo(t *testing.T, path string) []frontend.Module {
	t.Helper()
	modules, err := Frontend{}.Resolve(frontend.OSFileSystem(), path, frontend.ResolveOptions{Mode: "package"})
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	return modules
}

func writeGo(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("failed to create dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

func moduleNamesGo(modules []frontend.Module) []string {
	names := make([]string, 0, len(modules))
	for _, m := range modules {
		names = append(names, m.Name)
	}
	return names
}

func filePathsGo(m frontend.Module) []string {
	paths := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		paths = append(paths, f.Path)
	}
	sort.Strings(paths)
	return paths
}

func equalStrings(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
