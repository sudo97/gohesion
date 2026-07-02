package svelte

import (
	"fmt"
	"sort"

	"ts-cohesion/core"
	"ts-cohesion/frontend"
	"ts-cohesion/languages/typescript"
)

func AnalyzeUnitsFromString(src string, opts frontend.AnalysisOptions) ([]frontend.UnitAnalysis, error) {
	tree, code, err := parseSvelteTree(src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed svelte tree has no root")
	}

	blocks := extractScriptBlocks(root, code)
	units := make([]frontend.UnitAnalysis, 0)

	for _, block := range blocks {
		if block.source == "" {
			continue
		}

		classes, err := typescript.AnalyzeClassesFromString(block.source, opts.MaxCutSize, opts.MinClusterSize)
		if err != nil {
			return nil, fmt.Errorf("error analyzing classes in <script> block: %w", err)
		}

		for _, class := range classes {
			entries := adjustClassMemberLines(class.Members, block.lineOffset)
			islands := core.GroupIslands(entries)
			seams := make([]core.Islands, 0)
			for _, island := range islands {
				seams = append(seams, core.FindEdgeSeams(island, opts.MaxCutSize, opts.MinClusterSize)...)
			}

			units = append(units, frontend.UnitAnalysis{
				Kind:    frontend.UnitKindClass,
				Name:    class.ClassName,
				Entries: entries,
				Islands: islands,
				Seams:   seams,
			})
		}
	}

	sort.SliceStable(units, func(i, j int) bool {
		if units[i].Name != units[j].Name {
			return units[i].Name < units[j].Name
		}
		return len(units[i].Entries) < len(units[j].Entries)
	})

	return units, nil
}

func adjustClassMemberLines(entries []core.Entry, lineOffset int) []core.Entry {
	adjusted := make([]core.Entry, 0, len(entries))
	for _, entry := range entries {
		clonedDeps := append([]int(nil), entry.Deps...)
		adjusted = append(adjusted, core.Entry{
			Id:   entry.Id,
			Decl: entry.Decl,
			Line: lineOffset + entry.Line,
			Col:  entry.Col,
			Deps: clonedDeps,
		})
	}
	return adjusted
}
