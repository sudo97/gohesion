package svelte

import (
	"fmt"
	"testing"
)

func TestParseEntries_StoreReferenceInScript_ConnectsToTheStore(t *testing.T) {
	for name, statement := range map[string]string{
		"function body":    "function use() { return $locale.name; }",
		"arrow function":   "const use = () => { $locale = 'en'; };",
		"initialiser":      "let use = $locale;",
		"derived":          "let use = $derived($locale.name);",
		"reactive":         "$: use = $locale.name;",
		"object shorthand": "const use = () => ({ $locale });",
		"template literal": "const use = () => `${$locale}`;",
	} {
		t.Run(name, func(t *testing.T) {
			src := fmt.Sprintf(`<script>
  import { getContext } from 'svelte';
  const locale = getContext('locale');
  let other = 0;
  %s
</script>`, statement)

			assertParsesCleanly(t, src)
			shape := graphShape(parseFixture(t, src))
			if len(shape) != 3 {
				t.Fatalf("expected 3 nodes, got %v", shape)
			}
			if !shape["use"]["locale"] {
				t.Fatalf("expected an edge between use and locale, got %v", shape)
			}
			if len(shape["other"]) != 0 {
				t.Fatalf("expected other to stay isolated, got %v", shape)
			}
		})
	}
}

func TestParseEntries_StoreReferenceInStatement_ConnectsEverythingItMentions(t *testing.T) {
	const script = `<script>
  import { writable } from 'svelte/store';
  export let price;
  export let amount;
  const total = writable(0);
  %s
</script>`

	legacy := parseFixture(t, fmt.Sprintf(script, "$: $total = price * amount;"))
	runes := parseFixture(t, fmt.Sprintf(script, "$effect(() => { $total = price * amount; });"))

	assertEntryCount(t, legacy, 3)
	assertEdge(t, legacy, "const total", "let price")
	assertEdge(t, legacy, "const total", "let amount")
	assertEdge(t, legacy, "let price", "let amount")
	assertSameGraph(t, legacy, runes)
}

func TestParseEntries_StoreReferenceToReactiveDeclaration_ConnectsToIt(t *testing.T) {
	entries := parseFixture(t, `<script>
  export let source;
  $: selected = source.store;
  const read = () => $selected;
</script>`)

	assertEdge(t, entries, "const read", "let selected")
}

func TestParseEntries_StoreReference_KeepsSourcePositions(t *testing.T) {
	entries := parseFixture(t, `<script>
  const count = make(); let first = $count + $count, second = 1;
</script>`)

	second := findEntryByDeclPrefix(t, entries, "let second")
	if second.Line != 2 || second.Col != 54 {
		t.Fatalf("expected `second` at 2:54, got %d:%d", second.Line, second.Col)
	}
}

// A rune is not a store reference, even when a declaration shares its name.
func TestParseEntries_RuneNamedLikeADeclaration_IsNotAStoreReference(t *testing.T) {
	entries := parseFixture(t, `<script>
  let state = $state(0);
  let items = $state.raw([]);
  let props = $props();
  let derived = $derived.by(() => items);
</script>`)

	assertEntryCount(t, entries, 4)
	assertNoEdge(t, entries, "let state", "let items")
	assertNoEdge(t, entries, "let state", "let props")
	assertEdge(t, entries, "let derived", "let items")
	assertIslandCount(t, entries, 3)
}

func TestParseEntries_StoreNamedLikeARune_IsAStoreReferenceWhenRead(t *testing.T) {
	entries := parseFixture(t, `<script>
  const state = getContext('state');
  const read = () => $state.open;
</script>`)

	assertEdge(t, entries, "const read", "const state")
}
