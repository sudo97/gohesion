package svelte

import (
	"strings"
	"testing"

	"ts-cohesion/core"
)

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
	return hasPrefixBoundary(decl, len(prefix))
}

func hasPrefixBoundary(value string, index int) bool {
	if index >= len(value) {
		return true
	}
	return !isIdentifierChar(value[index])
}

func isIdentifierChar(ch byte) bool {
	if ch == '_' {
		return true
	}
	if ch >= 'a' && ch <= 'z' {
		return true
	}
	if ch >= 'A' && ch <= 'Z' {
		return true
	}
	return ch >= '0' && ch <= '9'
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
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Decl, "template ") {
			continue
		}
		if depIDsContain(entry.Deps, target.Id) {
			return true
		}
	}
	return false
}

func depIDsContain(depIDs []int, targetID int) bool {
	for _, depID := range depIDs {
		if depID == targetID {
			return true
		}
	}
	return false
}

func assertEntryDependsOnDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, toPrefix string) {
	t.Helper()
	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	to := findEntryByDeclPrefix(t, entries, toPrefix)
	if depIDsContain(from.Deps, to.Id) {
		return
	}
	t.Fatalf("expected %q to depend on %q; from entry: %#v", fromPrefix, toPrefix, from)
}

func assertEntryDoesNotDependOnDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, toPrefix string) {
	t.Helper()
	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	to := findEntryByDeclPrefix(t, entries, toPrefix)
	if depIDsContain(from.Deps, to.Id) {
		t.Fatalf("expected %q not to depend on %q; from entry: %#v", fromPrefix, toPrefix, from)
	}
}

type hookConnectivityExpectation struct {
	hookDecl      string
	requiredDecls []string
	requiredDeps  []string
}

func assertHookConnectivity(t *testing.T, src string, expected hookConnectivityExpectation) {
	t.Helper()
	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	for _, decl := range expected.requiredDecls {
		assertHasDeclPrefix(t, entries, decl)
	}
	for _, dep := range expected.requiredDeps {
		assertEntryDependsOnDeclPrefix(t, entries, expected.hookDecl, dep)
	}
	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected 1 island when %s callback uses module symbols, got %d", expected.hookDecl, len(islands))
	}
}

type islandAssertions struct {
	t       *testing.T
	entries []core.Entry
	islands core.Islands
}

func newIslandAssertions(t *testing.T, entries []core.Entry, islands core.Islands) islandAssertions {
	t.Helper()
	return islandAssertions{t: t, entries: entries, islands: islands}
}

func (a islandAssertions) same(leftPrefix string, rightPrefix string) {
	a.assertRelation(leftPrefix, rightPrefix, true)
}

func (a islandAssertions) different(leftPrefix string, rightPrefix string) {
	a.assertRelation(leftPrefix, rightPrefix, false)
}

func (a islandAssertions) assertRelation(leftPrefix string, rightPrefix string, expectSame bool) {
	a.t.Helper()
	left := findEntryByDeclPrefix(a.t, a.entries, leftPrefix)
	right := findEntryByDeclPrefix(a.t, a.entries, rightPrefix)
	leftIsland := islandIndexForEntryID(a.islands, left.Id)
	rightIsland := islandIndexForEntryID(a.islands, right.Id)
	if leftIsland < 0 || rightIsland < 0 {
		a.t.Fatalf("failed to locate islands for %q or %q", leftPrefix, rightPrefix)
	}
	if expectSame && leftIsland != rightIsland {
		a.t.Fatalf("expected %q and %q to be in same island, got %d and %d", leftPrefix, rightPrefix, leftIsland, rightIsland)
	}
	if !expectSame && leftIsland == rightIsland {
		a.t.Fatalf("expected %q and %q to be in different islands, both in %d", leftPrefix, rightPrefix, leftIsland)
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

func jobListComponentFixture() string {
	return `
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
}
