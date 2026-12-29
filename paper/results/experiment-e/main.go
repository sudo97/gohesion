// Experiment E: the sheet for expert review.
//
// Run from the repository root, after experiment-a:
//
//	go run ./paper/results/experiment-e
//
// Writes expert-review.csv: every Experiment A component with C < 1 or a weak
// cut. It refuses to overwrite a sheet that already has ratings or notes.
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gohesion/paper/results/lab"
)

var header = []string{"project", "file", "n", "islands", "C", "normalizedCohesion", "cut sizes", "cut edges", "side sizes", "rater1", "rater2", "notes"}

func main() {
	target := filepath.Join(lab.Dir(), "expert-review.csv")
	refuseIfRated(target)

	f, err := os.Create(target)
	lab.Check(err)
	w := csv.NewWriter(f)
	lab.Check(w.Write(header))
	tail, cut, both, longest := 0, 0, 0, 0
	for _, project := range []string{"immich", "open-webui"} {
		for _, m := range lab.ReadRun("a-" + project + ".json").Modules {
			if !lab.Tail(m) && !lab.HasSeam(m) {
				continue
			}
			switch {
			case lab.Tail(m) && lab.HasSeam(m):
				both++
			case lab.Tail(m):
				tail++
			default:
				cut++
			}
			var sizes, edges, sides []string
			for _, s := range m.Seams() {
				sizes = append(sizes, fmt.Sprint(s.CutSize))
				sides = append(sides, fmt.Sprintf("%d+%d", s.LeftSize, s.RightSize))
				var names []string
				for _, e := range s.CutEdges {
					arrow := "->"
					if e.Bidirectional {
						arrow = "<->"
					}
					names = append(names, fmt.Sprintf("%s (line %d) %s %s (line %d)", e.FromDecl, e.FromLine, arrow, e.ToDecl, e.ToLine))
				}
				edges = append(edges, strings.Join(names, ", "))
			}
			text := strings.Join(edges, " | ")
			longest = max(longest, len(text))
			lab.Check(w.Write([]string{project, m.File, fmt.Sprint(m.N()), fmt.Sprint(m.A.NumGroups),
				fmt.Sprintf("%.4f", lab.C(m)), fmt.Sprintf("%.4f", lab.Norm(m)),
				strings.Join(sizes, " | "), text, strings.Join(sides, " | "), "", "", ""}))
		}
	}
	w.Flush()
	lab.Check(w.Error())
	lab.Check(f.Close())
	fmt.Printf("%d rows: %d with C < 1 only, %d with a weak cut only, %d with both. Longest cell: %d characters.\n", tail+cut+both, tail, cut, both, longest)
}

func refuseIfRated(target string) {
	f, err := os.Open(target)
	if os.IsNotExist(err) {
		return
	}
	lab.Check(err)
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	lab.Check(err)
	for _, row := range rows[min(1, len(rows)):] {
		if row[9]+row[10]+row[11] != "" {
			lab.Check(fmt.Errorf("%s already contains ratings or notes; move it away first", target))
		}
	}
}
