package svelte

import (
	"fmt"
	"reflect"
	"testing"

	"gohesion/core"
)

// graphShape lists every declaration with the names it is connected to in
// either direction, so two components can be compared without depending on ids,
// line numbers, or on `let` versus `const`.
func graphShape(entries []core.Entry) map[string]map[string]bool {
	names := map[int]string{}
	shape := map[string]map[string]bool{}
	for _, entry := range entries {
		names[entry.Id] = declarationName(entry.Decl)
		shape[declarationName(entry.Decl)] = map[string]bool{}
	}
	for _, entry := range entries {
		for _, dep := range entry.Deps {
			shape[names[entry.Id]][names[dep]] = true
			shape[names[dep]][names[entry.Id]] = true
		}
	}
	return shape
}

func assertSameGraph(t *testing.T, left []core.Entry, right []core.Entry) {
	t.Helper()
	if len(left) != len(right) {
		t.Fatalf("expected the same number of nodes, got %d and %d; left: %#v right: %#v", len(left), len(right), left, right)
	}
	if l, r := graphShape(left), graphShape(right); !reflect.DeepEqual(l, r) {
		t.Fatalf("expected the same edges\n left: %v\nright: %v", l, r)
	}
	leftIslands, rightIslands := core.GroupIslands(left), core.GroupIslands(right)
	if len(leftIslands) != len(rightIslands) {
		t.Fatalf("expected the same islands, got %d and %d", len(leftIslands), len(rightIslands))
	}
	if l, r := leftIslands.Cohesion(), rightIslands.Cohesion(); l != r {
		t.Fatalf("expected the same cohesion, got %v and %v", l, r)
	}
}

func TestParseEntries_ExportLetProps_AreNodes(t *testing.T) {
	entries := parseFixture(t, `<script lang="ts">
  export let width: number;
  export let height = 10;
  export let label = '', hidden = false;
</script>`)

	assertEntryCount(t, entries, 4)
	assertHasDeclPrefix(t, entries, "let width")
	assertHasDeclPrefix(t, entries, "let height")
	assertHasDeclPrefix(t, entries, "let label")
	assertHasDeclPrefix(t, entries, "let hidden")
}

func TestParseEntries_ReactiveDeclaration_IsANodeConnectedToItsReferences(t *testing.T) {
	entries := parseFixture(t, `<script>
  export let width;
  export let height;
  export let label;
  $: area = width * height;
</script>`)

	assertEntryCount(t, entries, 4)
	assertEdge(t, entries, "let area", "let width")
	assertEdge(t, entries, "let area", "let height")
	assertNoEdge(t, entries, "let width", "let height")
	assertNoEdge(t, entries, "let area", "let label")
	assertIslandCount(t, entries, 2)
}

func TestParseEntries_ReactiveDeclaration_KeepsItsSourcePosition(t *testing.T) {
	entries := parseFixture(t, `<script>
  export let width;
  $: double = width * 2; let after = 1;
</script>`)

	double := findEntryByDeclPrefix(t, entries, "let double")
	if double.Line != 3 || double.Col != 6 {
		t.Fatalf("expected `double` at 3:6, got %d:%d", double.Line, double.Col)
	}
	after := findEntryByDeclPrefix(t, entries, "let after")
	if after.Line != 3 || after.Col != 30 {
		t.Fatalf("expected `after` at 3:30, got %d:%d", after.Line, after.Col)
	}
}

func TestParseEntries_ReactiveDeclarations_MatchDerived(t *testing.T) {
	const markup = `
<h1 class={theme}>{title}</h1>
<p>{total}</p>
{#if isEmpty}<span>{emptyText}</span>{/if}`

	legacy := parseFixture(t, `<script>
  import { sum } from './math';
  export let prices = [];
  export let taxRate = 0;
  export let title;
  export let theme;
  export let emptyText;
  $: subtotal = sum(prices.map((price) => price));
  $: total = subtotal * (1 + taxRate)
  $: isEmpty = prices.length === 0;
</script>`+markup)

	runes := parseFixture(t, `<script>
  import { sum } from './math';
  let { prices = [], taxRate = 0, title, theme, emptyText } = $props();
  const subtotal = $derived(sum(prices.map((price) => price)));
  const total = $derived(subtotal * (1 + taxRate));
  const isEmpty = $derived(prices.length === 0);
</script>`+markup)

	assertEntryCount(t, legacy, 8)
	assertIslandCount(t, legacy, 2)
	assertSameGraph(t, legacy, runes)
}

