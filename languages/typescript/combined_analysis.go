package typescript

import (
	"strings"

	"gohesion/core"
	"gohesion/frontend"
)

// analyzeModuleFiles parses every file in a module into one combined graph.
//
// For a single-file module it is exactly ParseEntries. For a multi-file module
// (as produced by barrel mode) it parses each file independently, offsets the
// per-file entry IDs so they stay unique, and then adds cross-file edges: an
// import binding in one file is linked to a top-level declaration of the same
// name in a sibling file. That is a name-based heuristic (no module-specifier
// resolution yet), so intra-module imports become real edges while an import
// whose name is not declared by any sibling stays a leaf.
func analyzeModuleFiles(files []frontend.SourceFile) ([]core.Entry, error) {
	if len(files) <= 1 {
		src := ""
		if len(files) == 1 {
			src = files[0].Src
		}
		return ParseEntries(src)
	}

	var all []core.Entry
	idToIndex := map[int]int{}
	declsByName := map[string][]crossRef{}
	var imports []crossRef

	idOffset := 0
	for fileIdx, file := range files {
		entries, err := ParseEntries(file.Src)
		if err != nil {
			return nil, err
		}

		maxLocalID := 0
		for _, e := range entries {
			if e.Id > maxLocalID {
				maxLocalID = e.Id
			}
		}

		for i := range entries {
			entries[i].Id += idOffset
			for j := range entries[i].Deps {
				entries[i].Deps[j] += idOffset
			}

			idToIndex[entries[i].Id] = len(all)
			all = append(all, entries[i])

			kind, name := splitDecl(entries[i].Decl)
			if name == "" {
				continue
			}
			ref := crossRef{id: entries[i].Id, fileIdx: fileIdx}
			if kind == "import" {
				ref.name = name
				imports = append(imports, ref)
			} else {
				declsByName[name] = append(declsByName[name], ref)
			}
		}

		idOffset += maxLocalID
	}

	for _, imp := range imports {
		for _, decl := range declsByName[imp.name] {
			if decl.fileIdx == imp.fileIdx {
				continue
			}
			addUndirectedDep(all, idToIndex, imp.id, decl.id)
		}
	}

	return all, nil
}

type crossRef struct {
	id      int
	fileIdx int
	name    string
}

// splitDecl splits a display label ("const foo", "import Bar", "class Baz")
// into its kind and the declared/imported name.
func splitDecl(decl string) (kind string, name string) {
	idx := strings.IndexByte(decl, ' ')
	if idx < 0 {
		return decl, ""
	}
	return decl[:idx], strings.TrimSpace(decl[idx+1:])
}

func addUndirectedDep(entries []core.Entry, idToIndex map[int]int, from int, to int) {
	idx, ok := idToIndex[from]
	if !ok {
		return
	}
	for _, dep := range entries[idx].Deps {
		if dep == to {
			return
		}
	}
	entries[idx].Deps = append(entries[idx].Deps, to)
}
