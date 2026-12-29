package main

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gohesion/core"
	"gohesion/frontend"
)

func TestGenerateDirectoryReport_WritesCombinedReportForSupportedFiles(t *testing.T) {
	root := t.TempDir()

	firstFile := filepath.Join(root, "a.ts")
	secondFile := filepath.Join(root, "nested", "b.mts")
	ignoredFile := filepath.Join(root, "README.txt")

	mustWriteFile(t, firstFile, "const a = 1\nconst b = a\n")
	mustWriteFile(t, secondFile, "export class B {\n  x = 1\n}\n")
	mustWriteFile(t, ignoredFile, "ignored")

	reportPath := filepath.Join(root, "combined-report.txt")

	summary, err := generateDirectoryReport(root, reportPath, reportOptions{
		seam:     seamOptions{maxCut: 2, minCluster: 1},
		frontend: mustFrontend(t, "typescript"),
	})
	if err != nil {
		t.Fatalf("generateDirectoryReport failed: %v", err)
	}

	if summary.Processed != 2 {
		t.Fatalf("expected 2 processed files, got %d", summary.Processed)
	}
	if summary.Failed != 0 {
		t.Fatalf("expected 0 failed files, got %d", summary.Failed)
	}

	absReport, err := filepath.Abs(reportPath)
	if err != nil {
		t.Fatalf("failed to resolve abs report path: %v", err)
	}
	if summary.ReportPath != absReport {
		t.Fatalf("unexpected report path\nwant: %s\ngot:  %s", absReport, summary.ReportPath)
	}

	reportBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("failed to read report file: %v", err)
	}
	report := string(reportBytes)

	absRoot, _ := filepath.Abs(root)
	absFirst, _ := filepath.Abs(firstFile)
	absSecond, _ := filepath.Abs(secondFile)

	assertContains(t, report, "gohesion report")
	assertContains(t, report, "target_dir: "+absRoot)
	assertContains(t, report, "FILE: "+absFirst)
	assertContains(t, report, "FILE: "+absSecond)
	assertContains(t, report, "\"numGroups\"")
	assertNotContains(t, report, ignoredFile)
}

func TestGenerateDirectoryReport_NoSupportedFiles_WritesEmptyMessage(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "notes.md"), "no ts files")

	reportPath := filepath.Join(root, "report.txt")

	summary, err := generateDirectoryReport(root, reportPath, reportOptions{
		seam:     seamOptions{maxCut: 2, minCluster: 1},
		frontend: mustFrontend(t, "typescript"),
	})
	if err != nil {
		t.Fatalf("generateDirectoryReport failed: %v", err)
	}

	if summary.Processed != 0 {
		t.Fatalf("expected 0 processed files, got %d", summary.Processed)
	}
	if summary.Failed != 0 {
		t.Fatalf("expected 0 failed files, got %d", summary.Failed)
	}

	reportBytes, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("failed to read report file: %v", err)
	}
	report := string(reportBytes)

	absRoot, _ := filepath.Abs(root)
	assertContains(t, report, "No supported source files found under: "+absRoot)
}

func TestReportDestination_DefaultsToStdoutWhenUnset(t *testing.T) {
	writer, label, closeFn, err := reportDestination("")
	if err != nil {
		t.Fatalf("reportDestination failed: %v", err)
	}
	defer closeFn()

	fileWriter, ok := writer.(*os.File)
	if !ok {
		t.Fatalf("expected stdout writer to be *os.File, got %T", writer)
	}
	if fileWriter != os.Stdout {
		t.Fatalf("expected stdout writer to be os.Stdout")
	}
	if label != "stdout" {
		t.Fatalf("expected report label stdout, got %q", label)
	}
}

func TestAnalyzeFile_SingleFileStillWorks(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "single.ts")
	mustWriteFile(t, filePath, "const one = 1\nconst two = one\n")

	languageFrontend := mustFrontend(t, "typescript")
	modules, err := resolveModules(frontend.OSFileSystem(), languageFrontend, filePath, frontend.ResolveOptions{Mode: "file"})
	if err != nil {
		t.Fatalf("resolveModules failed: %v", err)
	}
	if len(modules) != 1 {
		t.Fatalf("expected 1 resolved module, got %d", len(modules))
	}

	result, err := analyzeModule(languageFrontend, modules[0], seamOptions{maxCut: 2, minCluster: 1})
	if err != nil {
		t.Fatalf("analyzeModule failed: %v", err)
	}

	if result.NumGroups != 1 {
		t.Fatalf("expected one module group, got %d", result.NumGroups)
	}
	if len(result.Groups) == 0 {
		t.Fatalf("expected non-empty groups")
	}
}

