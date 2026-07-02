package svelte

import (
	"strings"
	"testing"

	"ts-cohesion/core"
)

func TestParseEntries_IncludesBothInstanceAndModuleScriptDeclarations(t *testing.T) {
	src := `
	<script context="module" lang="ts">
	  export const fromModule = 1;
	</script>

	<script lang="ts">
	  const fromInstance = 2;
	</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const fromModule")
	assertHasDeclPrefix(t, entries, "const fromInstance")
}

func TestParseEntries_TemplateCreatesConnections_ForRenderCallbacksAndBlocks(t *testing.T) {
	src := `
	<script lang="ts">
	  import Child from './Child.svelte';
	  const show = true;
	  const save = () => 1;
	  const count = 1;
	  function renderValue(v: number) { return v; }
	</script>

	{#if show}
	  <Child onSave={save} value={renderValue(count)} />
	{/if}

	{@render renderValue(count)}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import Child")
	assertHasDeclPrefix(t, entries, "const show")
	assertHasDeclPrefix(t, entries, "const save")
	assertHasDeclPrefix(t, entries, "const count")
	assertHasDeclPrefix(t, entries, "function renderValue")

	assertTemplateDependsOnDeclPrefix(t, entries, "import Child")
	assertTemplateDependsOnDeclPrefix(t, entries, "const show")
	assertTemplateDependsOnDeclPrefix(t, entries, "const save")
	assertTemplateDependsOnDeclPrefix(t, entries, "const count")
	assertTemplateDependsOnDeclPrefix(t, entries, "function renderValue")
}

func TestParseEntries_TemplateScope_EachParameterDoesNotLinkToModuleDeclaration(t *testing.T) {
	src := `
	<script lang="ts">
	  const items = [1, 2, 3];
	  const item = 42;
	  const format = (x: number) => x;
	</script>

	{#each items as item}
	  {format(item)}
	{/each}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertTemplateDependsOnDeclPrefix(t, entries, "const items")
	assertTemplateDependsOnDeclPrefix(t, entries, "const format")
	assertTemplateDoesNotDependOnDeclPrefix(t, entries, "const item")
}

func TestParseEntries_TemplateScope_AwaitThenCatchLocalsDoNotLinkToModuleDeclaration(t *testing.T) {
	src := `
	<script lang="ts">
	  const promise = Promise.resolve(1);
	  const onThen = (x: number) => x;
	  const onCatch = (err: unknown) => 0;
	  const value = 123;
	</script>

	{#await promise}
	  loading
	{:then value}
	  {onThen(value)}
	{:catch err}
	  {onCatch(err)}
	{/await}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertTemplateDependsOnDeclPrefix(t, entries, "const promise")
	assertTemplateDependsOnDeclPrefix(t, entries, "const onThen")
	assertTemplateDependsOnDeclPrefix(t, entries, "const onCatch")
	assertTemplateDoesNotDependOnDeclPrefix(t, entries, "const value")
}

func TestParseEntries_CohesiveComponent_HasSingleIsland(t *testing.T) {
	src := `
	<script lang="ts">
	  const form = $state({
	    email: '',
	    sending: false,
	    message: ''
	  });

	  const canSend = $derived(form.email.includes('@') && !form.sending);

	  async function sendInvite() {
	    form.sending = true;
	    form.message = ` + "`" + `Sending to ${form.email}...` + "`" + `;
	    await Promise.resolve();
	    form.message = 'Invite sent';
	    form.sending = false;
	  }
	</script>

	<input bind:value={form.email} placeholder="Email" />
	<button onclick={sendInvite} disabled={!canSend}>Send invite</button>
	<p>{form.message}</p>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for cohesive component, got %d", len(islands))
	}
}

func TestParseEntries_IncohesiveComponent_HasThreeIslands(t *testing.T) {
	src := `
	<script lang="ts">
	  const search = $state({ query: '' });
	  function runSearch() {
	    return search.query.trim();
	  }

	  const clock = $state({ now: new Date() });
	  function isoNow() {
	    return clock.now.toISOString();
	  }

	  const pricing = $state({ net: 100, tax: 0.2 });
	  const gross = $derived(pricing.net * (1 + pricing.tax));
	</script>

	<input bind:value={search.query} />
	<button onclick={runSearch}>Search</button>

	<p>{isoNow()}</p>
	<p>Total: {gross}</p>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 3 {
		t.Fatalf("expected 3 islands for incohesive component, got %d", len(islands))
	}

	assertSameIslandByDeclPrefix(t, entries, islands, "const search", "function runSearch")
	assertSameIslandByDeclPrefix(t, entries, islands, "const clock", "function isoNow")
	assertSameIslandByDeclPrefix(t, entries, islands, "const pricing", "const gross")

	assertDifferentIslandsByDeclPrefix(t, entries, islands, "const search", "const clock")
	assertDifferentIslandsByDeclPrefix(t, entries, islands, "const search", "const pricing")
	assertDifferentIslandsByDeclPrefix(t, entries, islands, "const clock", "const pricing")
}

func TestParseEntries_PropsDestructuring_DoesNotCreateDependencyBetweenProps(t *testing.T) {
	src := `
	<script lang="ts">
	  let { a, b } = $props<{ a: number; b: number }>();

	  const useA = () => a + 1;
	  const useB = () => b + 1;
	</script>

	<p>{useA()}</p>
	<p>{useB()}</p>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "let a")
	assertHasDeclPrefix(t, entries, "let b")
	assertHasDeclPrefix(t, entries, "const useA")
	assertHasDeclPrefix(t, entries, "const useB")

	assertEntryDependsOnDeclPrefix(t, entries, "const useA", "let a")
	assertEntryDependsOnDeclPrefix(t, entries, "const useB", "let b")
	assertEntryDoesNotDependOnDeclPrefix(t, entries, "let a", "let b")
	assertEntryDoesNotDependOnDeclPrefix(t, entries, "let b", "let a")

	islands := core.GroupIslands(entries)
	if len(islands) != 2 {
		t.Fatalf("expected 2 islands for independent props usage, got %d", len(islands))
	}
}

func TestParseEntries_CustomComponentChildOfComponent_IsConnected(t *testing.T) {
	src := `
	<script lang="ts">
	  import Parent from './Parent.svelte';
	  import Child from './Child.svelte';
	</script>

	<Parent>
	  <Child />
	</Parent>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for nested custom components, got %d", len(islands))
	}
}

func TestParseEntries_CustomComponentDeepNesting_IsConnected(t *testing.T) {
	src := `
	<script lang="ts">
	  import A from './A.svelte';
	  import B from './B.svelte';
	  import C from './C.svelte';
	</script>

	<A>
	  <B>
	    <C />
	  </B>
	</A>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import A")
	assertHasDeclPrefix(t, entries, "import B")
	assertHasDeclPrefix(t, entries, "import C")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for deep nested custom components, got %d", len(islands))
	}
}

func TestParseEntries_IfConditionConnectsToRenderedChildElement(t *testing.T) {
	src := `
	<script lang="ts">
	  import Component from './Component.svelte';
	  const flag = true;
	  const value1 = 123;
	</script>

	{#if flag}
	  <Component prop1={value1} />
	{/if}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for if-gated rendered child, got %d", len(islands))
	}
}

func TestParseEntries_OnMountConnectsToCallbackDependencies(t *testing.T) {
	src := `
	<script lang="ts">
	  import { onMount } from 'svelte';
	  const value = 1;
	  const load = () => value + 1;

	  onMount(() => {
	    load();
	  });
	</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import onMount")
	assertHasDeclPrefix(t, entries, "const value")
	assertHasDeclPrefix(t, entries, "const load")
	assertHasDeclPrefix(t, entries, "hook onMount")

	assertEntryDependsOnDeclPrefix(t, entries, "hook onMount", "import onMount")
	assertEntryDependsOnDeclPrefix(t, entries, "hook onMount", "const load")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island when onMount callback uses module symbols, got %d", len(islands))
	}
}

func TestParseEntries_AllowlistedLifecycleHooks_CanUseNamedCallback(t *testing.T) {
	src := `
	<script lang="ts">
	  import { onMount, onDestroy, beforeUpdate, afterUpdate } from 'svelte';
	  const value = 1;

	  const setup = () => {
	    console.log(value);
	  };

	  onMount(setup);
	  onDestroy(setup);
	  beforeUpdate(setup);
	  afterUpdate(setup);
	</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const setup")
	assertHasDeclPrefix(t, entries, "hook onMount")
	assertHasDeclPrefix(t, entries, "hook onDestroy")
	assertHasDeclPrefix(t, entries, "hook beforeUpdate")
	assertHasDeclPrefix(t, entries, "hook afterUpdate")

	assertEntryDependsOnDeclPrefix(t, entries, "hook onMount", "const setup")
	assertEntryDependsOnDeclPrefix(t, entries, "hook onDestroy", "const setup")
	assertEntryDependsOnDeclPrefix(t, entries, "hook beforeUpdate", "const setup")
	assertEntryDependsOnDeclPrefix(t, entries, "hook afterUpdate", "const setup")
}

func TestParseEntries_AllowlistedLifecycleHooks_ConnectToCallbackDependencies(t *testing.T) {
	tests := []struct {
		name string
		hook string
	}{
		{name: "onDestroy", hook: "onDestroy"},
		{name: "beforeUpdate", hook: "beforeUpdate"},
		{name: "afterUpdate", hook: "afterUpdate"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			src := `
			<script lang="ts">
			  import { ` + tc.hook + ` } from 'svelte';
			  const value = 1;

			  ` + tc.hook + `(() => {
			    console.log(value);
			  });
			</script>
			`

			entries, err := ParseEntries(src)
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}

			assertHasDeclPrefix(t, entries, "import "+tc.hook)
			assertHasDeclPrefix(t, entries, "const value")
			assertHasDeclPrefix(t, entries, "hook "+tc.hook)
			assertEntryDependsOnDeclPrefix(t, entries, "hook "+tc.hook, "import "+tc.hook)
			assertEntryDependsOnDeclPrefix(t, entries, "hook "+tc.hook, "const value")
		})
	}
}

