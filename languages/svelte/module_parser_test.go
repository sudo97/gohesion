package svelte

import (
	"strings"
	"testing"
)

// The example ids in these test names refer to svelte-cohesion-v3.md, where each
// case carries the reviewed verdict the test encodes.

func TestParseEntries_IncludesBothInstanceAndModuleScriptDeclarations(t *testing.T) {
	entries := parseFixture(t, `
	<script context="module" lang="ts">
	  export const fromModule = 1;
	</script>

	<script lang="ts">
	  const fromInstance = 2;
	</script>
	`)

	assertHasDeclPrefix(t, entries, "const fromModule")
	assertHasDeclPrefix(t, entries, "const fromInstance")
}

// A5: `a` and `b` never share a statement, but the intermediate consts are nodes
// too, so the chain is one island of four.
func TestParseEntries_A5_ChainThroughIntermediateConsts_IsOneIsland(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);

	  const tmp = a + 1;
	  const result = tmp + b;
	</script>
	`)

	assertEntryCount(t, entries, 4)
	assertEdge(t, entries, "const tmp", "let a")
	assertEdge(t, entries, "const result", "const tmp")
	assertEdge(t, entries, "const result", "let b")
	assertNoEdge(t, entries, "let a", "let b")
	assertIslandCount(t, entries, 1)
}

// A6: two declarations that never reference each other stay apart.
func TestParseEntries_A6_UnrelatedState_HasTwoIslands(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);
	</script>
	`)

	assertIslandCount(t, entries, 2)
	assertCohesion(t, entries, 0.5)
}

// A2: a bare assignment statement connects both sides.
func TestParseEntries_A2_AssignmentStatement_ConnectsBothSides(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let source = $state(0);
	  let mirror = $state(0);

	  mirror = source;
	</script>
	`)

	assertEdge(t, entries, "let mirror", "let source")
	assertIslandCount(t, entries, 1)
}

// A7: a debug statement that reaches production is a real connection.
func TestParseEntries_A7_ConsoleLogStatement_ConnectsItsArguments(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let cartTotal = $state(0);
	  let sidebarOpen = $state(false);

	  console.log(cartTotal, sidebarOpen);
	</script>
	`)

	assertEdge(t, entries, "let cartTotal", "let sidebarOpen")
	assertIslandCount(t, entries, 1)
}

// A8: an object literal is one expression, so it forms a clique.
func TestParseEntries_A8_ObjectLiteralSnapshot_ConnectsEveryField(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let name = $state('');
	  let email = $state('');
	  let theme = $state('dark');

	  const snapshot = { name, email, theme };
	</script>
	`)

	assertEdge(t, entries, "const snapshot", "let name")
	assertEdge(t, entries, "const snapshot", "let email")
	assertEdge(t, entries, "const snapshot", "let theme")
	assertIslandCount(t, entries, 1)
}

// B1: the derived is a node connected to both operands.
func TestParseEntries_B1_Derived_IsNodeConnectedToOperands(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let price = $state(0);
	  let qty = $state(0);

	  let subtotal = $derived(price * qty);
	</script>
	`)

	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "let subtotal", "let price")
	assertEdge(t, entries, "let subtotal", "let qty")
	assertIslandCount(t, entries, 1)
}

// B3: separate deriveds joined by a third derived land in one island.
func TestParseEntries_B3_DerivedOfDeriveds_IsOneIsland(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);

	  let aDouble = $derived(a * 2);
	  let bDouble = $derived(b * 2);
	  let sum = $derived(aDouble + bDouble);
	</script>
	`)

	assertNoEdge(t, entries, "let a", "let b")
	assertIslandCount(t, entries, 1)
}

// C1: `$effect` is a hyperedge, not a node.
func TestParseEntries_C1_Effect_ConnectsReferencesWithoutBecomingANode(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let userId = $state(1);
	  let logEnabled = $state(true);

	  $effect(() => {
	    if (logEnabled) fetch('/api/user/' + userId);
	  });
	</script>
	`)

	assertEntryCount(t, entries, 2)
	assertNoDeclPrefix(t, entries, "hook")
	assertEdge(t, entries, "let userId", "let logEnabled")
	assertIslandCount(t, entries, 1)
}