func TestDefaultFrontendRegistry_RegistersSvelte(t *testing.T) {
	registry := mustNewDefaultFrontendRegistry(t)
	if _, ok := registry.ByPath("component.svelte"); !ok {
		t.Fatalf("expected .svelte to resolve to a frontend")
	}
}

func TestDefaultFrontendRegistry_RegistersPHP(t *testing.T) {
	registry := mustNewDefaultFrontendRegistry(t)
	if _, ok := registry.ByPath("Controller.php"); !ok {
		t.Fatalf("expected .php to resolve to a frontend")
	}
}

func TestDefaultFrontendRegistry_RegistersHaskellAndLiterateHaskell(t *testing.T) {
	registry := mustNewDefaultFrontendRegistry(t)

	if _, ok := registry.ByPath("Module.hs"); !ok {
		t.Fatalf("expected .hs to resolve to a frontend")
	}
	if _, ok := registry.ByPath("Literate.lhs"); !ok {
		t.Fatalf("expected .lhs to resolve to a frontend")
	}
}

func TestJoinCutEdges_OneWayEdgeRendersDirectedArrow(t *testing.T) {
	edges := []outputCutEdge{{
		FromID:   1,
		FromDecl: "alpha",
		FromLine: 11,
		FromCol:  4,
		ToID:     2,
		ToDecl:   "beta",
		ToLine:   19,
		ToCol:    7,
	}}

	got := joinCutEdges(edges)
	expected := "alpha (#1) [11:4] -> beta (#2) [19:7]"
	if got != expected {
		t.Fatalf("unexpected cut edge label\nwant: %s\ngot:  %s", expected, got)
	}
}

func TestJoinCutEdges_BidirectionalEdgeRendersBothWaysArrow(t *testing.T) {
	edges := []outputCutEdge{{
		FromID:        1,
		FromDecl:      "alpha",
		FromLine:      11,
		FromCol:       4,
		ToID:          2,
		ToDecl:        "beta",
		ToLine:        19,
		ToCol:         7,
		Bidirectional: true,
	}}

	got := joinCutEdges(edges)
	expected := "alpha (#1) [11:4] <-> beta (#2) [19:7]"
	if got != expected {
		t.Fatalf("unexpected cut edge label\nwant: %s\ngot:  %s", expected, got)
	}
}

func TestSeamCutEdges_ExposeEndpointLineAndCol(t *testing.T) {
	entries := []core.Entry{
		{Id: 1, Decl: "left", Line: 3, Col: 2, Deps: []int{2}},
		{Id: 2, Decl: "right", Line: 9, Col: 5, Deps: nil},
	}
	left := []outputMember{{ID: 1, Decl: "left", Line: 3, Col: 2}}
	right := []outputMember{{ID: 2, Decl: "right", Line: 9, Col: 5}}

	edges := seamCutEdges(entries, left, right)
	if len(edges) != 1 {
		t.Fatalf("expected 1 seam cut edge, got %d", len(edges))
	}

	edge := edges[0]
	if edge.FromLine != 3 || edge.FromCol != 2 || edge.ToLine != 9 || edge.ToCol != 5 {
		t.Fatalf("unexpected edge positions: %#v", edge)
	}
}

// Bug 4 — `from`/`to` used to be the ascending declaration id, which reads as
// "depends on" but was really source order. The referrer must be `from`.
func TestSeamCutEdges_FromIsTheReferrerNotTheLowerID(t *testing.T) {
	entries := []core.Entry{
		{Id: 1, Decl: "function applyDateRangeFilter", Line: 67, Col: 1},
		{Id: 2, Decl: "function applySearchFilters", Line: 355, Col: 1, Deps: []int{1}},
	}
	left := []outputMember{{ID: 1, Decl: "function applyDateRangeFilter", Line: 67, Col: 1}}
	right := []outputMember{{ID: 2, Decl: "function applySearchFilters", Line: 355, Col: 1}}

	edges := seamCutEdges(entries, left, right)
	if len(edges) != 1 {
		t.Fatalf("expected 1 seam cut edge, got %d (%#v)", len(edges), edges)
	}

	edge := edges[0]
	if edge.FromID != 2 || edge.ToID != 1 {
		t.Fatalf("expected the referrer (#2) as from and the referent (#1) as to, got %#v", edge)
	}
	if edge.FromLine != 355 || edge.ToLine != 67 {
		t.Fatalf("edge endpoints must follow the dependency direction, got %#v", edge)
	}
	if edge.Bidirectional {
		t.Fatalf("expected a one-way edge to not be marked bidirectional: %#v", edge)
	}
}

