package typescript

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"gohesion/frontend"
)

// Barrel mode tries to recognize barrels (an index that re-exports from local
// siblings) and group them; anything it can't recognize falls back to a
// single-file module, so with no barrels it behaves exactly like file mode.

func TestResolveBarrel_GroupsIndexWithReexportedSiblings(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "index.ts")
	fileA := filepath.Join(root, "a.ts")
	fileB := filepath.Join(root, "b.ts")
	standalone := filepath.Join(root, "c.ts")

	writeTSFile(t, index, "export * from './a'\nexport { b } from './b'\n")
	writeTSFile(t, fileA, "export const a = 1\n")
	writeTSFile(t, fileB, "export const b = 2\n")
	writeTSFile(t, standalone, "export const c = 3\n")

	modules := resolveBarrelModules(t, root)
	if len(modules) != 2 {
		t.Fatalf("expected 2 modules (1 barrel + 1 standalone), got %d: %v", len(modules), moduleNames(modules))
	}

	barrel := moduleByName(t, modules, index)
	if barrel.Mode != "barrel" {
		t.Fatalf("expected index module mode %q, got %q", "barrel", barrel.Mode)
	}
	wantFiles := []string{fileA, fileB, index}
	if got := filePaths(barrel); !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("barrel files mismatch\nwant: %v\ngot:  %v", wantFiles, got)
	}

	loose := moduleByName(t, modules, standalone)
	if loose.Mode != "file" {
		t.Fatalf("expected non-reexported file to fall back to mode %q, got %q", "file", loose.Mode)
	}
	if got := filePaths(loose); !reflect.DeepEqual(got, []string{standalone}) {
		t.Fatalf("standalone module should hold only its own file, got %v", got)
	}
}

func TestResolveBarrel_FallsBackToSingleFileWhenNoBarrel(t *testing.T) {
	root := t.TempDir()
	fileA := filepath.Join(root, "a.ts")
	fileB := filepath.Join(root, "b.ts")

	writeTSFile(t, fileA, "export const a = 1\n")
	writeTSFile(t, fileB, "export const b = a\n")

	barrelModules := resolveBarrelModules(t, root)

	// With no barrels, barrel mode must produce exactly the file-mode result.
	fileModules, err := NewFrontend().Resolve(frontend.OSFileSystem(), root, frontend.ResolveOptions{Mode: "file"})
	if err != nil {
		t.Fatalf("resolve file mode failed: %v", err)
	}
	if !reflect.DeepEqual(barrelModules, fileModules) {
		t.Fatalf("barrel mode without barrels should equal file mode\nbarrel: %#v\nfile:   %#v", barrelModules, fileModules)
	}
	for _, m := range barrelModules {
		if m.Mode != "file" {
			t.Fatalf("expected fallback module mode %q, got %q for %q", "file", m.Mode, m.Name)
		}
		if len(m.Files) != 1 {
			t.Fatalf("expected single-file fallback module for %q, got %d files", m.Name, len(m.Files))
		}
	}
}

func TestResolveBarrel_IndexWithoutLocalReexportsIsPlainFile(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "index.ts")
	fileA := filepath.Join(root, "a.ts")

	// index.ts declares its own symbols and does not re-export from siblings.
	writeTSFile(t, index, "export const x = 1\nexport function y() { return x }\n")
	writeTSFile(t, fileA, "export const a = 1\n")

	modules := resolveBarrelModules(t, root)
	if len(modules) != 2 {
		t.Fatalf("expected 2 single-file modules, got %d: %v", len(modules), moduleNames(modules))
	}

	indexModule := moduleByName(t, modules, index)
	if indexModule.Mode != "file" {
		t.Fatalf("a non-re-exporting index should be a plain file, got mode %q", indexModule.Mode)
	}
	if got := filePaths(indexModule); !reflect.DeepEqual(got, []string{index}) {
		t.Fatalf("index module should hold only itself, got %v", got)
	}
}

