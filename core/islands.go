package core

func GroupIslands(entries []Entry) Islands {
	if len(entries) == 0 {
		return Islands{}
	}

	idToEntry, adjacency := buildUndirectedGraph(entries)
	components := connectedComponents(adjacency, nil, nil)
	return islandsFromComponents(components, idToEntry)
}

func islandsFromComponents(components [][]int, idToEntry map[int]Entry) Islands {
	groups := make(Islands, 0, len(components))
	for _, component := range components {
		groups = append(groups, entriesForIDs(component, idToEntry))
	}
	return groups
}
