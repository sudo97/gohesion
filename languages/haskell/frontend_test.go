package haskell

import (
	"reflect"
	"testing"

	"gohesion/frontend"
)

func TestNewFrontend_Metadata(t *testing.T) {
	f := NewFrontend()

	if got := f.LanguageID(); got != "haskell" {
		t.Fatalf("unexpected language id: %q", got)
	}

	wantExt := []string{".hs", ".lhs"}
	if got := f.Extensions(); !reflect.DeepEqual(wantExt, got) {
		t.Fatalf("extensions mismatch\nwant: %#v\ngot:  %#v", wantExt, got)
	}
}

func TestNewFrontend_AnalyzeDelegatesToParser(t *testing.T) {
	f := NewFrontend()

	module := frontend.Module{Files: []frontend.SourceFile{{Path: "Test.hs", Src: "a = 1\nb = a\n"}}}
	entries, err := f.Analyze(module)
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d (%#v)", len(entries), entries)
	}
}
