package php

import (
	"reflect"
	"testing"

	"gohesion/frontend"
)

func TestNewFrontend_Metadata(t *testing.T) {
	f := NewFrontend()

	if got := f.LanguageID(); got != "php" {
		t.Fatalf("unexpected language id: %q", got)
	}

	wantExt := []string{".php"}
	if got := f.Extensions(); !reflect.DeepEqual(wantExt, got) {
		t.Fatalf("extensions mismatch\nwant: %#v\ngot:  %#v", wantExt, got)
	}
}

func TestPHPFrontend_AnalyzeUnits_ProducesClassUnits(t *testing.T) {
	f := NewFrontend()
	analyzer, ok := f.(frontend.NestedUnitAnalyzer)
	if !ok {
		t.Fatalf("php frontend should implement NestedUnitAnalyzer")
	}

	src := `<?php
	class A {
		public function one(): void {}
		public function two(): void { $this->one(); }
	}
	`

	module := frontend.Module{Files: []frontend.SourceFile{{Path: "Test.php", Src: src}}}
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
