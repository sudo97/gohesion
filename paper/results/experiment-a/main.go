// Experiment A: open-source Svelte components, default parameters.
//
// Run from the repository root, after paper/results/setup.sh:
//
//	go run ./paper/results/experiment-a          # about 25 minutes on 8 cores
//	go run ./paper/results/experiment-a -quick   # about 8 minutes, same output
//	go run ./paper/results/experiment-a -tables  # only print tables from raw/
//
// Writes raw/a-<project>.json and prints the tables used in RESULTS.md.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"gohesion/languages/svelte"
	"gohesion/paper/results/lab"
)

const (
	maxCut     = 2
	minCluster = 3

	// Two Open WebUI components have more edges than this. Enumerating their edge
	// pairs with the CLI would take hours, so lab.PairSearch handles them.
	maxCLIEdges = 3000
)

var projects = []struct{ name, sub string }{
	{"immich", "web/src"},
	{"open-webui", "src"},
}

// isComponent keeps application components: no test helpers and no stories.
func isComponent(p string) bool {
	if !strings.HasSuffix(p, ".svelte") {
		return false
	}
	for _, dir := range strings.Split(path.Dir(p), "/") {
		switch dir {
		case "__test__", "__tests__", "__mocks__", "test", "tests", "stories":
			return false
		}
	}
	base := path.Base(p)
	return !strings.Contains(base, ".test.") && !strings.Contains(base, ".spec.") &&
		!strings.Contains(base, ".stories.") && base != "TestWrapper.svelte"
}

func main() {
	quick := flag.Bool("quick", false, "use lab.PairSearch instead of the CLI wherever it applies (same output)")
	tablesOnly := flag.Bool("tables", false, "print tables from raw/ without measuring")
	flag.Parse()
	if !*tablesOnly {
		measure(*quick)
	}
	printTables()
}

func measure(quick bool) {
	languageFrontend := svelte.NewFrontend()
	for _, p := range projects {
		files := lab.Files(p.name, p.sub, isComponent)
		modules := make([]lab.Module, len(files))
		var compared, viaPairSearch atomic.Int64
		start := time.Now()
		lab.Parallel(len(files), 8, func(i int) {
			began := time.Now()
			file := filepath.Join(lab.Src(p.name), files[i])
			raw, ok := lab.PairSearch(languageFrontend, file, minCluster)
			if ok && (quick || len(lab.Edges(lab.Entries(languageFrontend, file))) > maxCLIEdges) {
				viaPairSearch.Add(1)
			} else {
				fromCLI, err := lab.AnalyzeFile("svelte", file, maxCut, minCluster)
				lab.Check(err)
				if ok && !bytes.Equal(fromCLI, raw) {
					lab.Check(fmt.Errorf("%s: PairSearch differs from the CLI", file))
				}
				if ok {
					compared.Add(1)
				}
				raw = fromCLI
			}
			modules[i] = lab.Module{File: files[i], Raw: raw}
			modules[i].Decode()
			if d := time.Since(began); d > 5*time.Second {
				fmt.Fprintf(os.Stderr, "slow: %s %s n=%d\n", files[i], d.Round(time.Second), modules[i].N())
			}
		})
		fmt.Fprintf(os.Stderr, "%s: %d files in %s; %d CLI documents equal to PairSearch, %d taken from PairSearch only\n",
			p.name, len(files), time.Since(start).Round(time.Second), compared.Load(), viaPairSearch.Load())
		lab.WriteRun("a-"+p.name+".json", lab.Run{Project: p.name, Commit: lab.Commit(p.name),
			Language: "svelte", MaxCut: maxCut, MinCluster: minCluster, Modules: modules})
	}
}

func printTables() {
	var all []lab.Module
	names := []string{}
	perProject := [][]lab.Module{}
	clean := [][]lab.Module{}
	var allClean []lab.Module
	for _, p := range projects {
		modules := lab.ReadRun("a-" + p.name + ".json").Modules
		syntaxErrors, reactive := 0, 0
		var ok []lab.Module
		for _, m := range modules {
			bad, legacy := lab.HasSyntaxError("svelte", p.name, m.File), lab.HasReactiveStatement(p.name, m.File)
			if bad {
				syntaxErrors++
			}
			if legacy {
				reactive++
			}
			if !bad && !legacy {
				ok = append(ok, m)
			}
		}
		fmt.Printf("%s: %d of %d components have syntax the grammar cannot parse; %d use `$:` statements, which the frontend ignores.\n\n",
			p.name, syntaxErrors, len(modules), reactive)
		names = append(names, p.name)
		perProject = append(perProject, modules)
		clean = append(clean, ok)
		all = append(all, modules...)
		allClean = append(allClean, ok...)
	}
	names = append(names, "total")
	perProject = append(perProject, all)
	clean = append(clean, allClean)

	fmt.Print("All components\n\n")
	table(names, perProject)
	fmt.Print("\nOnly components without `$:` statements and without syntax errors\n\n")
	table(names, clean)
	lowest(perProject)
}

func table(names []string, perProject [][]lab.Module) {
	fmt.Printf("| Measure | %s |\n|---|%s\n", strings.Join(names, " | "), strings.Repeat("---|", len(names)))
	for _, r := range rows {
		fmt.Printf("| %s |", r.label)
		for _, ms := range perProject {
			fmt.Printf(" %s |", r.value(ms))
		}
		fmt.Println()
	}
}

