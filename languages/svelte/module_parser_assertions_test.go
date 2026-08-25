package svelte

import (
	"strings"
	"testing"

	"gohesion/core"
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

func assertEntryCount(t *testing.T, entries []core.Entry, expected int) {
	t.Helper()
	if len(entries) != expected {
		t.Fatalf("expected %d nodes, got %d; entries: %#v", expected, len(entries), entries)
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

func depIDsContain(depIDs []int, targetID int) bool {
	for _, depID := range depIDs {
		if depID == targetID {
			return true
		}
	}
	return false
}

// assertEdge checks for an edge in either direction. Cohesion treats the graph
// as undirected, so which endpoint records the other does not matter.
func assertEdge(t *testing.T, entries []core.Entry, leftPrefix string, rightPrefix string) {
	t.Helper()
	if !hasEdge(t, entries, leftPrefix, rightPrefix) {
		t.Fatalf("expected an edge between %q and %q; entries: %#v", leftPrefix, rightPrefix, entries)
	}
}

func assertNoEdge(t *testing.T, entries []core.Entry, leftPrefix string, rightPrefix string) {
	t.Helper()
	if hasEdge(t, entries, leftPrefix, rightPrefix) {
		t.Fatalf("expected no edge between %q and %q; entries: %#v", leftPrefix, rightPrefix, entries)
	}
}

func hasEdge(t *testing.T, entries []core.Entry, leftPrefix string, rightPrefix string) bool {
	t.Helper()
	left := findEntryByDeclPrefix(t, entries, leftPrefix)
	right := findEntryByDeclPrefix(t, entries, rightPrefix)
	return depIDsContain(left.Deps, right.Id) || depIDsContain(right.Deps, left.Id)
}

func parseFixture(t *testing.T, src string) []core.Entry {
	t.Helper()
	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	return entries
}

func assertIslandCount(t *testing.T, entries []core.Entry, expected int) core.Islands {
	t.Helper()
	islands := core.GroupIslands(entries)
	if len(islands) != expected {
		t.Fatalf("expected %d islands, got %d; entries: %#v", expected, len(islands), entries)
	}
	return islands
}

func assertCohesion(t *testing.T, entries []core.Entry, expected float64) {
	t.Helper()
	got := core.GroupIslands(entries).Cohesion()
	if got != expected {
		t.Fatalf("expected cohesion %v, got %v; entries: %#v", expected, got, entries)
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
