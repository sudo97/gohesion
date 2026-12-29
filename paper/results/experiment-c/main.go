// Experiment C: the article's listings.
//
// Run from the repository root, after paper/results/setup.sh:
//
//	go run ./paper/results/experiment-c
//
// Writes raw/c-<listing>.json and prints the results. Compiles the Haskell
// modules with ghc first.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gohesion/frontend"
	"gohesion/languages/haskell"
	"gohesion/languages/typescript"
	"gohesion/paper/results/lab"
)

func main() {
	dir := filepath.Join(lab.Dir(), "experiment-c", "listings")
	compileHaskell(dir)
	compileHaskell(filepath.Join(dir, "typed"))

	fmt.Println("| Listing | Nodes counted | n | Islands | C | normalizedCohesion | Weak cuts |\n|---|---|---|---|---|---|---|")
	for _, l := range []struct {
		file     string
		frontend frontend.Frontend
	}{
		{"listing1.ts", typescript.NewFrontend()},
		{"listing2.ts", typescript.NewFrontend()},
		{"InvoiceUtils.hs", haskell.NewFrontend()},
		{"typed/InvoiceUtils.hs", haskell.NewFrontend()}, // mentions LineItem by name
	} {
		path := filepath.Join(dir, l.file)
		raw, err := lab.AnalyzeFile(l.frontend.LanguageID(), path, 2, 3)
		lab.Check(err)
		lab.Check(os.WriteFile(filepath.Join(lab.Dir(), "raw", "c-"+strings.ReplaceAll(l.file, "/", "-")+".json"), append(raw, '\n'), 0o644))
		m := lab.Module{File: l.file, Raw: raw}
		m.Decode()

		var cuts []string
		for _, s := range m.Seams() {
			var edges []string
			for _, e := range s.CutEdges {
				edges = append(edges, e.FromDecl+" -> "+e.ToDecl)
			}
			cuts = append(cuts, fmt.Sprintf("%d/%d via %s", s.LeftSize, s.RightSize, strings.Join(edges, ", ")))
		}
		if len(cuts) == 0 {
			cuts = []string{"none"}
		}
		entries := lab.Entries(l.frontend, path)
		all := lab.Score(entries)
		if all.C != m.A.Cohesion || all.Islands != m.A.NumGroups {
			lab.Check(fmt.Errorf("%s: library and CLI disagree", l.file))
		}
		fmt.Printf("| %s | all (CLI) | %s | %s |\n", l.file, all, strings.Join(cuts, "; "))
		if own := lab.Score(lab.WithoutOutside(entries)); own.N != all.N {
			fmt.Printf("| %s | without imports and external names | %s | – |\n", l.file, own)
		}
		for _, g := range m.A.Groups {
			var names []string
			for _, d := range g.Members {
				names = append(names, d.Decl)
			}
			fmt.Fprintf(os.Stderr, "%s island: %s\n", l.file, strings.Join(names, ", "))
		}
	}
}

func compileHaskell(dir string) {
	out := filepath.Join(lab.Dir(), ".work", "ghc")
	lab.Check(os.MkdirAll(out, 0o755))
	version, err := exec.Command("ghc", "--numeric-version").Output()
	lab.Check(err)
	cmd := exec.Command("ghc", "-Wall", "-fforce-recomp", "-outputdir", out, "Invoice.hs", "InvoiceUtils.hs")
	cmd.Dir = dir
	log, err := cmd.CombinedOutput()
	if err != nil {
		lab.Check(fmt.Errorf("ghc failed: %w\n%s", err, log))
	}
	fmt.Printf("%s: Invoice and InvoiceUtils compile with GHC %s.\n\n", filepath.Base(dir), strings.TrimSpace(string(version)))
	os.Stderr.Write(log)
}
