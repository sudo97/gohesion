package svelte

import "testing"

func assertParsesCleanly(t *testing.T, src string) {
	t.Helper()
	hasError, err := HasSyntaxError(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if hasError {
		t.Fatalf("expected no syntax error in:\n%s", src)
	}
}

func TestHasSyntaxError_ReportsBrokenMarkupAndScripts(t *testing.T) {
	for name, src := range map[string]string{
		"markup": `<div {@unknown thing}></div>`,
		"script": `<script>let a = ;</script>`,
	} {
		t.Run(name, func(t *testing.T) {
			hasError, err := HasSyntaxError(src)
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}
			if !hasError {
				t.Fatal("expected a syntax error")
			}
		})
	}
}

func TestParseEntries_AttachTag_ConnectsItsReferences(t *testing.T) {
	src := `<script>
  let { onClose, isOpen, title } = $props();
</script>
<section {@attach clickOutside({ handler: () => onClose(), active: isOpen })}></section>
<h1>{title}</h1>`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "let onClose", "let isOpen")
	assertNoEdge(t, entries, "let onClose", "let title")
}

func TestParseEntries_AttachTag_KeepsTheAttributesAfterIt(t *testing.T) {
	src := `<script>
  let { observer, onKey, value } = $props();
  let element;
</script>
<div {@attach observer} bind:this={element} onkeydown={onKey}></div>
<input
  {@attach (node) => {
    if (node.value > 0) { observer(node); }
  }}
  {value}
/>`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEdge(t, entries, "let observer", "let element")
	assertEdge(t, entries, "let observer", "let onKey")
	assertEdge(t, entries, "let observer", "let value")
	assertNoEdge(t, entries, "let value", "let element")
}

func TestParseEntries_AttachTagBetweenColonClasses_ParsesTheWholeFile(t *testing.T) {
	src := `<script>
  let { onSelect, scroll, selected, label } = $props();
</script>
<button
  onclick={onSelect}
  {@attach scroll}
  class="flex"
  class:bg-gray-200={selected}
  class:dark:bg-gray-700={selected}
>
  <p>{label}</p>
</button>`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEdge(t, entries, "let onSelect", "let scroll")
	assertEdge(t, entries, "let scroll", "let selected")
	assertEdge(t, entries, "let selected", "let label")
}

func TestParseEntries_RegexWithQuotes_DoesNotEndTheExpression(t *testing.T) {
	src := `<script>
  let { source, caption } = $props();
</script>
{#if source}
  {@const match = source.match(/<file id="([^"]+)"/)}
  <p title={caption}>{match}</p>
{/if}`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "const match", "let source")
	assertEdge(t, entries, "const match", "let caption")
}

func TestParseEntries_RegexWithSlashes_IsNotAComment(t *testing.T) {
	src := `<script>
  let { command, prefix, suffix } = $props();
</script>
<span>{command.replace(/^\//, prefix)}</span>
<b>{command.replace(/[/'{]/g, suffix)}</b>`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEdge(t, entries, "let command", "let prefix")
	assertEdge(t, entries, "let command", "let suffix")
	assertNoEdge(t, entries, "let prefix", "let suffix")
}

func TestParseEntries_DivisionIsNotARegex(t *testing.T) {
	src := `<script>
  let { total, count, label, unit } = $props();
</script>
<p>{total / count}{label}/{(total) / 2 + "'"}{unit}</p>
<a href="/{label}/">it's {unit}</a>`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEntryCount(t, entries, 4)
	assertEdge(t, entries, "let total", "let count")
}

func TestParseEntries_TypeAssertionInsideEach_DoesNotEndTheCollection(t *testing.T) {
	src := `<script lang="ts">
  let { teams, groups, group, onPick } = $props();
</script>
{#each [...teams.map((team) => ({ ...team, kind: 'first' as const })), ...groups.map((entry) => ({ ...entry, kind: 'second' as const }))] as group (group.id)}
  <button onclick={onPick}>{group.name}</button>
{/each}`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEntryCount(t, entries, 4)
	assertEdge(t, entries, "let teams", "let groups")
	assertEdge(t, entries, "let teams", "let onPick")
	assertNoEdge(t, entries, "let group", "let onPick")
	assertNoEdge(t, entries, "let group", "let teams")
}

func TestParseEntries_TypeAssertionBeforeEachParameter_DoesNotReplaceIt(t *testing.T) {
	src := `<script lang="ts">
  let { first, second, value, onPick } = $props();
</script>
{#each [first, second] as const as value}
  <button onclick={onPick}>{value}</button>
{/each}`

	assertParsesCleanly(t, src)
	entries := parseFixture(t, src)
	assertEdge(t, entries, "let first", "let second")
	assertEdge(t, entries, "let first", "let onPick")
	assertNoEdge(t, entries, "let value", "let onPick")
	assertNoEdge(t, entries, "let value", "let first")
}