func TestSeamCutEdges_MutualDependencyIsMarkedBidirectional(t *testing.T) {
	entries := []core.Entry{
		{Id: 1, Decl: "type SearchQuery", Line: 20, Col: 1, Deps: []int{2}},
		{Id: 2, Decl: "function applyDateRangeFilter", Line: 67, Col: 1, Deps: []int{1}},
	}
	left := []outputMember{{ID: 1, Decl: "type SearchQuery", Line: 20, Col: 1}}
	right := []outputMember{{ID: 2, Decl: "function applyDateRangeFilter", Line: 67, Col: 1}}

	edges := seamCutEdges(entries, left, right)
	if len(edges) != 1 {
		t.Fatalf("expected a mutual dependency to stay a single cut edge, got %d (%#v)", len(edges), edges)
	}
	if !edges[0].Bidirectional {
		t.Fatalf("expected a mutual dependency to be marked bidirectional: %#v", edges[0])
	}
}

// A repeated dependency on the same target must not be mistaken for a cycle.
func TestSeamCutEdges_DuplicateDepsAreNotBidirectional(t *testing.T) {
	entries := []core.Entry{
		{Id: 1, Decl: "const base", Line: 1, Col: 1},
		{Id: 2, Decl: "const derived", Line: 5, Col: 1, Deps: []int{1, 1}},
	}
	left := []outputMember{{ID: 1, Decl: "const base", Line: 1, Col: 1}}
	right := []outputMember{{ID: 2, Decl: "const derived", Line: 5, Col: 1}}

	edges := seamCutEdges(entries, left, right)
	if len(edges) != 1 {
		t.Fatalf("expected 1 seam cut edge, got %d (%#v)", len(edges), edges)
	}
	if edges[0].Bidirectional {
		t.Fatalf("duplicate deps on one target are not a cycle: %#v", edges[0])
	}
}

// twoIslandSource holds five module nodes in islands of 2 and 3, and a class
// whose four members form two islands of 2.
const twoIslandSource = `const a = 1
const b = a
const c = 2
const d = c
class Box {
  x = d
  y = 2
  getX() { return this.x }
  getY() { return this.y }
}
`

func TestAnalyzeModule_ReportsNormalizedCohesionForModuleAndClass(t *testing.T) {
	result := analyzeTypescript(t, twoIslandSource)

	assertScores(t, "module", result.Cohesion, result.NormalizedCohesion, 0.52, 0.4)
	if result.Trivial {
		t.Errorf("a five-node module must not be trivial")
	}

	if len(result.Classes) != 1 {
		t.Fatalf("expected 1 class, got %d", len(result.Classes))
	}
	class := result.Classes[0]
	assertScores(t, "class", class.Cohesion, class.NormalizedCohesion, 0.5, 1.0/3.0)
	if class.Trivial {
		t.Errorf("a four-member class must not be trivial")
	}
}

func TestWriteJSON_NormalizedCohesionAndTrivialMarker(t *testing.T) {
	cases := []struct {
		name           string
		src            string
		wantCohesion   float64
		wantNormalized any
		wantTrivial    bool
	}{
		{"several islands", twoIslandSource, 0.52, 0.4, false},
		{"isolated nodes keep a zero score", "const a = 1\nconst b = 2\n", 0.5, 0.0, false},
		{"one node", "const a = 1\n", 1, nil, true},
		{"no nodes", "", 1, nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out strings.Builder
			if err := writeJSONTo(&out, analyzeTypescript(t, tc.src)); err != nil {
				t.Fatalf("writeJSONTo failed: %v", err)
			}
			var decoded map[string]any
			if err := json.Unmarshal([]byte(out.String()), &decoded); err != nil {
				t.Fatalf("invalid json: %v", err)
			}

			normalized, present := decoded["normalizedCohesion"]
			if !present {
				t.Fatalf("normalizedCohesion must always be present:\n%s", out.String())
			}
			if normalized != tc.wantNormalized {
				t.Errorf("normalizedCohesion: want %v, got %v", tc.wantNormalized, normalized)
			}
			if decoded["trivial"] != tc.wantTrivial {
				t.Errorf("trivial: want %v, got %v", tc.wantTrivial, decoded["trivial"])
			}
			if got, ok := decoded["cohesion"].(float64); !ok || math.Abs(got-tc.wantCohesion) > 1e-9 {
				t.Errorf("cohesion: want %v, got %v", tc.wantCohesion, decoded["cohesion"])
			}
		})
	}
}

