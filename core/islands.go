package core

type disjointSetUnion struct {
	parent []int
	rank   []int
}

func (g *disjointSetUnion) findRoot(x int) int {
	if g.parent[x] != x {
		g.parent[x] = g.findRoot(g.parent[x])
	}
	return g.parent[x]
}

func (g *disjointSetUnion) union(a, b int) {
	rootA := g.findRoot(a)
	rootB := g.findRoot(b)
	if rootA == rootB {
		return
	}

	if g.rank[rootA] < g.rank[rootB] {
		g.parent[rootA] = rootB
		return
	}

	if g.rank[rootA] > g.rank[rootB] {
		g.parent[rootB] = rootA
		return
	}

	g.parent[rootB] = rootA
	g.rank[rootA]++
}

func (g *disjointSetUnion) unionDependencies(entryIndex int, depIDs []int, idToIndexes map[int][]int) {
	for _, depID := range depIDs {
		depIndexes, ok := idToIndexes[depID]
		if !ok {
			continue
		}
		for _, depIndex := range depIndexes {
			g.union(entryIndex, depIndex)
		}
	}
}

func newIslandGrouper(capacity int) *disjointSetUnion {
	grouper := disjointSetUnion{parent: make([]int, capacity), rank: make([]int, capacity)}

	for i := range capacity {
		grouper.parent[i] = i
	}

	return &grouper
}

func indexEntriesByID(entries []Entry) map[int][]int {
	idToIndexes := make(map[int][]int, len(entries))
	for i, e := range entries {
		idToIndexes[e.Id] = append(idToIndexes[e.Id], i)
	}
	return idToIndexes
}

func (grouper *disjointSetUnion) unionEntryDependencies(entries []Entry, idToIndexes map[int][]int) {
	for i, e := range entries {
		grouper.unionDependencies(i, e.Deps, idToIndexes)
	}
}

func (grouper *disjointSetUnion) collectGroups(entries []Entry) Islands {
	grouper.unionEntryDependencies(entries, indexEntriesByID(entries))

	groups := make([][]Entry, 0)
	rootToGroup := make(map[int]int, len(entries))

	for i, e := range entries {
		root := grouper.findRoot(i)
		groupIndex, ok := rootToGroup[root]
		if !ok {
			groupIndex = len(groups)
			rootToGroup[root] = groupIndex
			groups = append(groups, []Entry{})
		}
		groups[groupIndex] = append(groups[groupIndex], e)
	}

	return groups
}

func GroupIslands(entries []Entry) Islands {
	if len(entries) == 0 {
		return Islands{}
	}

	return newIslandGrouper(len(entries)).collectGroups(entries)
}
