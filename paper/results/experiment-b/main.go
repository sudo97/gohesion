// Experiment B: seven open-source libraries, imports counted.
//
// Run from the repository root, after paper/results/setup.sh:
//
//	go run ./paper/results/experiment-b          # measure, then print tables
//	go run ./paper/results/experiment-b -tables  # only print tables from raw/
//
// Takes about 11 minutes, because two projects run into the limit. Each project is one directory-mode CLI run with -max-cut 2, stopped after 10
// minutes and then repeated with -max-cut 1. Writes raw/b-<project>.json and
// raw/b-timings.json; only the timings vary between runs.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gohesion/frontend"
	"gohesion/languages/haskell"
	"gohesion/languages/typescript"
	"gohesion/paper/results/lab"
)

const (
	limit      = 10 * time.Minute
	minCluster = 3
)

type project struct{ name, sub, language string }

var projects = []project{
	{"xmonad", "src", "haskell"},
	{"aeson", "src", "haskell"},
	{"megaparsec", "Text", "haskell"},
	{"shellcheck", "src", "haskell"},
	{"zod", "packages/zod/src", "typescript"},
	{"rxjs", "packages/rxjs/src", "typescript"},
	{"typeorm", "packages/typeorm/src", "typescript"},
}

func (p project) isLibrarySource(f string) bool {
	if p.language == "haskell" {
		return strings.HasSuffix(f, ".hs") || strings.HasSuffix(f, ".lhs")
	}
	if !strings.HasSuffix(f, ".ts") && !strings.HasSuffix(f, ".tsx") && !strings.HasSuffix(f, ".mts") && !strings.HasSuffix(f, ".cts") {
		return false
	}
	for _, dir := range strings.Split(path.Dir(f), "/") {
		if dir == "tests" || dir == "__tests__" || dir == "benchmarks" {
			return false
		}
	}
	base := path.Base(f)
	return !strings.Contains(base, ".d.") && !strings.Contains(base, ".test.") && !strings.Contains(base, ".spec.")
}

type attempt struct {
	MaxCut    int     `json:"maxCut"`
	Finished  bool    `json:"finished"`
	Seconds   float64 `json:"seconds"`
	StoppedIn string  `json:"stoppedIn,omitempty"` // module being analysed at the limit
}

func main() {
	tablesOnly := flag.Bool("tables", false, "print tables from raw/ without measuring")
	flag.Parse()
	if !*tablesOnly {
		measure()
	}
	printTable()
	printClaims()
}

func measure() {
	attempts := make([][]attempt, len(projects))
	// Four at a time: each run is single-threaded, so runs do not share a core.
	lab.Parallel(len(projects), 4, func(i int) {
		p := projects[i]
		stage := stageFiles(p)
		for _, maxCut := range []int{2, 1} {
			modules, a := analyze(p, stage, maxCut)
			attempts[i] = append(attempts[i], a)
			fmt.Fprintf(os.Stderr, "%s -max-cut %d: finished=%t %.1fs %s\n", p.name, maxCut, a.Finished, a.Seconds, a.StoppedIn)
			if a.Finished {
				lab.WriteRun("b-"+p.name+".json", lab.Run{Project: p.name, Commit: lab.Commit(p.name),
					Language: p.language, MaxCut: maxCut, MinCluster: minCluster, Modules: modules})
				return
			}
		}
		lab.Check(fmt.Errorf("%s did not finish with -max-cut 1", p.name))
	})
	timings := map[string][]attempt{}
	for i, p := range projects {
		timings[p.name] = attempts[i]
	}
	data, err := json.MarshalIndent(timings, "", "  ")
	lab.Check(err)
	lab.Check(os.WriteFile(filepath.Join(lab.Dir(), "raw", "b-timings.json"), append(data, '\n'), 0o644))
}

// stageFiles copies the library sources into a clean tree, so that directory
// mode sees exactly the selected files.
func stageFiles(p project) string {
	stage := filepath.Join(lab.Dir(), ".work", "stage", p.name)
	lab.Check(os.RemoveAll(stage))
	for _, f := range lab.Files(p.name, p.sub, p.isLibrarySource) {
		data, err := os.ReadFile(filepath.Join(lab.Src(p.name), f))
		lab.Check(err)
		target := filepath.Join(stage, f)
		lab.Check(os.MkdirAll(filepath.Dir(target), 0o755))
		lab.Check(os.WriteFile(target, data, 0o644))
	}
	return stage
}

func analyze(p project, stage string, maxCut int) ([]lab.Module, attempt) {
	report := filepath.Join(lab.Dir(), ".work", fmt.Sprintf("b-%s-cut%d.txt", p.name, maxCut))
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, lab.Binary(), "-language", p.language,
		"-max-cut", fmt.Sprint(maxCut), "-min-cluster", fmt.Sprint(minCluster), "-report-out", report, stage)
	start := time.Now()
	out, err := cmd.CombinedOutput()
	a := attempt{MaxCut: maxCut, Finished: err == nil, Seconds: float64(time.Since(start).Milliseconds()) / 1000}
	if err != nil && ctx.Err() == nil {
		lab.Check(fmt.Errorf("%s: %w: %s", p.name, err, out))
	}
	data, err := os.ReadFile(report)
	lab.Check(err)
	if !a.Finished {
		sections := strings.Split(string(data), "\nFILE: ")
		last, _, _ := strings.Cut(sections[len(sections)-1], "\n")
		a.StoppedIn = strings.TrimPrefix(last, stage+string(filepath.Separator))
		return nil, a
	}
	return parseReport(data, stage), a
}

