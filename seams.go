package main

import (
	"sort"
	"strconv"
	"strings"
)

type undirectedEdge struct {
	a int
	b int
}

func normalizeEdge(a, b int) undirectedEdge {
	if a > b {
		a, b = b, a
	}
	return undirectedEdge{a: a, b: b}
}

func FindEdgeSeams(entries []Entry, maxCutSize int, minClusterSize int) []Islands {
	if maxCutSize <= 0 {
		return nil
	}
	if minClusterSize <= 0 {
		minClusterSize = 1
	}

	idToEntry, adjacency := buildUndirectedGraph(entries)
	components := connectedComponents(adjacency, nil, nil)

	candidatesByKey := map[string]Islands{}
	keys := []string{}

	for _, component := range components {
		if len(component) < 2*minClusterSize {
			continue
		}

		edges := edgesInComponent(component, adjacency)
		if len(edges) == 0 {
			continue
		}

		maxK := maxCutSize
		if maxK > len(edges) {
			maxK = len(edges)
		}

		allowed := toSet(component)
		for k := 1; k <= maxK; k++ {
			forEachEdgeCombination(edges, k, func(cut []undirectedEdge) {
				removed := map[undirectedEdge]struct{}{}
				for _, e := range cut {
					removed[e] = struct{}{}
				}

				split := connectedComponents(adjacency, allowed, removed)
				if len(split) != 2 {
					return
				}

				if len(split[0]) < minClusterSize || len(split[1]) < minClusterSize {
					return
				}

				left, right := canonicalPartition(split[0], split[1])
				key := partitionKey(left, right)
				if _, exists := candidatesByKey[key]; exists {
					return
				}

				candidate := Islands{
					entriesForIDs(left, idToEntry),
					entriesForIDs(right, idToEntry),
				}
				candidatesByKey[key] = candidate
				keys = append(keys, key)
			})
		}
	}

	sort.Strings(keys)
	result := make([]Islands, 0, len(keys))
	for _, key := range keys {
		result = append(result, candidatesByKey[key])
	}

	return result
}

