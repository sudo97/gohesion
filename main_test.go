package main

import (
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

func TestJoinCutEdges_IncludesLineAndCol(t *testing.T) {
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
