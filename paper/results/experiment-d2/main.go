// Experiment D2: a program with one entry point, merged into one file.
//
// Run from the repository root, after paper/results/setup.sh (needs node):
//
//	go run ./paper/results/experiment-d2
//
// merge.mjs describes the merge and the reachability analysis. Writes
// raw/d2-files.json (per-file CLI output), raw/d2-merged.json (CLI output for the
// merged file) and raw/d2-merge.json (the merge and what is reachable), and prints
// the comparison.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"gohesion/core"
	"gohesion/languages/typescript"
	"gohesion/paper/results/lab"
)

const (
	project    = "create-t3-app"
	sub        = "cli/src"
	maxCut     = 2
	minCluster = 3
)

type declaration struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Line      int    `json:"line"`
	File      string `json:"file"`
	Reachable bool   `json:"reachable"`
}

type mergeReport struct {
	Roots        []string      `json:"roots"`
	Declarations []declaration `json:"declarations"`
	Edges        [][2]string   `json:"edges"`
}

func main() {
	f := typescript.NewFrontend()
	work := filepath.Join(lab.Dir(), ".work")
	merged := filepath.Join(work, "merged", project+".ts")
	cmd := exec.Command("node", filepath.Join(lab.Dir(), "experiment-d2", "merge.mjs"),
		filepath.Join(work, "npm", "node_modules", "typescript"),
		filepath.Join(lab.Src(project), "cli", "tsconfig.json"), filepath.Join(lab.Src(project), sub), merged)
	cmd.Stderr = os.Stderr
	raw, err := cmd.Output()
	lab.Check(err)
	lab.Check(os.WriteFile(filepath.Join(lab.Dir(), "raw", "d2-merge.json"), raw, 0o644))
	var report mergeReport
	lab.Check(json.Unmarshal(raw, &report))

	files := lab.Files(project, sub, func(p string) bool {
		return strings.HasSuffix(p, ".ts") && !strings.HasSuffix(p, ".d.ts") && !strings.Contains(p, ".test.") && !strings.Contains(p, ".spec.")
	})
	modules := make([]lab.Module, len(files))
	var with, without []lab.Scores
	for i, file := range files {
		full := filepath.Join(lab.Src(project), file)
		modules[i] = analyze(file, full)
		entries := lab.Entries(f, full)
		with = append(with, lab.Score(entries))
		without = append(without, lab.Score(lab.WithoutImports(entries)))
	}
	m := analyze(project+".ts", merged)
	for name, ms := range map[string][]lab.Module{"d2-files.json": modules, "d2-merged.json": {m}} {
		lab.WriteRun(name, lab.Run{Project: project, Commit: lab.Commit(project), Language: "typescript",
			MaxCut: maxCut, MinCluster: minCluster, Modules: ms})
	}

	entries := lab.Entries(f, merged)
	fmt.Println("| Version | Files | Non-trivial | Total n | Mean C | Mean normalizedCohesion | Files with one island |\n|---|---|---|---|---|---|---|")
	perFile("with imports", with)
	perFile("without imports", without)
	fmt.Println("\n| Version | n | Islands | C | normalizedCohesion | Largest island | Weak cuts, 1 edge | Weak cuts, 2 edges |\n|---|---|---|---|---|---|---|---|")
	mergedRow("with imports", entries)
	mergedRow("without imports", lab.WithoutImports(entries))
	checkCuts(entries, m)

	fmt.Printf("\nEntry point: %s\n", strings.Join(report.Roots, "; "))
	reachability(entries, report)
	for _, s := range m.Seams() {
		var edges []string
		for _, e := range s.CutEdges {
			edges = append(edges, "`"+e.FromDecl+"` -> `"+e.ToDecl+"`")
		}
		fmt.Printf("- cut %d/%d: %s\n", s.LeftSize, s.RightSize, strings.Join(edges, ", "))
	}
}

func analyze(name, path string) lab.Module {
	raw, err := lab.AnalyzeFile("typescript", path, maxCut, minCluster)
	lab.Check(err)
	m := lab.Module{File: name, Raw: raw}
	m.Decode()
	return m
}