func FindArticulationPoints(entries []Entry) []Entry {
	idToEntry, adjacency := buildUndirectedGraph(entries)

	ids := make([]int, 0, len(adjacency))
	for id := range adjacency {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	visited := map[int]bool{}
	discovery := map[int]int{}
	low := map[int]int{}
	parent := map[int]int{}
	articulation := map[int]bool{}
	clock := 0

	var dfs func(int)
	dfs = func(u int) {
		visited[u] = true
		clock++
		discovery[u] = clock
		low[u] = clock
		children := 0

		neighbors := make([]int, 0, len(adjacency[u]))
		for v := range adjacency[u] {
			neighbors = append(neighbors, v)
		}
		sort.Ints(neighbors)

		for _, v := range neighbors {
			if !visited[v] {
				parent[v] = u
				children++
				dfs(v)

				if low[v] < low[u] {
					low[u] = low[v]
				}

				_, hasParent := parent[u]
				if !hasParent && children > 1 {
					articulation[u] = true
				}
				if hasParent && low[v] >= discovery[u] {
					articulation[u] = true
				}
				continue
			}

			if p, ok := parent[u]; !ok || v != p {
				if discovery[v] < low[u] {
					low[u] = discovery[v]
				}
			}
		}
	}

	for _, id := range ids {
		if !visited[id] {
			dfs(id)
		}
	}

	pointIDs := make([]int, 0, len(articulation))
	for id := range articulation {
		pointIDs = append(pointIDs, id)
	}
	sort.Ints(pointIDs)

	points := make([]Entry, 0, len(pointIDs))
	for _, id := range pointIDs {
		points = append(points, idToEntry[id])
	}

	return points
}

func buildUndirectedGraph(entries []Entry) (map[int]Entry, map[int]map[int]struct{}) {
	idToEntry := map[int]Entry{}
	for _, e := range entries {
		if _, exists := idToEntry[e.Id]; !exists {
			idToEntry[e.Id] = e
		}
	}

	adjacency := map[int]map[int]struct{}{}
	for id := range idToEntry {
		adjacency[id] = map[int]struct{}{}
	}

	for _, e := range entries {
		if _, ok := idToEntry[e.Id]; !ok {
			continue
		}
		for _, dep := range e.Deps {
			if dep == e.Id {
				continue
			}
			if _, ok := idToEntry[dep]; !ok {
				continue
			}

			adjacency[e.Id][dep] = struct{}{}
			adjacency[dep][e.Id] = struct{}{}
		}
	}

	return idToEntry, adjacency
}

func edgesInComponent(component []int, adjacency map[int]map[int]struct{}) []undirectedEdge {
	allowed := toSet(component)
	edges := []undirectedEdge{}

	for _, u := range component {
		for v := range adjacency[u] {
			if _, ok := allowed[v]; !ok {
				continue
			}
			if u < v {
				edges = append(edges, undirectedEdge{a: u, b: v})
			}
		}
	}

	sort.Slice(edges, func(i, j int) bool {
		if edges[i].a != edges[j].a {
			return edges[i].a < edges[j].a
		}
		return edges[i].b < edges[j].b
	})

	return edges
}

func connectedComponents(adjacency map[int]map[int]struct{}, allowed map[int]struct{}, removed map[undirectedEdge]struct{}) [][]int {
	nodes := []int{}
	if allowed == nil {
		for id := range adjacency {
			nodes = append(nodes, id)
		}
	} else {
		for id := range allowed {
			nodes = append(nodes, id)
		}
	}
	sort.Ints(nodes)

	visited := map[int]struct{}{}
	components := [][]int{}

	for _, start := range nodes {
		if _, ok := visited[start]; ok {
			continue
		}

		stack := []int{start}
		visited[start] = struct{}{}
		component := []int{}

		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			component = append(component, n)

			for m := range adjacency[n] {
				if allowed != nil {
					if _, ok := allowed[m]; !ok {
						continue
					}
				}

				edge := normalizeEdge(n, m)
				if removed != nil {
					if _, skip := removed[edge]; skip {
						continue
					}
				}

				if _, seen := visited[m]; seen {
					continue
				}
				visited[m] = struct{}{}
				stack = append(stack, m)
			}
		}

		sort.Ints(component)
		components = append(components, component)
	}

	sort.Slice(components, func(i, j int) bool {
		// Each component is non-empty and component node sets are disjoint,
		// so ordering by first ID is deterministic and sufficient.
		return components[i][0] < components[j][0]
	})

	return components
}

func forEachEdgeCombination(edges []undirectedEdge, k int, fn func([]undirectedEdge)) {
	if k <= 0 || k > len(edges) {
		return
	}

	combination := make([]undirectedEdge, 0, k)
	var walk func(start int)
	walk = func(start int) {
		if len(combination) == k {
			picked := append([]undirectedEdge{}, combination...)
			fn(picked)
			return
		}

		remainingNeeded := k - len(combination)
		for i := start; i <= len(edges)-remainingNeeded; i++ {
			combination = append(combination, edges[i])
			walk(i + 1)
			combination = combination[:len(combination)-1]
		}
	}

	walk(0)
}

func entriesForIDs(ids []int, idToEntry map[int]Entry) []Entry {
	sorted := append([]int{}, ids...)
	sort.Ints(sorted)

	group := make([]Entry, 0, len(sorted))
	for _, id := range sorted {
		group = append(group, idToEntry[id])
	}
	return group
}

func toSet(ids []int) map[int]struct{} {
	s := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		s[id] = struct{}{}
	}
	return s
}

func canonicalPartition(a []int, b []int) ([]int, []int) {
	left := append([]int{}, a...)
	right := append([]int{}, b...)
	sort.Ints(left)
	sort.Ints(right)

	leftKey := idsKey(left)
	rightKey := idsKey(right)
	if rightKey < leftKey {
		return right, left
	}
	return left, right
}

func partitionKey(a []int, b []int) string {
	left, right := canonicalPartition(a, b)
	return idsKey(left) + "|" + idsKey(right)
}

func idsKey(ids []int) string {
	if len(ids) == 0 {
		return ""
	}

	var builder strings.Builder
	for i, id := range ids {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(strconv.Itoa(id))
	}
	return builder.String()
}
