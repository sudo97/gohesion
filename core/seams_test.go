package core

import (
	"reflect"
	"sort"
	"testing"
)

// These tests describe desired behavior for seam detection algorithms.
// They are intentionally written before implementation (TDD) and should fail
// until FindEdgeSeams / FindArticulationPoints are implemented.

func TestFindEdgeSeams_SingleBridgeBetweenLargeClusters(t *testing.T) {
	adj := buildTwoLargeClusters([2]int{4, 5}) // single cross-cluster dependency

	entries := entriesFromAdj(adj)
	candidates := FindEdgeSeams(entries, 1, 3)

	assertContainsPartition(t, candidates, []int{1, 2, 3, 4}, []int{5, 6, 7, 8}, "expected seam splitting [1 2 3 4] and [5 6 7 8]")
}

func TestFindEdgeSeams_TwoEdgeSeamBetweenLargeClusters(t *testing.T) {
	adj := buildTwoLargeClusters([2]int{3, 5}, [2]int{4, 6}) // exactly two cross edges

	entries := entriesFromAdj(adj)
	candidates := FindEdgeSeams(entries, 2, 3)

	assertContainsPartition(t, candidates, []int{1, 2, 3, 4}, []int{5, 6, 7, 8}, "expected seam splitting [1 2 3 4] and [5 6 7 8]")
}

func TestFindEdgeSeams_NoSeamInWellMixedGraph(t *testing.T) {
	adj := map[int][]int{}
	left := []int{1, 2, 3, 4}
	right := []int{5, 6, 7, 8}
	addClique(adj, left)
	addClique(adj, right)

	for _, l := range left {
		for _, r := range right {
			addDep(adj, l, r)
		}
	}

	entries := entriesFromAdj(adj)
	candidates := FindEdgeSeams(entries, 2, 3)
	if len(candidates) != 0 {
		t.Fatalf("expected no seam candidates in well-mixed graph, got %#v", candidates)
	}
}

func TestFindEdgeSeams_IgnoresTinySplit(t *testing.T) {
	adj := map[int][]int{}
	addClique(adj, []int{1, 2, 3, 4, 5})
	addDep(adj, 6, 1) // tiny leaf attached by one edge

	entries := entriesFromAdj(adj)
	candidates := FindEdgeSeams(entries, 1, 2)
	if len(candidates) != 0 {
		t.Fatalf("expected no seam candidates due to min cluster size, got %#v", candidates)
	}
}

func TestFindArticulationPoints_GatewayNode(t *testing.T) {
	adj := map[int][]int{}
	addClique(adj, []int{1, 2, 3, 4})
	addClique(adj, []int{5, 6, 7, 8})

	// Multiple dependencies cross the seam, but all through node 5.
	addDep(adj, 1, 5)
	addDep(adj, 2, 5)
	addDep(adj, 3, 5)
	addDep(adj, 4, 5)

	entries := entriesFromAdj(adj)
	points := FindArticulationPoints(entries)
	if !containsEntryID(points, 5) {
		t.Fatalf("expected node 5 to be an articulation/gateway point, got %#v", points)
	}
}

func TestFindArticulationPoints_SingleConnectorNode(t *testing.T) {
	adj := map[int][]int{}
	addClique(adj, []int{1, 2, 3})
	addClique(adj, []int{4, 5, 6})

	addDep(adj, 2, 7)
	addDep(adj, 7, 4)

	entries := entriesFromAdj(adj)
	points := FindArticulationPoints(entries)
	if !containsEntryID(points, 7) {
		t.Fatalf("expected node 7 to be an articulation point, got %#v", points)
	}
}

func TestFindEdgeSeams_MultipleIndependentSeams(t *testing.T) {
	adj := map[int][]int{}
	addClique(adj, []int{1, 2, 3})
	addClique(adj, []int{4, 5, 6})
	addClique(adj, []int{7, 8, 9})

	addDep(adj, 3, 4) // seam 1
	addDep(adj, 6, 7) // seam 2

	entries := entriesFromAdj(adj)
	candidates := FindEdgeSeams(entries, 1, 3)

	assertContainsPartition(t, candidates, []int{1, 2, 3}, []int{4, 5, 6, 7, 8, 9}, "expected seam [1 2 3] | [4..9]")
	assertContainsPartition(t, candidates, []int{1, 2, 3, 4, 5, 6}, []int{7, 8, 9}, "expected seam [1..6] | [7 8 9]")
}

func assertContainsPartition(t *testing.T, candidates []Islands, expectedA []int, expectedB []int, message string) {
	t.Helper()
	if !containsPartition(candidates, expectedA, expectedB) {
		t.Fatalf("%s, got %#v", message, candidates)
	}
}

func buildTwoLargeClusters(crossEdges ...[2]int) map[int][]int {
	adj := map[int][]int{}
	addClique(adj, []int{1, 2, 3, 4})
	addClique(adj, []int{5, 6, 7, 8})
	for _, edge := range crossEdges {
		addDep(adj, edge[0], edge[1])
	}
	return adj
}

func containsPartition(candidates []Islands, expectedA []int, expectedB []int) bool {
	normalizeIDs(expectedA)
	normalizeIDs(expectedB)

	for _, candidate := range candidates {
		if len(candidate) != 2 {
			continue
		}

		a := idsOf(candidate[0])
		b := idsOf(candidate[1])

		if samePartitionInAnyOrder(a, b, expectedA, expectedB) {
			return true
		}
	}

	return false
}

func samePartitionInAnyOrder(a []int, b []int, expectedA []int, expectedB []int) bool {
	return partitionMatches(a, b, expectedA, expectedB) || partitionMatches(a, b, expectedB, expectedA)
}

func partitionMatches(actualA []int, actualB []int, expectedA []int, expectedB []int) bool {
	return reflect.DeepEqual(actualA, expectedA) && reflect.DeepEqual(actualB, expectedB)
}

func idsOf(group []Entry) []int {
	ids := make([]int, 0, len(group))
	for _, e := range group {
		ids = append(ids, e.Id)
	}
	normalizeIDs(ids)
	return ids
}

func containsEntryID(entries []Entry, id int) bool {
	for _, e := range entries {
		if e.Id == id {
			return true
		}
	}
	return false
}

func entriesFromAdj(adj map[int][]int) []Entry {
	ids := make([]int, 0, len(adj))
	for id := range adj {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	entries := make([]Entry, 0, len(ids))
	for _, id := range ids {
		deps := append([]int{}, adj[id]...)
		normalizeIDs(deps)
		entries = append(entries, Entry{Id: id, Decl: "node", Line: id, Col: 1, Deps: deps})
	}

	return entries
}

func addClique(adj map[int][]int, ids []int) {
	ensureNodes(adj, ids)
	for _, from := range ids {
		for _, to := range ids {
			if from != to {
				addDep(adj, from, to)
			}
		}
	}
}

func ensureNodes(adj map[int][]int, ids []int) {
	for _, id := range ids {
		if _, ok := adj[id]; !ok {
			adj[id] = []int{}
		}
	}
}

func addDep(adj map[int][]int, from int, to int) {
	if _, ok := adj[from]; !ok {
		adj[from] = []int{}
	}
	if _, ok := adj[to]; !ok {
		adj[to] = []int{}
	}
	adj[from] = append(adj[from], to)
}

func normalizeIDs(ids []int) {
	sort.Ints(ids)
}