func lowest(perProject [][]lab.Module) {
	fmt.Print("\n10 lowest normalizedCohesion (ties: more declarations first, then path)\n\n")
	fmt.Println("| # | Component | n | Islands | C | normalizedCohesion |\n|---|---|---|---|---|---|")
	type item struct {
		project string
		m       lab.Module
	}
	var tail []item
	for i, p := range projects {
		for _, m := range lab.Select(perProject[i], lab.Tail) {
			tail = append(tail, item{p.name, m})
		}
	}
	sort.SliceStable(tail, func(i, j int) bool {
		a, b := tail[i], tail[j]
		if lab.Norm(a.m) != lab.Norm(b.m) {
			return lab.Norm(a.m) < lab.Norm(b.m)
		}
		if a.m.N() != b.m.N() {
			return a.m.N() > b.m.N()
		}
		return a.project+a.m.File < b.project+b.m.File
	})
	for i, t := range tail[:min(10, len(tail))] {
		fmt.Printf("| %d | %s: `%s` | %d | %d | %.4f | %.4f |\n", i+1, t.project, t.m.File, t.m.N(), t.m.A.NumGroups, lab.C(t.m), lab.Norm(t.m))
	}
}

func count(ms []lab.Module, keeps ...func(lab.Module) bool) int { return len(filter(ms, keeps...)) }

func filter(ms []lab.Module, keeps ...func(lab.Module) bool) []lab.Module {
	for _, keep := range keeps {
		ms = lab.Select(ms, keep)
	}
	return ms
}

func atMost(n int) func(lab.Module) bool  { return func(m lab.Module) bool { return m.N() <= n } }
func atLeast(n int) func(lab.Module) bool { return func(m lab.Module) bool { return m.N() >= n } }
func normBelowHalf(m lab.Module) bool     { return lab.Norm(m) < 0.5 }
func noSeam(m lab.Module) bool            { return !lab.HasSeam(m) }
func twoEdgeSeam(m lab.Module) bool {
	for _, s := range m.Seams() {
		if s.CutSize == 2 {
			return true
		}
	}
	return false
}

var rows = []struct {
	label string
	value func([]lab.Module) string
}{
	{"components", func(ms []lab.Module) string { return fmt.Sprint(len(ms)) }},
	{"trivial, n = 0", func(ms []lab.Module) string { return fmt.Sprint(count(ms, atMost(0))) }},
	{"trivial, n = 1", func(ms []lab.Module) string { return fmt.Sprint(count(ms, atMost(1), atLeast(1))) }},
	{"non-trivial", func(ms []lab.Module) string { return fmt.Sprint(count(ms, lab.NonTrivial)) }},
	{"non-trivial with one island", func(ms []lab.Module) string {
		return lab.Share(count(ms, lab.NonTrivial, lab.Whole), count(ms, lab.NonTrivial))
	}},
	{"mean C (non-trivial)", func(ms []lab.Module) string { return lab.Mean(lab.Values(filter(ms, lab.NonTrivial), lab.C)) }},
	{"mean normalizedCohesion (non-trivial)", func(ms []lab.Module) string {
		return lab.Mean(lab.Values(filter(ms, lab.NonTrivial), lab.Norm))
	}},
	{"one island, 2–5 declarations", func(ms []lab.Module) string {
		s := filter(ms, lab.NonTrivial, atMost(5))
		return lab.Share(count(s, lab.Whole), len(s))
	}},
	{"one island, ≥15 declarations", func(ms []lab.Module) string {
		s := filter(ms, atLeast(15))
		return lab.Share(count(s, lab.Whole), len(s))
	}},
	{"tail (C < 1)", func(ms []lab.Module) string { return fmt.Sprint(count(ms, lab.Tail)) }},
	{"tail: median normalizedCohesion", func(ms []lab.Module) string { return lab.Median(lab.Values(filter(ms, lab.Tail), lab.Norm)) }},
	{"tail: normalizedCohesion < 0.5", func(ms []lab.Module) string { return fmt.Sprint(count(ms, lab.Tail, normBelowHalf)) }},
	{"tail: at least one isolated declaration", func(ms []lab.Module) string {
		return fmt.Sprint(count(ms, lab.Tail, func(m lab.Module) bool { return m.Isolated() > 0 }))
	}},
	{"tail: no pair of declarations used together", func(ms []lab.Module) string {
		return fmt.Sprint(count(ms, lab.Tail, func(m lab.Module) bool { return m.Isolated() == m.N() }))
	}},
	{"≥10 declarations", func(ms []lab.Module) string { return fmt.Sprint(count(ms, atLeast(10))) }},
	{"≥10 declarations: C < 1", func(ms []lab.Module) string { return fmt.Sprint(count(ms, atLeast(10), lab.Tail)) }},
	{"≥10 declarations: normalizedCohesion < 0.5", func(ms []lab.Module) string { return fmt.Sprint(count(ms, atLeast(10), normBelowHalf)) }},
	{"with a weak cut", func(ms []lab.Module) string { return fmt.Sprint(count(ms, lab.HasSeam)) }},
	{"weak cut: of those, C = 1", func(ms []lab.Module) string { return fmt.Sprint(count(ms, lab.HasSeam, lab.Whole)) }},
	{"weak cut: only single-edge cuts", func(ms []lab.Module) string {
		return fmt.Sprint(count(ms, lab.HasSeam) - count(ms, twoEdgeSeam))
	}},
	{"weak cut: at least one two-edge cut", func(ms []lab.Module) string { return fmt.Sprint(count(ms, twoEdgeSeam)) }},
	{"median n, components with a cut", func(ms []lab.Module) string { return lab.MedianCount(lab.Values(filter(ms, lab.HasSeam), lab.Size)) }},
	{"median n, C = 1 and no cut (non-trivial)", func(ms []lab.Module) string {
		return lab.MedianCount(lab.Values(filter(ms, lab.NonTrivial, lab.Whole, noSeam), lab.Size))
	}},
}
