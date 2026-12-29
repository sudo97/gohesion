package lab

import (
	"fmt"
	"strings"

	"gohesion/core"
)

// Scores summarises a graph with gohesion's own core functions.
type Scores struct {
	N, Islands int
	C          float64
	Normalized float64
	Trivial    bool
}

func (s Scores) String() string {
	norm := "trivial"
	if !s.Trivial {
		norm = fmt.Sprintf("%.4f", s.Normalized)
	}
	return fmt.Sprintf("%d | %d | %.4f | %s", s.N, s.Islands, s.C, norm)
}

func Score(entries []core.Entry) Scores {
	islands := core.GroupIslands(entries)
	norm, ok := islands.NormalizedCohesion()
	n := 0
	for _, island := range islands {
		n += len(island)
	}
	return Scores{N: n, Islands: len(islands), C: islands.Cohesion(), Normalized: norm, Trivial: !ok}
}

func IsImport(decl string) bool   { return strings.HasPrefix(decl, "import ") }
func IsExternal(decl string) bool { return strings.HasPrefix(decl, "external ") }

// Without removes the nodes whose label drop accepts, and every edge to them.
func Without(entries []core.Entry, drop func(decl string) bool) []core.Entry {
	dropped := map[int]bool{}
	for _, e := range entries {
		if drop(e.Decl) {
			dropped[e.Id] = true
		}
	}
	var kept []core.Entry
	for _, e := range entries {
		if dropped[e.Id] {
			continue
		}
		var deps []int
		for _, d := range e.Deps {
			if !dropped[d] {
				deps = append(deps, d)
			}
		}
		e.Deps = deps
		kept = append(kept, e)
	}
	return kept
}

// WithoutImports drops import nodes only.
func WithoutImports(entries []core.Entry) []core.Entry { return Without(entries, IsImport) }

// WithoutOutside drops import nodes and the Haskell frontend's "external" nodes,
// leaving only what the module itself declares.
func WithoutOutside(entries []core.Entry) []core.Entry {
	return Without(entries, func(d string) bool { return IsImport(d) || IsExternal(d) })
}