func TestParseEntries_NonAllowlistedCallbacksDoNotProduceHookEntries(t *testing.T) {
	src := `
	<script lang="ts">
	  const value = 1;
	  register(() => {
	    console.log(value);
	  });
	</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const value")
	assertNoDeclPrefix(t, entries, "hook register")
}

func TestParseEntries_EffectRuneConnectsToCallbackDependencies(t *testing.T) {
	src := `
	<script lang="ts">
	  let x = $state(1);
	  let y = $state(2);

	  $effect(() => {
	    console.llg(x + y);
	  });
	</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "let x")
	assertHasDeclPrefix(t, entries, "let y")
	assertHasDeclPrefix(t, entries, "hook $effect")

	assertEntryDependsOnDeclPrefix(t, entries, "hook $effect", "let x")
	assertEntryDependsOnDeclPrefix(t, entries, "hook $effect", "let y")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island when $effect callback uses module symbols, got %d", len(islands))
	}
}

func TestParseEntries_ShortPropSyntaxConnectsAllShorthandPropsToRenderedElement(t *testing.T) {
	src := `
	<script lang="ts">
	  import AddressForm from './AddressForm.svelte';
	  let mapKey = 'abc';
	  const wizard = { state: { step: 'address' } };
	</script>

	{#if wizard.state.step === 'address'}
	  <AddressForm {wizard} {mapKey} />
	{/if}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertTemplateDependsOnDeclPrefix(t, entries, "const wizard")
	assertTemplateDependsOnDeclPrefix(t, entries, "let mapKey")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for shorthand props on same element, got %d", len(islands))
	}
}

func TestParseEntries_JobListComponent_StaysConnectedAsSingleIsland(t *testing.T) {
	src := `
	<script lang="ts">
	  import { Row } from 'library';
	    import clock from 'clock';
	    import Badge from './Badge.svelte';
	    import jobStore from './jobs';
	    
	    function describeJob(item: { title?: string; startedAt?: number }) {
	      if (clock.running && item.startedAt) {
	        return clock.since(item.startedAt) + ' ' + item.title;
	      }
	      return item.title ?? '';
	    }
	    
	    function cancelJob(item: { id?: string }) {
	      jobStore.delete(item.id);
	    }
	    </script>
	    
	    {#each $jobStore as entry (entry.id)}
	    {@const job = entry.job}
	    {@const label = describeJob(job)}
	    <Row onCancel={() => cancelJob(job)}>
	      {#if job.urgent}
	        <Badge input={label} />
	      {:else}
	        {label}
	      {/if}
	    </Row>
	    {/each}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for job list component, got %d", len(islands))
	}
}

func assertHasDeclPrefix(t *testing.T, entries []core.Entry, prefix string) {
	t.Helper()
	_ = findEntryByDeclPrefix(t, entries, prefix)
}

func assertNoDeclPrefix(t *testing.T, entries []core.Entry, prefix string) {
	t.Helper()
	for _, entry := range entries {
		if matchesDeclPrefix(entry.Decl, prefix) {
			t.Fatalf("did not expect declaration with prefix %q; entries: %#v", prefix, entries)
		}
	}
}

func findEntryByDeclPrefix(t *testing.T, entries []core.Entry, prefix string) core.Entry {
	t.Helper()
	matches := make([]core.Entry, 0, 1)
	for _, e := range entries {
		if matchesDeclPrefix(e.Decl, prefix) {
			matches = append(matches, e)
		}
	}

	if len(matches) == 0 {
		t.Fatalf("no declaration found with prefix %q; entries: %#v", prefix, entries)
	}
	if len(matches) > 1 {
		t.Fatalf("ambiguous declaration prefix %q; matches: %#v", prefix, matches)
	}
	return matches[0]
}

func matchesDeclPrefix(decl string, prefix string) bool {
	if !strings.HasPrefix(decl, prefix) {
		return false
	}
	if len(decl) == len(prefix) {
		return true
	}
	next := decl[len(prefix)]
	return !(next == '_' || (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || (next >= '0' && next <= '9'))
}

func assertTemplateDependsOnDeclPrefix(t *testing.T, entries []core.Entry, targetPrefix string) {
	t.Helper()
	if !hasTemplateDepOnDeclPrefix(t, entries, targetPrefix) {
		t.Fatalf("expected at least one template node to depend on %q; entries: %#v", targetPrefix, entries)
	}
}

func assertTemplateDoesNotDependOnDeclPrefix(t *testing.T, entries []core.Entry, targetPrefix string) {
	t.Helper()
	if hasTemplateDepOnDeclPrefix(t, entries, targetPrefix) {
		t.Fatalf("expected template nodes not to depend on %q; entries: %#v", targetPrefix, entries)
	}
}

func hasTemplateDepOnDeclPrefix(t *testing.T, entries []core.Entry, targetPrefix string) bool {
	t.Helper()
	target := findEntryByDeclPrefix(t, entries, targetPrefix)
	for _, e := range entries {
		if !strings.HasPrefix(e.Decl, "template ") {
			continue
		}
		for _, depID := range e.Deps {
			if depID == target.Id {
				return true
			}
		}
	}
	return false
}

func assertEntryDependsOnDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, toPrefix string) {
	t.Helper()
	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	to := findEntryByDeclPrefix(t, entries, toPrefix)
	for _, depID := range from.Deps {
		if depID == to.Id {
			return
		}
	}
	t.Fatalf("expected %q to depend on %q; from entry: %#v", fromPrefix, toPrefix, from)
}

func assertEntryDoesNotDependOnDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, toPrefix string) {
	t.Helper()
	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	to := findEntryByDeclPrefix(t, entries, toPrefix)
	for _, depID := range from.Deps {
		if depID == to.Id {
			t.Fatalf("expected %q not to depend on %q; from entry: %#v", fromPrefix, toPrefix, from)
		}
	}
}

