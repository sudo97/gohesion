package frontend

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestWithIgnore_SkipsFilesMatchingGlobByBaseName(t *testing.T) {
	root := t.TempDir()
	writeFSFile(t, filepath.Join(root, "a.go"), "package p")
	writeFSFile(t, filepath.Join(root, "a_test.go"), "package p")
	writeFSFile(t, filepath.Join(root, "sub", "c_test.go"), "package q")
	writeFSFile(t, filepath.Join(root, "keep.ts"), "const x = 1")

	fsys := WithIgnore(OSFileSystem(), []string{"*_test.go"})

	got := walked(t, fsys, root)
	want := []string{filepath.Join(root, "a.go"), filepath.Join(root, "keep.ts")}
	if !equalPaths(got, want) {
		t.Fatalf("ignore glob mismatch\nwant: %v\ngot:  %v", want, got)
	}
}

func TestWithIgnore_MultiplePatterns(t *testing.T) {
	root := t.TempDir()
	writeFSFile(t, filepath.Join(root, "a.ts"), "")
	writeFSFile(t, filepath.Join(root, "a.test.ts"), "")
	writeFSFile(t, filepath.Join(root, "a.spec.ts"), "")

	fsys := WithIgnore(OSFileSystem(), []string{"*.test.ts", "*.spec.ts"})

	got := walked(t, fsys, root)
	if !equalPaths(got, []string{filepath.Join(root, "a.ts")}) {
		t.Fatalf("expected only a.ts, got %v", got)
	}
}

func TestWithIgnore_NoPatternsReturnsOriginal(t *testing.T) {
	fsys := OSFileSystem()
	if WithIgnore(fsys, nil) != fsys {
		t.Fatalf("expected WithIgnore with no patterns to return the original FS")
	}
}

func TestWithIgnore_ReadFilePassesThrough(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.go")
	writeFSFile(t, path, "package p")

	fsys := WithIgnore(OSFileSystem(), []string{"*_test.go"})
	data, err := fsys.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile through wrapper failed: %v", err)
	}
	if string(data) != "package p" {
		t.Fatalf("unexpected contents: %q", data)
	}
}

func walked(t *testing.T, fsys FS, root string) []string {
	t.Helper()
	var paths []string
	if err := fsys.WalkFiles(root, func(p string) error {
		paths = append(paths, p)
		return nil
	}); err != nil {
		t.Fatalf("walk failed: %v", err)
	}
	sort.Strings(paths)
	return paths
}

func writeFSFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func equalPaths(a []string, b []string) bool {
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
