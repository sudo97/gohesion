// Experiment D: zod's packages/zod/src/v4/core as separate files and as one file.
//
// Run from the repository root, after paper/results/setup.sh (needs node):
//
//	go run ./paper/results/experiment-d
//
// merge.mjs describes the merge. Writes raw/d-files.json (per-file CLI output),
// raw/d-merged.json (CLI output for the merged file) and raw/d-merge.json (what
// the merge did), and prints the comparison.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gohesion/core"
	"gohesion/languages/typescript"
	"gohesion/paper/results/lab"
)

const sub = "packages/zod/src/v4/core"

func main() {
	f := typescript.NewFrontend()
	work := filepath.Join(lab.Dir(), ".work")
	merged := filepath.Join(work, "merged", "zod-v4-core.ts")
	cmd := exec.Command("node", filepath.Join(lab.Dir(), "experiment-d", "merge.mjs"),
		filepath.Join(work, "npm", "node_modules", "typescript"), filepath.Join(lab.Src("zod"), sub), merged)
	cmd.Stderr = os.Stderr
	report, err := cmd.Output()
	lab.Check(err)
	lab.Check(os.WriteFile(filepath.Join(lab.Dir(), "raw", "d-merge.json"), report, 0o644))

	// max-cut 1: some of these files are too large for quick two-edge runs.
	files := lab.Files("zod", sub, func(p string) bool { return path.Dir(p) == sub && strings.HasSuffix(p, ".ts") })
	modules := make([]lab.Module, len(files))
	perFile := map[string][]lab.Scores{}
	for i, file := range files {
		full := filepath.Join(lab.Src("zod"), file)
		raw, err := lab.AnalyzeFile("typescript", full, 1, 3)
		lab.Check(err)
		modules[i] = lab.Module{File: file, Raw: raw}
		entries := lab.Entries(f, full)
		perFile["with"] = append(perFile["with"], lab.Score(entries))
		perFile["without"] = append(perFile["without"], lab.Score(lab.WithoutImports(entries)))
	}
	lab.WriteRun("d-files.json", lab.Run{Project: "zod", Commit: lab.Commit("zod"), Language: "typescript", MaxCut: 1, MinCluster: 3, Modules: modules})

	start := time.Now()
	raw, err := lab.AnalyzeFile("typescript", merged, 1, 3)
	lab.Check(err)
	fmt.Fprintf(os.Stderr, "merged file, -max-cut 1: %s\n", time.Since(start).Round(time.Millisecond))
	m := lab.Module{File: "zod-v4-core.ts", Raw: raw}
	m.Decode()
	lab.WriteRun("d-merged.json", lab.Run{Project: "zod", Commit: lab.Commit("zod"), Language: "typescript", MaxCut: 1, MinCluster: 3, Modules: []lab.Module{m}})

	entries := lab.Entries(f, merged)
	islands := core.GroupIslands(entries)
	one, two := 0, 0
	for _, island := range islands {
		_, _, cuts := lab.PairSeams(entries, island, 3)
		for _, c := range cuts {
			if c == 1 {
				one++
			} else {
				two++
			}
		}
	}
	if one != len(m.Seams()) {
		lab.Check(fmt.Errorf("PairSeams finds %d single-edge cuts, the CLI %d", one, len(m.Seams())))
	}

	fmt.Println("| Version | Files | Non-trivial | Total n | Mean C | Mean normalizedCohesion | Files with one island |\n|---|---|---|---|---|---|---|")
	for _, kind := range []string{"with", "without"} {
		var c, norm []float64
		n, whole := 0, 0
		for _, s := range perFile[kind] {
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
		fmt.Printf("| per file, %s imports | %d | %d | %d | %s | %s | %d |\n", kind, len(files), len(c), n, lab.Mean(c), lab.Mean(norm), whole)
	}
	fmt.Println("\n| Version | n | Islands | C | normalizedCohesion |\n|---|---|---|---|---|")
	fmt.Printf("| merged | %s |\n", lab.Score(entries))
	sizes := map[int]int{}
	largest := 0
	for _, island := range islands {
		sizes[len(island)]++
		largest = max(largest, len(island))
	}
	fmt.Printf("\nEdges: %d. Largest island: %d. Islands of one declaration: %d.\n", len(lab.Edges(entries)), largest, sizes[1])
	fmt.Printf("Weak cuts in the merged file: %d single-edge (CLI, -max-cut 1); %d two-edge (lab.PairSeams).\n\n", one, two)

	fmt.Println("| File | n with imports | Islands | C | normalizedCohesion | n without imports | Islands | C | normalizedCohesion |\n|---|---|---|---|---|---|---|---|---|")
	for i, file := range files {
		fmt.Printf("| %s | %s | %s |\n", path.Base(file), perFile["with"][i], perFile["without"][i])
	}
}