func assertSameIslandByDeclPrefix(t *testing.T, entries []core.Entry, islands core.Islands, leftPrefix string, rightPrefix string) {
	t.Helper()
	left := findEntryByDeclPrefix(t, entries, leftPrefix)
	right := findEntryByDeclPrefix(t, entries, rightPrefix)
	leftIsland := islandIndexForEntryID(islands, left.Id)
	rightIsland := islandIndexForEntryID(islands, right.Id)
	if leftIsland < 0 || rightIsland < 0 {
		t.Fatalf("failed to locate islands for %q or %q", leftPrefix, rightPrefix)
	}
	if leftIsland != rightIsland {
		t.Fatalf("expected %q and %q to be in same island, got %d and %d", leftPrefix, rightPrefix, leftIsland, rightIsland)
	}
}

func assertDifferentIslandsByDeclPrefix(t *testing.T, entries []core.Entry, islands core.Islands, leftPrefix string, rightPrefix string) {
	t.Helper()
	left := findEntryByDeclPrefix(t, entries, leftPrefix)
	right := findEntryByDeclPrefix(t, entries, rightPrefix)
	leftIsland := islandIndexForEntryID(islands, left.Id)
	rightIsland := islandIndexForEntryID(islands, right.Id)
	if leftIsland < 0 || rightIsland < 0 {
		t.Fatalf("failed to locate islands for %q or %q", leftPrefix, rightPrefix)
	}
	if leftIsland == rightIsland {
		t.Fatalf("expected %q and %q to be in different islands, both in %d", leftPrefix, rightPrefix, leftIsland)
	}
}

func islandIndexForEntryID(islands core.Islands, id int) int {
	for i, island := range islands {
		for _, entry := range island {
			if entry.Id == id {
				return i
			}
		}
	}
	return -1
}
