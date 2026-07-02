package svelte

import (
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

	islandsAssert := newIslandAssertions(t, entries, islands)
	islandsAssert.same("const search", "function runSearch")
	islandsAssert.same("const clock", "function isoNow")
	islandsAssert.same("const pricing", "const gross")

	islandsAssert.different("const search", "const clock")
	islandsAssert.different("const search", "const pricing")
	islandsAssert.different("const clock", "const pricing")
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

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook onMount",
		requiredDecls: []string{"import onMount", "const value", "const load", "hook onMount"},
		requiredDeps:  []string{"import onMount", "const load"},
	})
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

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook $effect",
		requiredDecls: []string{"let x", "let y", "hook $effect"},
		requiredDeps:  []string{"let x", "let y"},
	})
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
	entries, err := ParseEntries(jobListComponentFixture())
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island for job list component, got %d", len(islands))
	}
}
