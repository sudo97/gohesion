package haskell

import (
	"reflect"
	"testing"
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

func TestNewFrontend_ParseEntriesDelegatesToParser(t *testing.T) {
	f := NewFrontend()

	entries, err := f.ParseEntries("a = 1\nb = a\n")
	if err != nil {
		t.Fatalf("parse entries failed: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d (%#v)", len(entries), entries)
	}
}
