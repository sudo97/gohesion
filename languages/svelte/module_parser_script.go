package svelte

import (
	"fmt"
	"sort"
	"strings"

	"gohesion/core"
	"gohesion/languages/typescript"
)

type scriptEntryBuilder struct {
	entries          []core.Entry
	allNameToID      map[string]int
	instanceNameToID map[string]int
	moduleNames      map[string]struct{}
	nextID           int
}

func buildEntriesFromScriptBlocks(blocks []scriptBlock) (entryBuildResult, error) {
	builder := newScriptEntryBuilder()
	moduleNames, err := moduleScriptNames(blocks)
	if err != nil {
		return entryBuildResult{}, err
	}
	builder.moduleNames = moduleNames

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

	parsed, err := parseScriptEntries(block, b.moduleNames)
	if err != nil {
		return err
	}

	adjusted, idMap := b.reassignEntries(parsed, block.lineOffset)
	remapAdjustedDeps(adjusted, parsed, idMap)

	b.appendEntries(dropNonRuntimeEntries(adjusted), !block.isModuleCtx)
	return nil
}

// nonRuntimeDeclPrefixes are the declarations a component's cohesion graph
// leaves out.
//
// An import is not something the component owns, and a component that pulls in
// child components would otherwise carry one isolated node per import. Dropping
// imports loses no connection: a statement such as `api.login(email, password)`
// is a clique, so `email` and `password` are joined directly rather than through
// `api`.
//
// A type says nothing about runtime coupling, and a shared annotation is a hub
// that fakes cohesion. `let { search, clockNow }: Props = $props()` would join
// two unrelated props through `Props`, which is the very edge that destructuring
// props is defined not to create.
var nonRuntimeDeclPrefixes = []string{"import ", "type ", "interface ", "enum "}

func dropNonRuntimeEntries(entries []core.Entry) []core.Entry {
	dropped := map[int]struct{}{}
	kept := make([]core.Entry, 0, len(entries))
	for _, entry := range entries {
		if hasAnyDeclPrefix(entry.Decl, nonRuntimeDeclPrefixes) {
			dropped[entry.Id] = struct{}{}
			continue
		}
		kept = append(kept, entry)
	}

	if len(dropped) == 0 {
		return kept
	}

	for i := range kept {
		deps := make([]int, 0, len(kept[i].Deps))
		for _, dep := range kept[i].Deps {
			if _, isDropped := dropped[dep]; isDropped {
				continue
			}
			deps = append(deps, dep)
		}
		kept[i].Deps = deps
	}
	return kept
}

func hasAnyDeclPrefix(decl string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(decl, prefix) {
			return true
		}
	}
	return false
}

// parseScriptEntries returns the declarations of one script block. Only the
// instance script is reactive, so `$:` in a module script stays a plain label.
func parseScriptEntries(block scriptBlock, moduleNames map[string]struct{}) ([]core.Entry, error) {
	if block.isModuleCtx {
		return parseTypeScript(block.source)
	}

	rewritten, err := rewriteReactiveStatements(block.source, moduleNames)
	if err != nil {
		return nil, err
	}
	parsed, err := parseTypeScript(rewritten.source)
	if err != nil {
		return nil, err
	}
	return rewritten.restore(parsed), nil
}

func parseTypeScript(source string) ([]core.Entry, error) {
	parsed, err := typescript.ParseEntries(source)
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