func TestPrintAsciiReport_ShowsNormalizedCohesionNextToCohesion(t *testing.T) {
	report := captureStdout(t, func() {
		printAsciiReport("x.ts", analyzeTypescript(t, twoIslandSource), 60)
	})
	assertContains(t, report, "cohesion: 0.5200\nnormalizedCohesion: 0.4000\n")
	assertContains(t, report, "cohesion: 0.5000\nnormalizedCohesion: 0.3333\n")
}

func TestPrintAsciiReport_MarksTrivialModuleAndClass(t *testing.T) {
	report := captureStdout(t, func() {
		printAsciiReport("x.ts", analyzeTypescript(t, "class Only {\n  x = 1\n}\n"), 60)
	})
	marker := "cohesion: 1.0000\nnormalizedCohesion: n/a (trivial: fewer than 2 nodes)\n"
	if got := strings.Count(report, marker); got != 2 {
		t.Fatalf("expected the trivial marker for module and class, got %d\n%s", got, report)
	}
}

func TestGenerateDirectoryReport_IncludesNormalizedCohesion(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "several.ts"), "const a = 1\nconst b = 2\n")
	mustWriteFile(t, filepath.Join(root, "trivial.ts"), "const a = 1\n")
	reportPath := filepath.Join(root, "report.txt")

	if _, err := generateDirectoryReport(root, reportPath, reportOptions{
		seam:     seamOptions{maxCut: 2, minCluster: 1},
		frontend: mustFrontend(t, "typescript"),
	}); err != nil {
		t.Fatalf("generateDirectoryReport failed: %v", err)
	}

	report, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("failed to read report file: %v", err)
	}
	assertContains(t, string(report), "\"normalizedCohesion\": 0,\n  \"trivial\": false")
	assertContains(t, string(report), "\"normalizedCohesion\": null,\n  \"trivial\": true")
}

func analyzeTypescript(t *testing.T, src string) analysisOutput {
	t.Helper()
	module := frontend.Module{Name: "x.ts", Mode: "file", Files: []frontend.SourceFile{{Path: "x.ts", Src: src}}}
	result, err := analyzeModule(mustFrontend(t, "typescript"), module, seamOptions{maxCut: 2, minCluster: 3})
	if err != nil {
		t.Fatalf("analyzeModule failed: %v", err)
	}
	return result
}

func assertScores(t *testing.T, label string, cohesion float64, normalized *float64, wantCohesion float64, wantNormalized float64) {
	t.Helper()
	if math.Abs(cohesion-wantCohesion) > 1e-9 {
		t.Errorf("%s cohesion: want %v, got %v", label, wantCohesion, cohesion)
	}
	if normalized == nil {
		t.Fatalf("%s normalized cohesion: want %v, got none", label, wantNormalized)
	}
	if math.Abs(*normalized-wantNormalized) > 1e-9 {
		t.Errorf("%s normalized cohesion: want %v, got %v", label, wantNormalized, *normalized)
	}
}

// captureStdout redirects os.Stdout to a file while fn runs and returns what was
// printed.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatalf("failed to create capture file: %v", err)
	}
	defer f.Close()

	original := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = original }()
	fn()

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("failed to rewind capture file: %v", err)
	}
	out, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("failed to read capture file: %v", err)
	}
	return string(out)
}

func mustWriteFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("failed to create parent dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

func mustNewDefaultFrontendRegistry(t *testing.T) *frontend.Registry {
	t.Helper()
	registry, err := newDefaultFrontendRegistry()
	if err != nil {
		t.Fatalf("failed to initialize frontend registry: %v", err)
	}
	return registry
}

func mustFrontend(t *testing.T, language string) frontend.Frontend {
	t.Helper()
	languageFrontend, ok := mustNewDefaultFrontendRegistry(t).ByLanguage(language)
	if !ok {
		t.Fatalf("expected %q frontend to be registered", language)
	}
	return languageFrontend
}

func assertContains(t *testing.T, body string, expected string) {
	t.Helper()
	if !strings.Contains(body, expected) {
		t.Fatalf("expected report to contain %q\nreport:\n%s", expected, body)
	}
}

func assertNotContains(t *testing.T, body string, unexpected string) {
	t.Helper()
	if strings.Contains(body, unexpected) {
		t.Fatalf("expected report not to contain %q\nreport:\n%s", unexpected, body)
	}
}