// C2: a function body connects what it references.
func TestParseEntries_C2_FunctionBody_ConnectsItsReferences(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let email = $state('');
	  let password = $state('');

	  function submit() {
	    login(email, password);
	  }
	</script>
	`)

	assertEdge(t, entries, "function submit", "let email")
	assertEdge(t, entries, "function submit", "let password")
	assertIslandCount(t, entries, 1)
}

// C6: sibling functions that never call each other give two islands of two.
func TestParseEntries_C6_SiblingFunctions_HaveTwoIslands(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);

	  function bumpA() { a++; }
	  function bumpB() { b++; }
	</script>
	`)

	assertEntryCount(t, entries, 4)
	islands := assertIslandCount(t, entries, 2)
	islandsAssert := newIslandAssertions(t, entries, islands)
	islandsAssert.same("let a", "function bumpA")
	islandsAssert.same("let b", "function bumpB")
	islandsAssert.different("let a", "let b")
}

// C7: a third function calling both merges the islands.
func TestParseEntries_C7_FunctionCallingBothSiblings_MergesIslands(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);

	  function bumpA() { a++; }
	  function bumpB() { b++; }

	  function bumpBoth() { bumpA(); bumpB(); }
	</script>
	`)

	assertEdge(t, entries, "function bumpBoth", "function bumpA")
	assertEdge(t, entries, "function bumpBoth", "function bumpB")
	assertIslandCount(t, entries, 1)
}

// D2: a plain DOM element is a rendered node just as much as a component.
func TestParseEntries_D2_DomElementProps_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let value = $state('');
	  let disabled = $state(false);
	</script>

	<input {value} {disabled} />
	`)

	assertEdge(t, entries, "let value", "let disabled")
	assertIslandCount(t, entries, 1)
}

// D4: two unrelated handlers on the same element are still one hyperedge.
func TestParseEntries_D4_TwoHandlersOnSameElement_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let cart = $state([]);
	  let tooltipVisible = $state(false);
	</script>

	<button
	  onclick={() => cart.push('item')}
	  onmouseenter={() => (tooltipVisible = true)}
	>buy</button>
	`)

	assertEdge(t, entries, "let cart", "let tooltipVisible")
	assertIslandCount(t, entries, 1)
}

// D5: each instance is its own hyperedge, and an import is not a node, so the
// two instances share nothing.
func TestParseEntries_D5_TwoInstancesOfSameComponent_AreNotConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  import Counter from './Counter.svelte';
	  let a = $state(0);
	  let b = $state(0);
	</script>

	<Counter value={a} />
	<Counter value={b} />
	`)

	assertEntryCount(t, entries, 2)
	assertNoDeclPrefix(t, entries, "import Counter")
	assertNoEdge(t, entries, "let a", "let b")
	islands := assertIslandCount(t, entries, 2)
	newIslandAssertions(t, entries, islands).different("let a", "let b")
}

// D6: `bind:` is a prop.
func TestParseEntries_D6_BindShorthandProps_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let name = $state('');
	  let age = $state(0);
	</script>

	<Form bind:name bind:age />
	`)

	assertEdge(t, entries, "let name", "let age")
	assertIslandCount(t, entries, 1)
}

// D6 variant: a bound directive with an explicit value refers to the value, not
// to a declaration named after the colon.
func TestParseEntries_D6_BindWithExplicitValue_UsesTheValueExpression(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let value = $state('');
	  let chosen = $state('');
	</script>

	<input bind:value={chosen} />
	`)

	assertNoEdge(t, entries, "let value", "let chosen")
	assertIslandCount(t, entries, 2)
}

// D8: sharing an ancestor element connects nothing.
func TestParseEntries_D8_NestedChildrenOfSameComponent_AreNotConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let title = $state('');
	  let body = $state('');
	</script>

	<Card>
	  <h1>{title}</h1>
	  <p>{body}</p>
	</Card>
	`)

	assertNoEdge(t, entries, "let title", "let body")
	assertIslandCount(t, entries, 2)
}

// A component's children are its `children` snippet prop, so its props reach
// what the children render, at any depth and through blocks.
func TestParseEntries_ComponentProps_ReachWhatTheChildrenRender(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let editable = $state(false);
	  let dialogOpen = $state(false);
	  let order = $state({});
	</script>

	<Card {editable} onEdit={() => (dialogOpen = true)}>
	  {#if order.note}
	    <div>{order.note}</div>
	  {/if}
	</Card>
	`)

	assertEdge(t, entries, "let editable", "let dialogOpen")
	assertEdge(t, entries, "let order", "let editable")
	assertEdge(t, entries, "let order", "let dialogOpen")
	assertIslandCount(t, entries, 1)
}

