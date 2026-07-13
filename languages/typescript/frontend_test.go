package typescript

import (
	"reflect"
	"testing"

	"gohesion/frontend"
)

func TestNewFrontend_Metadata(t *testing.T) {
	f := NewFrontend()

	if got := f.LanguageID(); got != "typescript" {
		t.Fatalf("unexpected language id: %q", got)
	}

	wantExt := []string{".ts", ".tsx", ".mts", ".cts"}
	if got := f.Extensions(); !reflect.DeepEqual(wantExt, got) {
		t.Fatalf("extensions mismatch\nwant: %#v\ngot:  %#v", wantExt, got)
	}
}

func TestNewFrontend_AnalyzeDelegatesToParser(t *testing.T) {
	f := NewFrontend()

	module := frontend.Module{Files: []frontend.SourceFile{{Path: "test.ts", Src: "const A = 1; const B = A + 1;"}}}
	entries, err := f.Analyze(module)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d (%#v)", len(entries), entries)
	}
}

func TestTSXFrontend_AnalyzeUnits_ProducesClassUnits(t *testing.T) {
	f := NewFrontend()
	analyzer, ok := f.(frontend.NestedUnitAnalyzer)
	if !ok {
		t.Fatalf("typescript frontend should implement NestedUnitAnalyzer")
	}

	src := `
	class A {
	  m() {}
	}
	`

	module := frontend.Module{Files: []frontend.SourceFile{{Path: "test.ts", Src: src}}}
	units, err := analyzer.AnalyzeUnits(module, frontend.AnalysisOptions{MaxCutSize: 2, MinClusterSize: 2})
	if err != nil {
		t.Fatalf("analyze units failed: %v", err)
	}
	if len(units) != 1 {
		t.Fatalf("expected 1 unit, got %d", len(units))
	}

	unit := units[0]
	if unit.Kind != frontend.UnitKindClass {
		t.Fatalf("expected class unit kind, got %q", unit.Kind)
	}
	if unit.Name != "A" {
		t.Fatalf("expected class name A, got %q", unit.Name)
	}
	if len(unit.Entries) == 0 {
		t.Fatalf("expected class entries to be populated")
	}
}
