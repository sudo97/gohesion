package typescript

import (
	"testing"

	"gohesion/core"
)

// Bug 1 — object-literal shorthand properties are references.
//
// In the tree-sitter TS grammar a shorthand property in an object *literal* is
// `shorthand_property_identifier`, a distinct kind from `identifier`. Missing it
// leaves the referenced declaration unconnected and surfaces as a phantom island.

func TestParseEntriesFromString_ObjectLiteralShorthandPropertiesAreReferences(t *testing.T) {
	src := `
	const alpha = 1;
	const beta = 2;

	export function build() {
	  return { alpha, beta };
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function build", "const alpha", "const beta")
	assertSingleIsland(t, entries)
}

func TestParseEntriesFromString_NestedObjectLiteralShorthandPropertyIsReference(t *testing.T) {
	src := `
	const alpha = 1;

	export function build() {
	  return { config: { extensions: { alpha } } };
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function build", "const alpha")
	assertSingleIsland(t, entries)
}

// Control for bug 1: the explicit spelling and spread already worked and must keep working.
func TestParseEntriesFromString_ExplicitAndSpreadObjectPropertiesAreReferences(t *testing.T) {
	src := `
	const alpha = 1;
	const defaults = { b: 1 };

	export function build() {
	  return { alpha: alpha, ...defaults };
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function build", "const alpha", "const defaults")
	assertSingleIsland(t, entries)
}

// Bug 2 — default values inside destructuring patterns are not local bindings.
//
// The binding walk descended into the value side of `object_assignment_pattern`
// and `assignment_pattern`, so the default expression's identifiers were marked
// local and then skipped during dependency resolution.

func TestParseEntriesFromString_ObjectPatternDefaultIsNotALocalBinding(t *testing.T) {
	src := `
	const THRESHOLD = 0.4;

	export function run(params: { value?: number }): number {
	  const { value = THRESHOLD } = params;
	  return value;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const THRESHOLD")
	assertSingleIsland(t, entries)
}

func TestParseEntriesFromString_ArrayPatternDefaultIsNotALocalBinding(t *testing.T) {
	src := `
	const THRESHOLD = 0.4;

	export function run(values: number[]): number {
	  const [value = THRESHOLD] = values;
	  return value;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const THRESHOLD")
	assertSingleIsland(t, entries)
}

func TestParseEntriesFromString_ParameterObjectPatternDefaultIsNotALocalBinding(t *testing.T) {
	src := `
	const THRESHOLD = 0.4;

	export function run({ value = THRESHOLD }: { value?: number } = {}): number {
	  return value;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const THRESHOLD")
	assertSingleIsland(t, entries)
}

// Control for bug 2: the names a pattern actually binds stay local.
func TestParseEntriesFromString_PatternBoundNamesWithDefaultsStayLocal(t *testing.T) {
	src := `
	const value = 'module';
	const limit = 1;

	export function run(params: { value?: string; limit?: number }): string {
	  const { value = 'fallback', limit = 2 } = params;
	  return value + limit;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run")
}

// Control for bug 2: a plain parameter default already worked and must keep working.
func TestParseEntriesFromString_PlainParameterDefaultIsAReference(t *testing.T) {
	src := `
	const THRESHOLD = 0.4;

	export function run(value: number = THRESHOLD): number {
	  return value;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const THRESHOLD")
	assertSingleIsland(t, entries)
}

// Bug 3 — shadow detection must respect block scope.
//
// A name bound anywhere inside a declaration used to shadow the module-level name
// everywhere in that declaration, including references that lexically precede the
// shadow or sit in a sibling block.

func TestParseEntriesFromString_BareBlockShadowDoesNotHideModuleReference(t *testing.T) {
	src := `
	const LIMIT = 10;

	export function run(): number {
	  const used = LIMIT;
	  {
	    const LIMIT = 99;
	    void LIMIT;
	  }
	  return used;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const LIMIT")
	assertSingleIsland(t, entries)
}

func TestParseEntriesFromString_ControlFlowBlockShadowDoesNotHideModuleReference(t *testing.T) {
	src := `
	const LIMIT = 10;

	export function run(flag: boolean): number {
	  if (flag) {
	    const LIMIT = 99;
	    return LIMIT;
	  }
	  return LIMIT;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run", "const LIMIT")
	assertSingleIsland(t, entries)
}

// Control for bug 3: a shadow in the declaration's own statement list still shadows.
func TestParseEntriesFromString_FunctionBodyShadowStillHidesModuleReference(t *testing.T) {
	src := `
	const LIMIT = 10;

	export function run(): number {
	  const LIMIT = 99;
	  return LIMIT;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run")
}

// Control for bug 3: a nested function's own statement list is its own scope, so a
// shadow declared directly there still shadows.
func TestParseEntriesFromString_NestedFunctionBodyShadowStillHidesModuleReference(t *testing.T) {
	src := `
	const LIMIT = 10;

	export function run(): number {
	  const inner = () => {
	    const LIMIT = 99;
	    return LIMIT;
	  };
	  return inner();
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "function run")
}

func assertSingleIsland(t *testing.T, entries []core.Entry) {
	t.Helper()

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island, got %d; entries: %#v", len(islands), entries)
	}
	if islands.Cohesion() != 1 {
		t.Fatalf("expected cohesion 1, got %f", islands.Cohesion())
	}
}
