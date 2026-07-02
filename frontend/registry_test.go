package frontend

import (
	"reflect"
	"strings"
	"testing"

	"ts-cohesion/core"
)

type fakeFrontend struct {
	languageID string
	extensions []string
}

func (f fakeFrontend) LanguageID() string {
	return f.languageID
}

func (f fakeFrontend) Extensions() []string {
	return f.extensions
}

func (f fakeFrontend) ParseEntries(src string) ([]core.Entry, error) {
	return nil, nil
}

func TestRegistryRegisterAndLookup(t *testing.T) {
	r := NewRegistry()

	ts := fakeFrontend{languageID: " TypeScript ", extensions: []string{".TS", ".tsx"}}
	if err := r.Register(ts); err != nil {
		t.Fatalf("register failed: %v", err)
	}

	byLanguage, ok := r.ByLanguage("typescript")
	if !ok {
		t.Fatalf("expected language lookup to succeed")
	}
	if byLanguage.LanguageID() != " TypeScript " {
		t.Fatalf("unexpected language frontend: %q", byLanguage.LanguageID())
	}

	byPath, ok := r.ByPath("src/component.TS")
	if !ok {
		t.Fatalf("expected path lookup for .TS to succeed")
	}
	if byPath.LanguageID() != " TypeScript " {
		t.Fatalf("unexpected path frontend: %q", byPath.LanguageID())
	}

	if _, ok := r.ByPath("src/readme.md"); ok {
		t.Fatalf("expected unknown extension lookup to fail")
	}
	if _, ok := r.ByPath("src/no_extension"); ok {
		t.Fatalf("expected no-extension lookup to fail")
	}
}

func TestRegistryRegisterRejectsNilFrontend(t *testing.T) {
	r := NewRegistry()

	err := r.Register(nil)
	if err == nil {
		t.Fatalf("expected error registering nil frontend")
	}
	if !strings.Contains(err.Error(), "frontend is nil") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistryRegisterRejectsEmptyLanguageID(t *testing.T) {
	r := NewRegistry()

	err := r.Register(fakeFrontend{languageID: "   ", extensions: []string{".ts"}})
	if err == nil {
		t.Fatalf("expected error for empty language id")
	}
	if !strings.Contains(err.Error(), "language id is empty") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistryRegisterRejectsNoExtensions(t *testing.T) {
	r := NewRegistry()

	err := r.Register(fakeFrontend{languageID: "typescript", extensions: nil})
	if err == nil {
		t.Fatalf("expected error for no extensions")
	}
	if !strings.Contains(err.Error(), "has no extensions") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistryRegisterRejectsInvalidExtension(t *testing.T) {
	r := NewRegistry()

	err := r.Register(fakeFrontend{languageID: "typescript", extensions: []string{"   "}})
	if err == nil {
		t.Fatalf("expected error for invalid extension")
	}
	if !strings.Contains(err.Error(), "invalid extension") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistryRegisterRejectsDuplicateLanguage(t *testing.T) {
	r := NewRegistry()

	if err := r.Register(fakeFrontend{languageID: "typescript", extensions: []string{".ts"}}); err != nil {
		t.Fatalf("first register failed: %v", err)
	}

	err := r.Register(fakeFrontend{languageID: " TypeScript ", extensions: []string{".tsx"}})
	if err == nil {
		t.Fatalf("expected duplicate language error")
	}
	if !strings.Contains(err.Error(), "already registered for language") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistryRegisterRejectsExtensionCollision(t *testing.T) {
	r := NewRegistry()

	if err := r.Register(fakeFrontend{languageID: "typescript", extensions: []string{".ts"}}); err != nil {
		t.Fatalf("first register failed: %v", err)
	}

	err := r.Register(fakeFrontend{languageID: "javascript", extensions: []string{".TS"}})
	if err == nil {
		t.Fatalf("expected extension collision error")
	}
	if !strings.Contains(err.Error(), "extension \".ts\" already registered") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRegistrySupportedLanguagesSorted(t *testing.T) {
	r := NewRegistry()

	mustRegister(t, r, fakeFrontend{languageID: "zeta", extensions: []string{".zz"}})
	mustRegister(t, r, fakeFrontend{languageID: "alpha", extensions: []string{".aa"}})
	mustRegister(t, r, fakeFrontend{languageID: "Beta", extensions: []string{".bb"}})

	got := r.SupportedLanguages()
	want := []string{"alpha", "beta", "zeta"}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("supported languages mismatch\nwant: %#v\ngot:  %#v", want, got)
	}
}

func mustRegister(t *testing.T, r *Registry, f Frontend) {
	t.Helper()
	if err := r.Register(f); err != nil {
		t.Fatalf("register failed: %v", err)
	}
}