// The props reach the children as a star, not a clique, so D8 still holds: two
// nodes inside the children are no more related to each other than before.
func TestParseEntries_ComponentChildren_DoNotCliqueWithEachOther(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let theme = $state('dark');
	  let title = $state('');
	  let body = $state('');
	</script>

	<Card class={theme}>
	  <h1>{title}</h1>
	  <p>{body}</p>
	</Card>
	`)

	assertEdge(t, entries, "let theme", "let title")
	assertEdge(t, entries, "let theme", "let body")
	assertNoEdge(t, entries, "let title", "let body")
	assertIslandCount(t, entries, 1)
}

// A DOM element is a primitive component from the author's side, so its props
// reach its subtree the same way a component's do. The graph must not diverge on
// capitalisation.
func TestParseEntries_DomElementProps_ReachNestedChildren(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let theme = $state('dark');
	  let title = $state('');
	</script>

	<div class={theme}>
	  <h1>{title}</h1>
	</div>
	`)

	assertEdge(t, entries, "let theme", "let title")
	assertIslandCount(t, entries, 1)
}

// The same markup with the wrapper spelled as a component gives the same answer.
func TestParseEntries_ComponentAndDomWrappers_AgreeWithEachOther(t *testing.T) {
	markup := `
	<script>
	  let theme = $state('dark');
	  let title = $state('');
	</script>

	<WRAPPER class={theme}>
	  <h1>{title}</h1>
	</WRAPPER>
	`

	for _, tag := range []string{"div", "Shell"} {
		src := strings.ReplaceAll(markup, "WRAPPER", tag)
		entries := parseFixture(t, src)
		assertEdge(t, entries, "let theme", "let title")
		assertIslandCount(t, entries, 1)
	}
}

// A cosmetic wrapper element must not change the grouping: an element's props
// reach any depth, so nesting a rendered slot one level deeper is inert.
func TestParseEntries_CosmeticWrapperElement_DoesNotChangeGrouping(t *testing.T) {
	bare := `
	<script>
	  let { tone, children } = $props();
	</script>

	<div class={tone}>
	  {@render children()}
	</div>
	`
	wrapped := `
	<script>
	  let { tone, children } = $props();
	</script>

	<div class={tone}>
	  <div class="body">{@render children()}</div>
	</div>
	`

	for _, src := range []string{bare, wrapped} {
		entries := parseFixture(t, src)
		assertEdge(t, entries, "let tone", "let children")
		assertIslandCount(t, entries, 1)
	}
}

// D8 variant: a component that only nests imported components has no nodes at
// all, so there is nothing to be cohesive or incohesive about.
func TestParseEntries_D8_DeeplyNestedComponents_HaveNoNodes(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  import A from './A.svelte';
	  import B from './B.svelte';
	  import C from './C.svelte';
	</script>

	<A>
	  <B>
	    <C />
	  </B>
	</A>
	`)

	assertEntryCount(t, entries, 0)
	assertCohesion(t, entries, 1)
}

// D9: interpolations in sibling elements are separate sites.
func TestParseEntries_D9_SiblingInterpolations_AreNotConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);
	</script>

	<p>{a}</p>
	<p>{b}</p>
	`)

	assertNoEdge(t, entries, "let a", "let b")
	assertIslandCount(t, entries, 2)
}

