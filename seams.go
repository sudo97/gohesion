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

	minClusterSize = normalizedMinClusterSize(minClusterSize)
	idToEntry, adjacency := buildUndirectedGraph(entries)
	components := connectedComponents(adjacency, nil, nil)
	store := newSeamCandidateStore(idToEntry)

	for _, component := range components {
		store.collectFromComponent(component, adjacency, maxCutSize, minClusterSize)
	}

	return store.orderedCandidates()
}

func normalizedMinClusterSize(minClusterSize int) int {
	if minClusterSize <= 0 {
		return 1
	}
	return minClusterSize
}

type seamCandidateStore struct {
	idToEntry map[int]Entry
	byKey     map[string]Islands
	keys      []string
}

func newSeamCandidateStore(idToEntry map[int]Entry) seamCandidateStore {
	return seamCandidateStore{
		idToEntry: idToEntry,
		byKey:     map[string]Islands{},
		keys:      []string{},
	}
}

func (s *seamCandidateStore) collectFromComponent(component []int, adjacency map[int]map[int]struct{}, maxCutSize int, minClusterSize int) {
	if !componentCanSplit(component, minClusterSize) {
		return
	}

	edges := edgesInComponent(component, adjacency)
	if len(edges) == 0 {
		return
	}

	allowed := toSet(component)
	for cutSize := 1; cutSize <= minInt(maxCutSize, len(edges)); cutSize++ {
		s.collectCutSize(edges, cutSize, adjacency, allowed, minClusterSize)
	}
}

func componentCanSplit(component []int, minClusterSize int) bool {
	return len(component) >= 2*minClusterSize
}

func (s *seamCandidateStore) collectCutSize(edges []undirectedEdge, cutSize int, adjacency map[int]map[int]struct{}, allowed map[int]struct{}, minClusterSize int) {
	forEachEdgeCombination(edges, cutSize, func(cut []undirectedEdge) {
		s.evaluateCut(cut, adjacency, allowed, minClusterSize)
	})
}

func (s *seamCandidateStore) evaluateCut(cut []undirectedEdge, adjacency map[int]map[int]struct{}, allowed map[int]struct{}, minClusterSize int) {
	split := connectedComponents(adjacency, allowed, toEdgeSet(cut))
	if !validBinarySplit(split, minClusterSize) {
		return
	}

	left, right := canonicalPartition(split[0], split[1])
	s.addCandidate(left, right)
}

func validBinarySplit(split [][]int, minClusterSize int) bool {
	if len(split) != 2 {
		return false
	}
	if len(split[0]) < minClusterSize {
		return false
	}
	if len(split[1]) < minClusterSize {
		return false
	}
	return true
}

func toEdgeSet(cut []undirectedEdge) map[undirectedEdge]struct{} {
	removed := make(map[undirectedEdge]struct{}, len(cut))
	for _, edge := range cut {
		removed[edge] = struct{}{}
	}
	return removed
}

func (s *seamCandidateStore) addCandidate(left []int, right []int) {
	key := partitionKey(left, right)
	if _, exists := s.byKey[key]; exists {
		return
	}

	s.byKey[key] = Islands{
		entriesForIDs(left, s.idToEntry),
		entriesForIDs(right, s.idToEntry),
	}
	s.keys = append(s.keys, key)
}

func (s *seamCandidateStore) orderedCandidates() []Islands {
	sort.Strings(s.keys)
	result := make([]Islands, 0, len(s.keys))
	for _, key := range s.keys {
		result = append(result, s.byKey[key])
	}
	return result
}

func FindArticulationPoints(entries []Entry) []Entry {
	idToEntry, adjacency := buildUndirectedGraph(entries)
	finder := newArticulationFinder(adjacency)
	pointIDs := finder.find()
	return entriesForIDs(pointIDs, idToEntry)
}

type articulationFinder struct {
	adjacency     map[int]map[int]struct{}
	visited       map[int]bool
	discovery     map[int]int
	low           map[int]int
	parent        map[int]int
	articulation  map[int]bool
	discoveryTime int
}

func newArticulationFinder(adjacency map[int]map[int]struct{}) articulationFinder {
	return articulationFinder{
		adjacency:    adjacency,
		visited:      map[int]bool{},
		discovery:    map[int]int{},
		low:          map[int]int{},
		parent:       map[int]int{},
		articulation: map[int]bool{},
	}
}

func (f *articulationFinder) find() []int {
	for _, id := range sortedNodeIDs(f.adjacency) {
		if f.visited[id] {
			continue
		}
		f.dfs(id)
	}
	return sortedArticulationIDs(f.articulation)
}

func (f *articulationFinder) dfs(u int) {
	f.markDiscovered(u)
	children := 0

	for _, v := range sortedNodeIDs(f.adjacency[u]) {
		if f.visited[v] {
			f.handleBackEdge(u, v)
			continue
		}
		children = f.handleTreeEdge(u, v, children)
	}
}