// parseReport splits the directory report into its per-module JSON documents.
func parseReport(data []byte, stage string) []lab.Module {
	rule := []byte(strings.Repeat("=", 80) + "\n")
	var modules []lab.Module
	parts := bytes.Split(data, rule)
	for i := 1; i+1 < len(parts); i += 2 {
		file := strings.TrimSuffix(strings.TrimPrefix(string(parts[i]), "FILE: "), "\n")
		var raw json.RawMessage
		if err := json.NewDecoder(bytes.NewReader(parts[i+1])).Decode(&raw); err != nil && err != io.EOF {
			lab.Check(fmt.Errorf("%s: %w", file, err))
		}
		m := lab.Module{File: filepath.ToSlash(strings.TrimPrefix(file, stage+string(filepath.Separator))), Raw: lab.Compact(raw)}
		m.Decode()
		modules = append(modules, m)
	}
	return modules
}

func printTable() {
	data, err := os.ReadFile(filepath.Join(lab.Dir(), "raw", "b-timings.json"))
	lab.Check(err)
	var timings map[string][]attempt
	lab.Check(json.Unmarshal(data, &timings))

	fmt.Println("| Project | Modules | Trivial | C = 1 (non-trivial) | Mean C | Mean normalizedCohesion | Median n | With a weak cut | -max-cut | Run time |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|")
	groups := map[string][]lab.Module{}
	for _, p := range projects {
		run := lab.ReadRun("b-" + p.name + ".json")
		var times []string
		for _, a := range timings[p.name] {
			if a.Finished {
				times = append(times, fmt.Sprintf("%.1f s", a.Seconds))
			} else {
				times = append(times, fmt.Sprintf("-max-cut 2 stopped at 10 min in `%s`", path.Base(a.StoppedIn)))
			}
		}
		row(p.name, run.Modules, fmt.Sprint(run.MaxCut), strings.Join(times, "; "))
		groups[p.language] = append(groups[p.language], run.Modules...)
	}
	row("**Haskell**", groups["haskell"], "", "")
	row("**TypeScript**", groups["typescript"], "", "")
}

func row(name string, ms []lab.Module, maxCut, times string) {
	nt := lab.Select(ms, lab.NonTrivial)
	fmt.Printf("| %s | %d | %d | %s | %s | %s | %s | %d | %s | %s |\n", name, len(ms), len(ms)-len(nt),
		lab.Share(len(lab.Select(nt, lab.Whole)), len(nt)), lab.Mean(lab.Values(nt, lab.C)), lab.Mean(lab.Values(nt, lab.Norm)),
		lab.MedianCount(lab.Values(ms, lab.Size)), len(lab.Select(ms, lab.HasSeam)), maxCut, times)
}

func (p project) frontend() frontend.Frontend {
	if p.language == "haskell" {
		return haskell.NewFrontend()
	}
	return typescript.NewFrontend()
}

// printClaims rechecks the individual statements made about these projects.
func printClaims() {
	fmt.Println("\nSelected modules, with and without the nodes that are not the module's own declarations")
	fmt.Println("\n| Module | Nodes counted | n | Islands | C | normalizedCohesion |\n|---|---|---|---|---|---|")
	claims := map[string][]string{
		"zod":        {"packages/zod/src/v4/core/util.ts", "packages/zod/src/v4/core/regexes.ts"},
		"shellcheck": {"src/ShellCheck/Data.hs"},
		"aeson":      {"src/Data/Aeson/Internal/Prelude.hs"},
	}
	for _, p := range projects {
		for _, file := range claims[p.name] {
			entries := lab.Entries(p.frontend(), filepath.Join(lab.Src(p.name), file))
			imports, external := 0, 0
			for _, e := range entries {
				if lab.IsImport(e.Decl) {
					imports++
				}
				if lab.IsExternal(e.Decl) {
					external++
				}
			}
			fmt.Printf("| `%s` | all (%d imports, %d external) | %s |\n", file, imports, external, lab.Score(entries))
			fmt.Printf("| | without imports | %s |\n", lab.Score(lab.WithoutImports(entries)))
			if external > 0 {
				fmt.Printf("| | without imports and external names | %s |\n", lab.Score(lab.WithoutOutside(entries)))
			}
		}
	}

	fmt.Println("\n| Project | Median n | Median n, own declarations only | One island, own declarations only | Files with syntax errors |\n|---|---|---|---|---|")
	raw := map[string][2]int{}
	for _, p := range projects {
		modules := lab.ReadRun("b-" + p.name + ".json").Modules
		var own []float64
		nonTrivial, whole, bad := 0, 0, 0
		totals := raw[p.language]
		for _, m := range modules {
			s := lab.Score(lab.WithoutOutside(lab.Entries(p.frontend(), filepath.Join(lab.Src(p.name), m.File))))
			own = append(own, float64(s.N))
			if !s.Trivial {
				nonTrivial++
				if s.Islands == 1 {
					whole++
				}
			}
			if lab.HasSyntaxError(p.language, p.name, m.File) {
				bad++
			}
			totals[1]++
			if lab.C(m) == 1 {
				totals[0]++
			}
		}
		raw[p.language] = totals
		fmt.Printf("| %s | %s | %s | %s | %d |\n", p.name, lab.MedianCount(lab.Values(modules, lab.Size)), lab.MedianCount(own),
			lab.Share(whole, nonTrivial), bad)
	}
	for _, l := range []string{"haskell", "typescript"} {
		fmt.Printf("\n%s: raw C = 1, counting trivial modules too: %s.\n", l, lab.Share(raw[l][0], raw[l][1]))
	}
}
