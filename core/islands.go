package core

func GroupIslands(entries []Entry) Islands {
	if len(entries) == 0 {
		return [][]Entry{}
	}

	parent := make([]int, len(entries))
	rank := make([]int, len(entries))
	for i := range entries {
		parent[i] = i
	}

	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}

	union := func(a, b int) {
		rootA := find(a)
		rootB := find(b)
		if rootA == rootB {
			return
		}

		if rank[rootA] < rank[rootB] {
			parent[rootA] = rootB
			return
		}
		if rank[rootA] > rank[rootB] {
			parent[rootB] = rootA
			return
		}

		parent[rootB] = rootA
		rank[rootA]++
	}

	idToIndexes := map[int][]int{}
	for i, e := range entries {
		idToIndexes[e.Id] = append(idToIndexes[e.Id], i)
	}

	for i, e := range entries {
		for _, depID := range e.Deps {
			depIndexes, ok := idToIndexes[depID]
			if !ok {
				continue
			}
			for _, depIndex := range depIndexes {
				union(i, depIndex)
			}
		}
	}

	groups := [][]Entry{}
	rootToGroup := map[int]int{}

	for i, e := range entries {
		root := find(i)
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