func (f *articulationFinder) markDiscovered(u int) {
	f.discoveryTime++
	f.visited[u] = true
	f.discovery[u] = f.discoveryTime
	f.low[u] = f.discoveryTime
}

func (f *articulationFinder) handleTreeEdge(u int, v int, children int) int {
	f.parent[v] = u
	children++
	f.dfs(v)
	f.low[u] = minInt(f.low[u], f.low[v])
	f.updateArticulationState(u, v, children)
	return children
}

func (f *articulationFinder) updateArticulationState(u int, v int, children int) {
	if f.isRoot(u) {
		if children > 1 {
			f.articulation[u] = true
		}
		return
	}

	if f.low[v] >= f.discovery[u] {
		f.articulation[u] = true
	}
}

func (f *articulationFinder) isRoot(u int) bool {
	_, hasParent := f.parent[u]
	return !hasParent
}

func (f *articulationFinder) handleBackEdge(u int, v int) {
	if f.isParentEdge(u, v) {
		return
	}
	f.low[u] = minInt(f.low[u], f.discovery[v])
}

func (f *articulationFinder) isParentEdge(u int, v int) bool {
	parent, ok := f.parent[u]
	return ok && parent == v
}

func sortedArticulationIDs(points map[int]bool) []int {
	ids := make([]int, 0, len(points))
	for id := range points {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func sortedNodeIDs[T any](nodes map[int]T) []int {
	ids := make([]int, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func buildUndirectedGraph(entries []Entry) (map[int]Entry, map[int]map[int]struct{}) {
	idToEntry := map[int]Entry{}
	for _, e := range entries {
		if _, exists := idToEntry[e.Id]; exists {
			continue
		}
		idToEntry[e.Id] = e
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
			if !validGraphEdge(e.Id, dep, idToEntry) {
				continue
			}
			adjacency[e.Id][dep] = struct{}{}
			adjacency[dep][e.Id] = struct{}{}
		}
	}

	return idToEntry, adjacency
}

func validGraphEdge(from int, to int, idToEntry map[int]Entry) bool {
	if from == to {
		return false
	}
	_, exists := idToEntry[to]
	return exists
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
	nodes := connectedComponentNodes(adjacency, allowed)
	visited := map[int]struct{}{}
	components := [][]int{}

	for _, start := range nodes {
		if hasVisited(start, visited) {
			continue
		}
		component := walkComponent(start, adjacency, allowed, removed, visited)
		sort.Ints(component)
		components = append(components, component)
	}

	sort.Slice(components, func(i, j int) bool {
		return components[i][0] < components[j][0]
	})
	return components
}

func connectedComponentNodes(adjacency map[int]map[int]struct{}, allowed map[int]struct{}) []int {
	if allowed != nil {
		return sortedNodeIDs(allowed)
	}
	return sortedNodeIDs(adjacency)
}

func hasVisited(id int, visited map[int]struct{}) bool {
	_, seen := visited[id]
	return seen
}

func walkComponent(start int, adjacency map[int]map[int]struct{}, allowed map[int]struct{}, removed map[undirectedEdge]struct{}, visited map[int]struct{}) []int {
	stack := []int{start}
	visited[start] = struct{}{}
	component := []int{}

	for len(stack) > 0 {
		node := popNode(&stack)
		component = append(component, node)
		pushUnvisitedNeighbors(node, adjacency[node], allowed, removed, visited, &stack)
	}

	return component
}

func popNode(stack *[]int) int {
	last := len(*stack) - 1
	node := (*stack)[last]
	*stack = (*stack)[:last]
	return node
}

func pushUnvisitedNeighbors(node int, neighbors map[int]struct{}, allowed map[int]struct{}, removed map[undirectedEdge]struct{}, visited map[int]struct{}, stack *[]int) {
	for _, neighbor := range traversableNeighbors(node, neighbors, allowed, removed) {
		if hasVisited(neighbor, visited) {
			continue
		}
		visited[neighbor] = struct{}{}
		*stack = append(*stack, neighbor)
	}
}

func traversableNeighbors(node int, neighbors map[int]struct{}, allowed map[int]struct{}, removed map[undirectedEdge]struct{}) []int {
	ids := []int{}
	for neighbor := range neighbors {
		if !allowsNode(allowed, neighbor) {
			continue
		}
		if removedEdge(node, neighbor, removed) {
			continue
		}
		ids = append(ids, neighbor)
	}
	sort.Ints(ids)
	return ids
}

func allowsNode(allowed map[int]struct{}, node int) bool {
	if allowed == nil {
		return true
	}
	_, ok := allowed[node]
	return ok
}

func removedEdge(a int, b int, removed map[undirectedEdge]struct{}) bool {
	if removed == nil {
		return false
	}
	_, skip := removed[normalizeEdge(a, b)]
	return skip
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