// D10: one expression is one hyperedge.
func TestParseEntries_D10_SameInterpolation_IsConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let a = $state(0);
	  let b = $state(0);
	</script>

	<p>{a + b}</p>
	`)

	assertEdge(t, entries, "let a", "let b")
	assertIslandCount(t, entries, 1)
}

// D11: a named snippet is a node; its body hangs off it, and the `{#each}` that
// renders it connects the collection to it.
func TestParseEntries_D11_NamedSnippet_IsANodeConnectingBodyAndRenderSite(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let items = $state([]);
	  let highlight = $state('');
	</script>

	{#snippet row(item)}
	  <span class:hot={item.id === highlight}>{item.name}</span>
	{/snippet}

	{#each items as item}
	  {@render row(item)}
	{/each}
	`)

	assertHasDeclPrefix(t, entries, "snippet row")
	assertEdge(t, entries, "snippet row", "let highlight")
	assertEdge(t, entries, "snippet row", "let items")
	assertIslandCount(t, entries, 1)
}

// D12: a named snippet declared inside a component is passed to it as a prop, so
// it joins that element's hyperedge alongside the props spelled in the tag.
func TestParseEntries_D12_SnippetInsideComponent_IsAPropOfThatComponent(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let selected = $state(null);
	  let columns = $state([]);
	</script>

	<Table {columns}>
	  {#snippet cell(row)}
	    <b>{row.id === selected}</b>
	  {/snippet}
	</Table>
	`)

	assertEdge(t, entries, "snippet cell", "let selected")
	assertEdge(t, entries, "snippet cell", "let columns")
	assertIslandCount(t, entries, 1)
}

// D12 variant: the snippet is the connection between two props that are never
// mentioned together anywhere else.
func TestParseEntries_D12_SnippetProp_ConnectsPropsMentionedNowhereTogether(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let { title, klass } = $props();
	</script>

	<Component {klass}>
	  {#snippet componentTitle()}
	    {title}
	  {/snippet}
	</Component>
	`)

	assertEntryCount(t, entries, 3)
	assertEdge(t, entries, "snippet componentTitle", "let title")
	assertEdge(t, entries, "snippet componentTitle", "let klass")
	assertIslandCount(t, entries, 1)
}

// A snippet at the top of the template is not a prop of anything, so it joins
// nothing on its own.
func TestParseEntries_TopLevelSnippet_IsNotAPropOfAnything(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let title = $state('');
	  let other = $state('');
	</script>

	{#snippet heading()}
	  {title}
	{/snippet}

	<p>{other}</p>
	`)

	assertEdge(t, entries, "snippet heading", "let title")
	assertNoEdge(t, entries, "snippet heading", "let other")
	assertIslandCount(t, entries, 2)
}

// E1: a condition connects to what its branch renders.
func TestParseEntries_E1_IfCondition_ConnectsToBranchBody(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let expanded = $state(false);
	  let details = $state('');
	</script>

	{#if expanded}
	  <p>{details}</p>
	{/if}
	`)

	assertEdge(t, entries, "let expanded", "let details")
	assertIslandCount(t, entries, 1)
}

// E2: the condition reaches both branches, but the branches are a star around
// it rather than a clique, so the two branch bodies get no direct edge.
func TestParseEntries_E2_IfElse_IsAStarAroundTheCondition(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let loggedIn = $state(false);
	  let userName = $state('');
	  let loginError = $state('');
	</script>

	{#if loggedIn}
	  <p>{userName}</p>
	{:else}
	  <p>{loginError}</p>
	{/if}
	`)

	assertEdge(t, entries, "let loggedIn", "let userName")
	assertEdge(t, entries, "let loggedIn", "let loginError")
	assertNoEdge(t, entries, "let userName", "let loginError")
	assertIslandCount(t, entries, 1)
}

// E2 variant: an `{:else if}` condition reaches its own branch and the ones
// after it, not the branch above it.
func TestParseEntries_E2_ElseIfCondition_ReachesItsOwnBranch(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let first = $state(false);
	  let second = $state(false);
	  let firstBody = $state('');
	  let secondBody = $state('');
	</script>

	{#if first}
	  <p>{firstBody}</p>
	{:else if second}
	  <p>{secondBody}</p>
	{/if}
	`)

	assertEdge(t, entries, "let first", "let firstBody")
	assertEdge(t, entries, "let second", "let secondBody")
	assertEdge(t, entries, "let first", "let secondBody")
	assertNoEdge(t, entries, "let second", "let firstBody")
	assertIslandCount(t, entries, 1)
}

// E3: the collection connects to everything the body renders.
func TestParseEntries_E3_EachCollection_ConnectsToBodyReferences(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let items = $state([]);
	  let selectedId = $state(null);
	</script>

	{#each items as item}
	  <Row {item} active={item.id === selectedId} />
	{/each}
	`)

	assertEdge(t, entries, "let items", "let selectedId")
	assertIslandCount(t, entries, 1)
}

// E3 variant: an `{#each}` parameter shadows a declaration of the same name.
func TestParseEntries_E3_EachParameter_ShadowsDeclarationOfSameName(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  const items = [1, 2, 3];
	  const item = 42;
	  const format = (x) => x;
	</script>

	{#each items as item}
	  {format(item)}
	{/each}
	`)

	assertEdge(t, entries, "const items", "const format")
	assertNoEdge(t, entries, "const item", "const items")
	assertNoEdge(t, entries, "const item", "const format")
}

// E4: the `{:else}` of an `{#each}` is reached by the collection.
func TestParseEntries_E4_EachElse_IsReachedByTheCollection(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let items = $state([]);
	  let emptyMessage = $state('nothing here');
	</script>

	{#each items as item}
	  <Row {item} />
	{:else}
	  <p>{emptyMessage}</p>
	{/each}
	`)

	assertEdge(t, entries, "let items", "let emptyMessage")
	assertIslandCount(t, entries, 1)
}

// E5: every `{#await}` branch is reached by the awaited expression, and the
// branches stay apart from each other.
func TestParseEntries_E5_AwaitBranches_AreAStarAroundThePromise(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let request = $state(null);
	  let spinnerSize = $state(24);
	  let errorPrefix = $state('Failed:');
	</script>

	{#await request}
	  <Spinner size={spinnerSize} />
	{:then data}
	  <pre>{data}</pre>
	{:catch e}
	  <p>{errorPrefix} {e.message}</p>
	{/await}
	`)

	assertEdge(t, entries, "let request", "let spinnerSize")
	assertEdge(t, entries, "let request", "let errorPrefix")
	assertNoEdge(t, entries, "let spinnerSize", "let errorPrefix")
	assertIslandCount(t, entries, 1)
}

// E5 variant: `{:then}` and `{:catch}` bindings shadow declarations.
func TestParseEntries_E5_AwaitBindings_ShadowDeclarationsOfSameName(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  const promise = Promise.resolve(1);
	  const onThen = (x) => x;
	  const value = 123;
	</script>

	{#await promise}
	  loading
	{:then value}
	  {onThen(value)}
	{/await}
	`)

	assertEdge(t, entries, "const promise", "const onThen")
	assertNoEdge(t, entries, "const value", "const promise")
	assertNoEdge(t, entries, "const value", "const onThen")
}

// E6: `{#key}` behaves like any other block.
func TestParseEntries_E6_KeyBlock_ConnectsKeyToBody(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let tabId = $state(0);
	  let scroll = $state(0);
	</script>

	{#key tabId}
	  <Panel {scroll} />
	{/key}
	`)

	assertEdge(t, entries, "let tabId", "let scroll")
	assertIslandCount(t, entries, 1)
}

// E7: a block reaches its whole subtree, at any depth.
func TestParseEntries_E7_NestedBlocks_ReachTheWholeSubtree(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let ready = $state(false);
	  let rows = $state([]);
	  let unit = $state('kg');
	</script>

	{#if ready}
	  {#each rows as row}
	    <span>{row.weight} {unit}</span>
	  {/each}
	{/if}
	`)

	assertEdge(t, entries, "let ready", "let rows")
	assertEdge(t, entries, "let ready", "let unit")
	assertEdge(t, entries, "let rows", "let unit")
	assertIslandCount(t, entries, 1)
}

// E8: a block reaches nothing outside itself.
func TestParseEntries_E8_BlockDoesNotReachSiblingsOutsideIt(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let show = $state(false);
	  let inner = $state('');
	  let outside = $state('');
	</script>

	{#if show}
	  <p>{inner}</p>
	{/if}

	<p>{outside}</p>
	`)

	assertEdge(t, entries, "let show", "let inner")
	assertNoEdge(t, entries, "let show", "let outside")
	assertIslandCount(t, entries, 2)
}

// X1: an element's props and the expressions in its direct children are one
// hyperedge.
func TestParseEntries_X1_PropsAndDirectChildExpression_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let { label, onclick } = $props();
	</script>

	<button {onclick}>{label}</button>
	`)

	assertEntryCount(t, entries, 2)
	assertEdge(t, entries, "let label", "let onclick")
	assertIslandCount(t, entries, 1)
}

// X2: rest props are a single node.
func TestParseEntries_X2_RestProps_AreOneNode(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let { variant, ...rest } = $props();
	</script>

	<div class={variant} {...rest} />
	`)

	assertEntryCount(t, entries, 2)
	assertHasDeclPrefix(t, entries, "let rest")
	assertEdge(t, entries, "let variant", "let rest")
}

// X3: a prop default referencing another prop is one expression.
func TestParseEntries_X3_PropDefaultReferencingAnotherProp_IsConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let { min = 0, max = min + 10 } = $props();
	</script>
	`)

	assertEdge(t, entries, "let max", "let min")
	assertIslandCount(t, entries, 1)
}

// X4: one node scores 1.
func TestParseEntries_X4_SingleNode_HasCohesionOne(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let count = $state(0);
	</script>

	<p>{count}</p>
	`)

	assertEntryCount(t, entries, 1)
	assertCohesion(t, entries, 1)
}

// X5: no nodes scores 1.
func TestParseEntries_X5_NoNodes_HasCohesionOne(t *testing.T) {
	entries := parseFixture(t, `<h1>Static</h1>`)

	assertEntryCount(t, entries, 0)
	assertCohesion(t, entries, 1)
}

// X6: state written from the template and read from an effect is connected.
func TestParseEntries_X6_EffectAndTemplateWrite_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let dirty = $state(false);
	  let form = $state({});

	  $effect(() => { if (dirty) save(form); });
	</script>

	<input oninput={() => (dirty = true)} />
	`)

	assertEdge(t, entries, "let dirty", "let form")
	assertIslandCount(t, entries, 1)
}

// A `{@const}` is a node, and it is scoped to the block that declares it.
func TestParseEntries_TemplateConst_IsANodeScopedToItsBlock(t *testing.T) {
	entries := parseFixture(t, `
	<script>
	  let rows = $state([]);
	  let unit = $state('kg');
	</script>

	{#each rows as row}
	  {@const weight = row.value}
	  <span>{weight} {unit}</span>
	{/each}
	`)

	assertHasDeclPrefix(t, entries, "const weight")
	assertEdge(t, entries, "const weight", "let rows")
	assertEdge(t, entries, "const weight", "let unit")
}

// Lifecycle hooks need no allowlist: they are module-level statements, so the
// statement clique already connects what their callback references. The hook
// itself is neither a node nor an import node.
func TestParseEntries_LifecycleHook_ConnectsCallbackReferencesWithoutANode(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  import { onMount } from 'svelte';
	  const first = 1;
	  const second = 2;

	  onMount(() => {
	    register(first, second);
	  });
	</script>
	`)

	assertEntryCount(t, entries, 2)
	assertNoDeclPrefix(t, entries, "hook onMount")
	assertNoDeclPrefix(t, entries, "import onMount")
	assertEdge(t, entries, "const first", "const second")
	assertIslandCount(t, entries, 1)
}

// A shared `type Props` annotation must not join the props it annotates. It is
// the same edge that destructuring props is defined not to create, one hop away.
func TestParseEntries_SharedPropsTypeAnnotation_DoesNotJoinUnrelatedProps(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  type Props = {
	    search: string;
	    clockNow: number;
	  };

	  let { search, clockNow }: Props = $props();

	  const trimmed = $derived(search.trim());
	  const stamp = $derived(clockNow + 1);
	</script>

	<input value={trimmed} />
	<p>{stamp}</p>
	`)

	assertEntryCount(t, entries, 4)
	assertNoDeclPrefix(t, entries, "type Props")
	assertNoEdge(t, entries, "let search", "let clockNow")

	islands := assertIslandCount(t, entries, 2)
	islandsAssert := newIslandAssertions(t, entries, islands)
	islandsAssert.same("let search", "const trimmed")
	islandsAssert.same("let clockNow", "const stamp")
	islandsAssert.different("let search", "let clockNow")
}

// Types are dropped, but a type's own name never hid a runtime reference, so
// what the annotated declaration does still counts.
func TestParseEntries_TypeAnnotation_DoesNotHideRuntimeReferences(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  interface Row { id: string }

	  let rows = $state<Row[]>([]);
	  let selected = $state<Row | null>(null);

	  const active = $derived(rows.filter((r) => r === selected));
	</script>
	`)

	assertNoDeclPrefix(t, entries, "interface Row")
	assertEdge(t, entries, "const active", "let rows")
	assertEdge(t, entries, "const active", "let selected")
	assertIslandCount(t, entries, 1)
}

// A library call in a statement still joins the states it is called with, which
// is why dropping the import loses nothing.
func TestParseEntries_ImportedLibraryCall_StillConnectsItsArguments(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  import api from './api';
	  let email = $state('');
	  let password = $state('');

	  api.login(email, password);
	</script>
	`)

	assertEntryCount(t, entries, 2)
	assertNoDeclPrefix(t, entries, "import api")
	assertEdge(t, entries, "let email", "let password")
	assertIslandCount(t, entries, 1)
}

// Any call statement counts, not just the lifecycle ones.
func TestParseEntries_ArbitraryCallStatement_ConnectsItsReferences(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  const value = 1;
	  const other = 2;

	  register(value, other);
	</script>
	`)

	assertNoDeclPrefix(t, entries, "hook register")
	assertEdge(t, entries, "const value", "const other")
}

func TestParseEntries_CohesiveComponent_HasSingleIsland(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  const form = $state({
	    email: '',
	    sending: false,
	    message: ''
	  });

	  const canSend = $derived(form.email.includes('@') && !form.sending);

	  async function sendInvite() {
	    form.sending = true;
	    await Promise.resolve();
	    form.message = 'Invite sent';
	  }
	</script>

	<input bind:value={form.email} placeholder="Email" />
	<button onclick={sendInvite} disabled={!canSend}>Send invite</button>
	<p>{form.message}</p>
	`)

	assertIslandCount(t, entries, 1)
}

func TestParseEntries_IncohesiveComponent_HasThreeIslands(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  const search = $state({ query: '' });
	  function runSearch() {
	    return search.query.trim();
	  }

	  const clock = $state({ now: 0 });
	  function isoNow() {
	    return clock.now;
	  }

	  const pricing = $state({ net: 100, tax: 0.2 });
	  const gross = $derived(pricing.net * (1 + pricing.tax));
	</script>

	<input bind:value={search.query} />
	<button onclick={runSearch}>Search</button>

	<p>{isoNow()}</p>
	<p>Total: {gross}</p>
	`)

	islands := assertIslandCount(t, entries, 3)
	islandsAssert := newIslandAssertions(t, entries, islands)
	islandsAssert.same("const search", "function runSearch")
	islandsAssert.same("const clock", "function isoNow")
	islandsAssert.same("const pricing", "const gross")

	islandsAssert.different("const search", "const clock")
	islandsAssert.different("const search", "const pricing")
	islandsAssert.different("const clock", "const pricing")
}

func TestParseEntries_PropsDestructuring_DoesNotCreateDependencyBetweenProps(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  let { a, b } = $props();

	  const useA = () => a + 1;
	  const useB = () => b + 1;
	</script>

	<p>{useA()}</p>
	<p>{useB()}</p>
	`)

	assertEdge(t, entries, "const useA", "let a")
	assertEdge(t, entries, "const useB", "let b")
	assertNoEdge(t, entries, "let a", "let b")
	assertIslandCount(t, entries, 2)
}

func TestParseEntries_ShorthandPropsOnSameElement_AreConnected(t *testing.T) {
	entries := parseFixture(t, `
	<script lang="ts">
	  import AddressForm from './AddressForm.svelte';
	  let mapKey = 'abc';
	  const wizard = { state: { step: 'address' } };
	</script>

	{#if wizard.state.step === 'address'}
	  <AddressForm {wizard} {mapKey} />
	{/if}
	`)

	assertEdge(t, entries, "const wizard", "let mapKey")
}

// The four declarations the job list component actually owns are one island; its
// four imports are not nodes.
func TestParseEntries_JobListComponent_StaysConnectedAsSingleIsland(t *testing.T) {
	entries := parseFixture(t, jobListComponentFixture())

	assertEntryCount(t, entries, 4)
	islands := assertIslandCount(t, entries, 1)
	islandsAssert := newIslandAssertions(t, entries, islands)
	islandsAssert.same("function describeJob", "function cancelJob")
	islandsAssert.same("const job", "const label")
	assertCohesion(t, entries, 1)
}