func TestResolveBarrel_IgnoresExternalAndDirectoryEscapingReexports(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "pkg", "index.ts")
	local := filepath.Join(root, "pkg", "local.ts")
	sibling := filepath.Join(root, "q.ts") // outside pkg/, referenced via ../q

	writeTSFile(t, index, "export * from 'react'\nexport { z } from './local'\nexport { q } from '../q'\n")
	writeTSFile(t, local, "export const z = 1\n")
	writeTSFile(t, sibling, "export const q = 2\n")

	modules := resolveBarrelModules(t, root)
	if len(modules) != 2 {
		t.Fatalf("expected 2 modules (barrel + escaping sibling), got %d: %v", len(modules), moduleNames(modules))
	}

	barrel := moduleByName(t, modules, index)
	if barrel.Mode != "barrel" {
		t.Fatalf("expected barrel mode, got %q", barrel.Mode)
	}
	// Only the local re-export is grouped; the external ('react') and the
	// directory-escaping ('../q') re-exports are not.
	wantFiles := []string{index, local}
	if got := filePaths(barrel); !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("barrel files mismatch\nwant: %v\ngot:  %v", wantFiles, got)
	}

	escaping := moduleByName(t, modules, sibling)
	if escaping.Mode != "file" {
		t.Fatalf("expected escaping sibling to be a standalone file module, got mode %q", escaping.Mode)
	}
}

func TestResolveBarrel_DetectsStarNamedAliasAndTypeReexportForms(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "index.ts")
	files := map[string]string{
		"a.ts":     "export const a = 1\n",
		"b.ts":     "export const b = 2\n",
		"c.ts":     "export const c = 3\n",
		"d.ts":     "export const d = 4\n",
		"types.ts": "export type T = number\n",
	}
	for name, src := range files {
		writeTSFile(t, filepath.Join(root, name), src)
	}
	writeTSFile(t, index,
		"export * from './a'\n"+
			"export * as ns from './b'\n"+
			"export { c } from './c'\n"+
			"export { d as dd } from './d'\n"+
			"export type { T } from './types'\n",
	)

	modules := resolveBarrelModules(t, root)
	if len(modules) != 1 {
		t.Fatalf("expected a single barrel module capturing every re-export form, got %d: %v", len(modules), moduleNames(modules))
	}

	barrel := modules[0]
	if barrel.Mode != "barrel" {
		t.Fatalf("expected barrel mode, got %q", barrel.Mode)
	}
	want := []string{
		filepath.Join(root, "a.ts"),
		filepath.Join(root, "b.ts"),
		filepath.Join(root, "c.ts"),
		filepath.Join(root, "d.ts"),
		index,
		filepath.Join(root, "types.ts"),
	}
	sort.Strings(want)
	if got := filePaths(barrel); !reflect.DeepEqual(got, want) {
		t.Fatalf("barrel files mismatch\nwant: %v\ngot:  %v", want, got)
	}
}

func TestResolveBarrel_SingleFileInputFallsBack(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "index.ts")
	fileA := filepath.Join(root, "a.ts")

	writeTSFile(t, index, "export * from './a'\n")
	writeTSFile(t, fileA, "export const a = 1\n")

	// Pointing at the index file itself (not the directory) means siblings are
	// never discovered, so it falls back to a single-file module.
	modules := resolveBarrelModules(t, index)
	if len(modules) != 1 {
		t.Fatalf("expected 1 module for single-file input, got %d: %v", len(modules), moduleNames(modules))
	}
	if modules[0].Mode != "file" {
		t.Fatalf("expected single-file fallback mode %q, got %q", "file", modules[0].Mode)
	}
	if got := filePaths(modules[0]); !reflect.DeepEqual(got, []string{index}) {
		t.Fatalf("expected the single index file, got %v", got)
	}
}

func writeTSFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("failed to create dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

func resolveBarrelModules(t *testing.T, path string) []frontend.Module {
	t.Helper()
	modules, err := NewFrontend().Resolve(frontend.OSFileSystem(), path, frontend.ResolveOptions{Mode: "barrel"})
	if err != nil {
		t.Fatalf("resolve barrel failed: %v", err)
	}
	return modules
}

func moduleByName(t *testing.T, modules []frontend.Module, name string) frontend.Module {
	t.Helper()
	for _, m := range modules {
		if m.Name == name {
			return m
		}
	}
	t.Fatalf("module %q not found among %v", name, moduleNames(modules))
	return frontend.Module{}
}

func moduleNames(modules []frontend.Module) []string {
	names := make([]string, 0, len(modules))
	for _, m := range modules {
		names = append(names, m.Name)
	}
	return names
}

func filePaths(m frontend.Module) []string {
	paths := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		paths = append(paths, f.Path)
	}
	sort.Strings(paths)
	return paths
}
