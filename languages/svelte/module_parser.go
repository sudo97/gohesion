package svelte

import (
	"fmt"
	"strings"

	"ts-cohesion/core"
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

	templateEntries := extractTemplateEntries(root, code, built.instanceScriptNameID, built.nextID)
	all := make([]core.Entry, 0, len(built.entries)+len(templateEntries))
	all = append(all, built.entries...)
	all = append(all, templateEntries...)
	return all, nil
}

func declarationName(decl string) string {
	parts := strings.Fields(strings.TrimSpace(decl))
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