func TestParseEntries_ReactiveAssignmentToDeclaredName_MatchesDerived(t *testing.T) {
	legacy := parseFixture(t, `<script lang="ts">
  export let width;
  export let height;
  let area: number;
  $: area = width * height;
</script>`)
	runes := parseFixture(t, `<script lang="ts">
  let { width, height } = $props();
  let area: number = $derived(width * height);
</script>`)

	assertEntryCount(t, legacy, 3)
	assertEdge(t, legacy, "let area", "let width")
	assertEdge(t, legacy, "let area", "let height")
	assertSameGraph(t, legacy, runes)
}

func TestParseEntries_ReactiveDeclaration_AssignedTwice_IsOneNode(t *testing.T) {
	entries := parseFixture(t, `<script>
  export let first;
  export let second;
  $: current = first;
  $: current = second;
</script>`)

	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "let current", "let first")
	assertEdge(t, entries, "let current", "let second")
}

func TestParseEntries_ReactiveDestructuring_DeclaresEveryNewName(t *testing.T) {
	for _, statement := range []string{
		`$: ({ start, stop: end = fallback } = range);`,
		`$: [start, end = fallback] = range;`,
	} {
		t.Run(statement, func(t *testing.T) {
			entries := parseFixture(t, fmt.Sprintf(`<script>
  export let range;
  export let fallback;
  let start = 0;
  %s
</script>`, statement))

			assertEntryCount(t, entries, 4)
			assertEdge(t, entries, "let start", "let range")
			assertEdge(t, entries, "let end", "let range")
			assertEdge(t, entries, "let end", "let fallback")
		})
	}
}

// Every reactive statement that declares nothing connects the declarations it
// mentions to each other and adds no node, exactly like the same code in
// `$effect`.
func TestParseEntries_ReactiveStatementsWithoutTarget_AreCliques(t *testing.T) {
	cases := map[string]struct{ legacy, runes string }{
		"block": {
			"$: { const both = query + page; save(both, size); }",
			"$effect(() => { const both = query + page; save(both, size); });",
		},
		"call":          {"$: save(query, page, size);", "$effect(() => { save(query, page, size); });"},
		"if":            {"$: if (query) { page = size; }", "$effect(() => { if (query) { page = size; } });"},
		"if else":       {"$: if (query) page = 1; else size = 1;", "$effect(() => { if (query) page = 1; else size = 1; });"},
		"sequence":      {"$: (query, size, (page = 0));", "$effect(() => { (query, size, (page = 0)); });"},
		"conditional":   {"$: query && save(page, size);", "$effect(() => { query && save(page, size); });"},
		"loop":          {"$: for (const item of query) { page += size; }", "$effect(() => { for (const item of query) { page += size; } });"},
		"member target": {"$: query.page = page + size;", "$effect(() => { query.page = page + size; });"},
		"block shadowing": {
			"$: { const unrelated = query; save(unrelated, page, size); }",
			"$effect(() => { const unrelated = query; save(unrelated, page, size); });",
		},
	}

	const script = `<script>
  import { save } from './storage';
  export let query;
  export let page;
  export let size;
  export let unrelated;
  %s
</script>`

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assertParsesCleanly(t, fmt.Sprintf(script, tc.legacy))
			legacy := parseFixture(t, fmt.Sprintf(script, tc.legacy))

			assertEntryCount(t, legacy, 4)
			assertEdge(t, legacy, "let query", "let page")
			assertEdge(t, legacy, "let query", "let size")
			assertEdge(t, legacy, "let page", "let size")
			assertIslandCount(t, legacy, 2)
			assertSameGraph(t, legacy, parseFixture(t, fmt.Sprintf(script, tc.runes)))
		})
	}
}

func TestParseEntries_ReactiveStatements_KeepLaterLineNumbers(t *testing.T) {
	entries := parseFixture(t, `<script>
  let count = 0;
  $: {
    console.log(count);
  }
  $:
    double = count * 2;
  let last = 1;
</script>`)

	if last := findEntryByDeclPrefix(t, entries, "let last"); last.Line != 8 || last.Col != 7 {
		t.Fatalf("expected `last` at 8:7, got %d:%d", last.Line, last.Col)
	}
	if double := findEntryByDeclPrefix(t, entries, "let double"); double.Line != 7 || double.Col != 5 {
		t.Fatalf("expected `double` at 7:5, got %d:%d", double.Line, double.Col)
	}
}

func TestParseEntries_ReactiveAssignmentToModuleScriptName_AddsNoNode(t *testing.T) {
	entries := parseFixture(t, `<script context="module">
  let shared = 0;
</script>
<script>
  export let left;
  export let right;
  $: shared = left + right;
</script>`)

	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "let left", "let right")
}

func TestParseEntries_LabelInModuleScript_IsNotReactive(t *testing.T) {
	entries := parseFixture(t, `<script context="module">
  let base = 0;
  $: copy = base;
</script>`)

	assertEntryCount(t, entries, 1)
}
