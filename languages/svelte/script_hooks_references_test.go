package svelte

import "testing"

// Hook callbacks resolve their references through their own walk in script_hooks.go
// rather than through typescript.ParseEntries, so the reference-detection bugs
// fixed in the TypeScript frontend need covering here independently.

func TestHookCallback_ObjectLiteralShorthandPropertyIsReference(t *testing.T) {
	src := `
		<script lang="ts">
		  import { onMount } from 'svelte';

		  const alpha = 1;

		  function send(payload: unknown) { return payload; }

		  onMount(() => {
		    send({ alpha });
		  });
		</script>
	`

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook onMount",
		requiredDecls: []string{"const alpha", "function send"},
		requiredDeps:  []string{"const alpha", "function send"},
	})
}

func TestHookCallback_ObjectPatternDefaultIsNotALocalBinding(t *testing.T) {
	src := `
		<script lang="ts">
		  import { onMount } from 'svelte';

		  const THRESHOLD = 0.4;

		  onMount(() => {
		    const params: { value?: number } = {};
		    const { value = THRESHOLD } = params;
		    return value;
		  });
		</script>
	`

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook onMount",
		requiredDecls: []string{"const THRESHOLD"},
		requiredDeps:  []string{"const THRESHOLD"},
	})
}

func TestHookCallback_ArrayPatternDefaultIsNotALocalBinding(t *testing.T) {
	src := `
		<script lang="ts">
		  import { onMount } from 'svelte';

		  const THRESHOLD = 0.4;

		  onMount(() => {
		    const values: number[] = [];
		    const [value = THRESHOLD] = values;
		    return value;
		  });
		</script>
	`

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook onMount",
		requiredDecls: []string{"const THRESHOLD"},
		requiredDeps:  []string{"const THRESHOLD"},
	})
}

func TestHookCallback_NestedBlockShadowDoesNotHideModuleReference(t *testing.T) {
	src := `
		<script lang="ts">
		  import { onMount } from 'svelte';

		  const LIMIT = 10;

		  onMount(() => {
		    const used = LIMIT;
		    {
		      const LIMIT = 99;
		      void LIMIT;
		    }
		    return used;
		  });
		</script>
	`

	assertHookConnectivity(t, src, hookConnectivityExpectation{
		hookDecl:      "hook onMount",
		requiredDecls: []string{"const LIMIT"},
		requiredDeps:  []string{"const LIMIT"},
	})
}

// Control: a shadow in the callback's own statement list still shadows.
func TestHookCallback_CallbackBodyShadowStillHidesModuleReference(t *testing.T) {
	src := `
		<script lang="ts">
		  import { onMount } from 'svelte';

		  const LIMIT = 10;

		  function report(value: number) { return value; }

		  onMount(() => {
		    const LIMIT = 99;
		    report(LIMIT);
		  });
		</script>
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertEntryDependsOnDeclPrefix(t, entries, "hook onMount", "function report")
	assertEntryDoesNotDependOnDeclPrefix(t, entries, "hook onMount", "const LIMIT")
}
