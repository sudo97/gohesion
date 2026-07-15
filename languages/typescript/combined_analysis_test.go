package typescript

import (
	"testing"

	"gohesion/core"
	"gohesion/frontend"
)

// A multi-file module (as produced by barrel mode) must be analyzed as a whole:
// every file's declarations contribute to one graph, and an import in one file
// that resolves to a declaration in a sibling file becomes a cross-file edge.

func TestAnalyzeMultiFile_LinksCrossFileImports(t *testing.T) {
	module := frontend.Module{
		Name: "barrel",
		Mode: "barrel",
		Files: []frontend.SourceFile{
			{Path: "a.ts", Src: "export const a = 1\n"},
			{Path: "b.ts", Src: "import { a } from './a'\nexport const b = a\n"},
		},
	}

	entries, err := TSXFrontend{}.Analyze(module)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}

	// a (decl) + a (import in b) + b (decl) = 3 entries.
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries across the two files, got %d: %v", len(entries), entries)
	}
	assertUniqueIDs(t, entries)

	// b -> import a -> a links the two files into one island.
	if islands := core.GroupIslands(entries); len(islands) != 1 {
		t.Fatalf("expected the imported sibling to connect both files into 1 island, got %d", len(islands))
	}
}

func TestAnalyzeMultiFile_UnrelatedFilesStaySeparate(t *testing.T) {
	module := frontend.Module{
		Name: "barrel",
		Mode: "barrel",
		Files: []frontend.SourceFile{
			{Path: "a.ts", Src: "export const a = 1\n"},
			{Path: "b.ts", Src: "export const b = 2\n"},
		},
	}

	entries, err := TSXFrontend{}.Analyze(module)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries (one per file), got %d: %v", len(entries), entries)
	}
	assertUniqueIDs(t, entries)

	if islands := core.GroupIslands(entries); len(islands) != 2 {
		t.Fatalf("expected unrelated files to stay in 2 separate islands, got %d", len(islands))
	}
}

func TestAnalyzeSingleFileModule_Unchanged(t *testing.T) {
	src := "const a = 1\nconst b = a\n"
	module := frontend.Module{
		Name:  "single",
		Mode:  "file",
		Files: []frontend.SourceFile{{Path: "a.ts", Src: src}},
	}

	got, err := TSXFrontend{}.Analyze(module)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}

	want, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse entries failed: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("single-file module analysis changed: got %d entries, want %d", len(got), len(want))
	}
	if islands := core.GroupIslands(got); len(islands) != 1 {
		t.Fatalf("expected 1 island for the single connected file, got %d", len(islands))
	}
}

func TestModes_IncludesBarrel(t *testing.T) {
	modes := TSXFrontend{}.Modes()
	if !contains(modes, "file") || !contains(modes, "barrel") {
		t.Fatalf("expected Modes to expose both \"file\" and \"barrel\", got %v", modes)
	}
}

func assertUniqueIDs(t *testing.T, entries []core.Entry) {
	t.Helper()
	seen := map[int]bool{}
	for _, e := range entries {
		if seen[e.Id] {
			t.Fatalf("duplicate entry id %d across combined module", e.Id)
		}
		seen[e.Id] = true
	}
}

func contains(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}
