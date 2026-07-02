package svelte

import (
	"fmt"
	"sort"
	"strings"

	"ts-cohesion/core"
	"ts-cohesion/languages/typescript"
)

type scriptEntryBuilder struct {
	entries          []core.Entry
	allNameToID      map[string]int
	instanceNameToID map[string]int
	nextID           int
}

func buildEntriesFromScriptBlocks(blocks []scriptBlock) (entryBuildResult, error) {
	builder := newScriptEntryBuilder()
	for _, block := range blocks {
		if err := builder.addBlock(block); err != nil {
			return entryBuildResult{}, err
		}
	}
	return builder.result(), nil
}

func newScriptEntryBuilder() scriptEntryBuilder {
	return scriptEntryBuilder{
		entries:          make([]core.Entry, 0),
		allNameToID:      map[string]int{},
		instanceNameToID: map[string]int{},
		nextID:           1,
	}
}

func (b *scriptEntryBuilder) result() entryBuildResult {
	return entryBuildResult{
		entries:              b.entries,
		allNameToID:          b.allNameToID,
		instanceScriptNameID: b.instanceNameToID,
		nextID:               b.nextID,
	}
}

func (b *scriptEntryBuilder) addBlock(block scriptBlock) error {
	if strings.TrimSpace(block.source) == "" {
		return nil
	}

	parsed, err := parseScriptEntries(block)
	if err != nil {
		return err
	}

	adjusted, idMap := b.reassignEntries(parsed, block.lineOffset)
	remapAdjustedDeps(adjusted, parsed, idMap)

	blockNameToID := buildBlockNameToID(adjusted)
	hookEntries, err := extractOnMountHookEntries(block.source, block.lineOffset, blockNameToID, b.nextID)
	if err != nil {
		return fmt.Errorf("error extracting script hooks: %w", err)
	}
	b.nextID += len(hookEntries)

	allAdjusted := append(adjusted, hookEntries...)
	b.appendEntries(allAdjusted, !block.isModuleCtx)
	return nil
}

func parseScriptEntries(block scriptBlock) ([]core.Entry, error) {
	parsed, err := typescript.ParseEntries(block.source)
	if err != nil {
		return nil, fmt.Errorf("error parsing <script> block: %w", err)
	}
	return parsed, nil
}

func (b *scriptEntryBuilder) reassignEntries(parsed []core.Entry, lineOffset int) ([]core.Entry, map[int]int) {
	idMap := make(map[int]int, len(parsed))
	adjusted := make([]core.Entry, 0, len(parsed))

	for _, entry := range parsed {
		newID := b.nextID
		b.nextID++
		idMap[entry.Id] = newID

		adjusted = append(adjusted, core.Entry{
			Id:   newID,
			Decl: entry.Decl,
			Line: lineOffset + entry.Line,
			Col:  entry.Col,
		})
	}

	return adjusted, idMap
}

func remapAdjustedDeps(adjusted []core.Entry, parsed []core.Entry, idMap map[int]int) {
	for i := range adjusted {
		deps := remappedDeps(parsed[i].Deps, idMap)
		sort.Ints(deps)
		adjusted[i].Deps = deps
	}
}

func remappedDeps(original []int, idMap map[int]int) []int {
	deps := make([]int, 0, len(original))
	for _, depID := range original {
		mapped, ok := idMap[depID]
		if !ok {
			continue
		}
		deps = append(deps, mapped)
	}
	return deps
}

func buildBlockNameToID(entries []core.Entry) map[string]int {
	nameToID := map[string]int{}
	for _, entry := range entries {
		appendFirstNameID(nameToID, declarationName(entry.Decl), entry.Id)
	}
	return nameToID
}

func (b *scriptEntryBuilder) appendEntries(entries []core.Entry, trackAsInstance bool) {
	b.entries = append(b.entries, entries...)
	for _, entry := range entries {
		name := declarationName(entry.Decl)
		appendFirstNameID(b.allNameToID, name, entry.Id)
		if trackAsInstance {
			appendFirstNameID(b.instanceNameToID, name, entry.Id)
		}
	}
}

func appendFirstNameID(nameToID map[string]int, name string, id int) {
	if name == "" {
		return
	}
	if _, exists := nameToID[name]; exists {
		return
	}
	nameToID[name] = id
}
