package svelte

import (
	"fmt"
	"sort"
	"strings"

	"gohesion/core"
)

type entryBuildResult struct {
	entries              []core.Entry
	allNameToID          map[string]int
	instanceScriptNameID map[string]int
	nextID               int
}

func ParseEntries(src string) ([]core.Entry, error) {
	tree, code, err := parseSvelteTree(src)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	if root == nil {
		return nil, fmt.Errorf("parsed svelte tree has no root")
	}

	scriptBlocks := extractScriptBlocks(root, code)
	built, err := buildEntriesFromScriptBlocks(scriptBlocks)
	if err != nil {
		return nil, err
	}

	templateNodes, templateEdges := buildTemplateGraph(root, code, built.instanceScriptNameID, built.nextID)

	all := make([]core.Entry, 0, len(built.entries)+len(templateNodes))
	all = append(all, built.entries...)
	all = append(all, templateNodes...)
	applyTemplateEdges(all, templateEdges)
	return all, nil
}

// applyTemplateEdges merges the template's edges into the entries the script
// produced. Template hyperedges are symmetric, so both endpoints record the
// other.
func applyTemplateEdges(entries []core.Entry, edges map[int]map[int]struct{}) {
	if len(edges) == 0 {
		return
	}

	for i := range entries {
		added, ok := edges[entries[i].Id]
		if !ok {
			continue
		}
		entries[i].Deps = mergeDeps(entries[i].Deps, added)
	}
}

func mergeDeps(existing []int, added map[int]struct{}) []int {
	merged := map[int]struct{}{}
	for _, dep := range existing {
		merged[dep] = struct{}{}
	}
	for dep := range added {
		merged[dep] = struct{}{}
	}

	out := make([]int, 0, len(merged))
	for dep := range merged {
		out = append(out, dep)
	}
	sort.Ints(out)
	return out
}

func declarationName(decl string) string {
	parts := strings.Fields(strings.TrimSpace(decl))
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
