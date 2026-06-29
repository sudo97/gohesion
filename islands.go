package main

type Entry struct {
	Id   int
	Decl string
	Line int
	Col  int
	Deps []int
}

type Islands [][]Entry

// Cohesion returns the probability that two randomly picked entries
// belong to the same island.
//
// Formula: sum((size(island)/size(total))^2)
//
// Properties:
//   - 1.0 when all entries are in one island
//   - lower values when entries are spread across many similarly-sized islands
//   - for the same number of islands, larger islands increase cohesion
func (islands Islands) Cohesion() float64 {
	total := 0
	for _, group := range islands {
		total += len(group)
	}

	if total == 0 {
		return 1
	}

	cohesion := 0.0
	for _, group := range islands {
		p := float64(len(group)) / float64(total)
		cohesion += p * p
	}

	return cohesion
}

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

func (e1 *Entry) Equal(e2 *Entry) bool {
	if e1.Id != e2.Id || e1.Col != e2.Col || e1.Decl != e2.Decl || e1.Line != e2.Line {
		return false
	}
	if len(e1.Deps) != len(e2.Deps) {
		return false
	}

	for i, d := range e1.Deps {
		if d != e2.Deps[i] {
			return false
		}
	}

	return true
}