func perFile(label string, scores []lab.Scores) {
	var c, norm []float64
	n, whole := 0, 0
	for _, s := range scores {
		n += s.N
		if s.Trivial {
			continue
		}
		c = append(c, s.C)
		norm = append(norm, s.Normalized)
		if s.Islands == 1 {
			whole++
		}
	}
	fmt.Printf("| per file, %s | %d | %d | %d | %s | %s | %d |\n", label, len(scores), len(c), n, lab.Mean(c), lab.Mean(norm), whole)
}

// cuts counts the one-edge and two-edge weak cuts with lab.PairSeams.
func cuts(entries []core.Entry) (one, two int) {
	for _, island := range core.GroupIslands(entries) {
		_, _, sizes := lab.PairSeams(entries, island, minCluster)
		for _, size := range sizes {
			if size == 1 {
				one++
			} else {
				two++
			}
		}
	}
	return one, two
}

func mergedRow(label string, entries []core.Entry) {
	one, two := cuts(entries)
	fmt.Printf("| merged, %s | %s | %d | %d | %d |\n", label, lab.Score(entries), len(largest(entries)), one, two)
}

func checkCuts(entries []core.Entry, m lab.Module) {
	one, two := cuts(entries)
	if one+two != len(m.Seams()) {
		lab.Check(fmt.Errorf("PairSeams finds %d cuts, the CLI %d", one+two, len(m.Seams())))
	}
}

func largest(entries []core.Entry) []core.Entry {
	var out []core.Entry
	for _, island := range core.GroupIslands(entries) {
		if len(island) > len(out) {
			out = island
		}
	}
	return out
}

func name(e core.Entry) string { return strings.Fields(e.Decl)[1] }

// reachability compares gohesion's islands with what the checker says the entry
// point reaches.
func reachability(entries []core.Entry, report mergeReport) {
	byName := map[string]declaration{}
	reachable, imports := 0, 0
	for _, d := range report.Declarations {
		byName[d.Name] = d
		if d.Reachable {
			reachable++
		}
		if d.Kind == "import" {
			imports++
		}
	}
	fmt.Printf("Checker: %d top-level declarations, of which %d package imports; %d reachable, %d not.\n",
		len(byName), imports, reachable, len(byName)-reachable)

	nodes := map[string]bool{}
	for _, e := range entries {
		nodes[name(e)] = true
		if _, ok := byName[name(e)]; !ok {
			fmt.Printf("Only in gohesion: %s (line %d)\n", e.Decl, e.Line)
		}
	}
	for _, d := range report.Declarations {
		if !nodes[d.Name] {
			fmt.Printf("Only in the checker: %s %s (line %d)\n", d.Kind, d.Name, d.Line)
		}
	}
	compareEdges(entries, report)

	for _, v := range []struct {
		label   string
		entries []core.Entry
	}{{"with imports", entries}, {"without imports", lab.WithoutImports(entries)}} {
		main := map[int]bool{}
		for _, e := range largest(v.entries) {
			main[e.Id] = true
		}
		fmt.Printf("\nIslands other than the largest, %s:\n\n", v.label)
		none := true
		for _, island := range core.GroupIslands(v.entries) {
			if main[island[0].Id] {
				continue
			}
			none = false
			var labels []string
			for _, e := range island {
				state := "dead"
				if byName[name(e)].Reachable {
					state = "reachable"
				}
				labels = append(labels, fmt.Sprintf("`%s` (%s, %s)", e.Decl, byName[name(e)].File, state))
			}
			fmt.Println("- " + strings.Join(labels, ", "))
		}
		if none {
			fmt.Println("none")
		}
	}
	fmt.Println()
}

func compareEdges(entries []core.Entry, report mergeReport) {
	key := func(a, b string) string {
		if a > b {
			a, b = b, a
		}
		return a + " – " + b
	}
	names := map[int]string{}
	for _, e := range entries {
		names[e.Id] = name(e)
	}
	ours, theirs := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		for _, d := range e.Deps {
			ours[key(names[e.Id], names[d])] = true
		}
	}
	for _, e := range report.Edges {
		theirs[key(e[0], e[1])] = true
	}
	fmt.Printf("Undirected edges: %d in gohesion, %d by the checker.\n", len(ours), len(theirs))
	fmt.Printf("Only in gohesion: %s.\nOnly by the checker: %s.\n", missing(ours, theirs), missing(theirs, ours))
}

func missing(from, in map[string]bool) string {
	var out []string
	for k := range from {
		if !in[k] {
			out = append(out, "`"+k+"`")
		}
	}
	if len(out) == 0 {
		return "none"
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}
