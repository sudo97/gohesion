package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
)

type outputMember struct {
	ID   int    `json:"id"`
	Decl string `json:"decl"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type outputGroup struct {
	GroupID int            `json:"groupId"`
	Members []outputMember `json:"members"`
}

type outputCutEdge struct {
	FromID   int    `json:"fromId"`
	FromDecl string `json:"fromDecl"`
	ToID     int    `json:"toId"`
	ToDecl   string `json:"toDecl"`
}

type outputSeam struct {
	SeamID       int             `json:"seamId"`
	LeftSize     int             `json:"leftSize"`
	RightSize    int             `json:"rightSize"`
	CutSize      int             `json:"cutSize"`
	CutEdges     []outputCutEdge `json:"cutEdges"`
	LeftMembers  []outputMember  `json:"leftMembers"`
	RightMembers []outputMember  `json:"rightMembers"`
}

type analysisOutput struct {
	NumGroups int           `json:"numGroups"`
	Cohesion  float64       `json:"cohesion"`
	Groups    []outputGroup `json:"groups"`
	Seams     []outputSeam  `json:"seams"`
}

func main() {
	jsonOut := flag.Bool("json", false, "Emit machine-readable JSON")
	maxCut := flag.Int("max-cut", 2, "Maximum number of edges to cut when searching for seams")
	minCluster := flag.Int("min-cluster", 3, "Minimum number of entries required on each side of a seam")

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s [options] <path-to-typescript-file>\n\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "Options:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if *maxCut <= 0 {
		fmt.Fprintln(os.Stderr, "error: -max-cut must be > 0")
		os.Exit(2)
	}
	if *minCluster <= 0 {
		fmt.Fprintln(os.Stderr, "error: -min-cluster must be > 0")
		os.Exit(2)
	}

	path := flag.Arg(0)
	file, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening file: %v\n", err)
		os.Exit(1)
	}
	defer file.Close()

	entries, err := ParseEntriesFromReader(file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing file: %v\n", err)
		os.Exit(1)
	}

	islands := GroupIslands(entries)
	seams := FindEdgeSeams(entries, *maxCut, *minCluster)
	result := buildAnalysisOutput(entries, islands, seams)

	if *jsonOut {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			fmt.Fprintf(os.Stderr, "error writing json: %v\n", err)
			os.Exit(1)
		}
		return
	}

	printAsciiReport(path, result)
}

func buildAnalysisOutput(entries []Entry, islands Islands, seams []Islands) analysisOutput {
	groups := make([]outputGroup, 0, len(islands))
	for i, group := range islands {
		groups = append(groups, outputGroup{
			GroupID: i + 1,
			Members: toOutputMembers(group),
		})
	}

	outSeams := make([]outputSeam, 0, len(seams))
	for i, seam := range seams {
		if len(seam) != 2 {
			continue
		}
		left := toOutputMembers(seam[0])
		right := toOutputMembers(seam[1])
		cutEdges := seamCutEdges(entries, left, right)
		outSeams = append(outSeams, outputSeam{
			SeamID:       i + 1,
			LeftSize:     len(left),
			RightSize:    len(right),
			CutSize:      len(cutEdges),
			CutEdges:     cutEdges,
			LeftMembers:  left,
			RightMembers: right,
		})
	}

	return analysisOutput{
		NumGroups: len(islands),
		Cohesion:  islands.Cohesion(),
		Groups:    groups,
		Seams:     outSeams,
	}
}

func toOutputMembers(group []Entry) []outputMember {
	items := append([]Entry{}, group...)
	sort.Slice(items, func(i, j int) bool { return items[i].Id < items[j].Id })

	members := make([]outputMember, 0, len(items))
	for _, e := range items {
		members = append(members, outputMember{
			ID:   e.Id,
			Decl: e.Decl,
			Line: e.Line,
			Col:  e.Col,
		})
	}
	return members
}

func printAsciiReport(path string, result analysisOutput) {
	fmt.Println("Analysis")
	printTable(
		[]string{"metric", "value"},
		[][]string{
			{"file", path},
			{"numGroups", fmt.Sprintf("%d", result.NumGroups)},
			{"cohesion", fmt.Sprintf("%.4f", result.Cohesion)},
		},
	)
	fmt.Println()

	fmt.Println("Islands")
	islandRows := make([][]string, 0)
	for _, group := range result.Groups {
		for _, member := range group.Members {
			islandRows = append(islandRows, []string{
				fmt.Sprintf("%d", group.GroupID),
				fmt.Sprintf("%d", member.ID),
				member.Decl,
				fmt.Sprintf("%d", member.Line),
				fmt.Sprintf("%d", member.Col),
			})
		}
	}
	if len(islandRows) == 0 {
		islandRows = append(islandRows, []string{"-", "-", "none", "-", "-"})
	}
	printTable([]string{"groupId", "memberId", "decl", "line", "col"}, islandRows)
	fmt.Println()

	fmt.Println("Potential bridges (seams)")
	seamRows := make([][]string, 0)
	for _, seam := range result.Seams {
		seamRows = append(seamRows, []string{
			fmt.Sprintf("%d", seam.SeamID),
			fmt.Sprintf("%d", seam.LeftSize),
			fmt.Sprintf("%d", seam.RightSize),
			fmt.Sprintf("%d", seam.CutSize),
			joinCutEdges(seam.CutEdges),
			joinMemberLabels(seam.LeftMembers),
			joinMemberLabels(seam.RightMembers),
		})
	}
	if len(seamRows) == 0 {
		seamRows = append(seamRows, []string{"-", "0", "0", "0", "none", "none", "none"})
	}
	printTable([]string{"seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRows)
}

func joinCutEdges(edges []outputCutEdge) string {
	if len(edges) == 0 {
		return "none"
	}
	labels := make([]string, 0, len(edges))
	for _, edge := range edges {
		labels = append(labels, fmt.Sprintf("%s (#%d) <-> %s (#%d)", edge.FromDecl, edge.FromID, edge.ToDecl, edge.ToID))
	}
	return strings.Join(labels, ", ")
}

func joinMemberLabels(members []outputMember) string {
	labels := make([]string, 0, len(members))
	for _, m := range members {
		labels = append(labels, fmt.Sprintf("%s (#%d)", m.Decl, m.ID))
	}
	return strings.Join(labels, ", ")
}

func seamCutEdges(entries []Entry, left []outputMember, right []outputMember) []outputCutEdge {
	leftSet := map[int]struct{}{}
	rightSet := map[int]struct{}{}
	for _, m := range left {
		leftSet[m.ID] = struct{}{}
	}
	for _, m := range right {
		rightSet[m.ID] = struct{}{}
	}

	idToDecl := map[int]string{}
	for _, e := range entries {
		idToDecl[e.Id] = e.Decl
	}

	type key struct{ a, b int }
	unique := map[key]outputCutEdge{}

	for _, e := range entries {
		_, inLeft := leftSet[e.Id]
		_, inRight := rightSet[e.Id]
		if !inLeft && !inRight {
			continue
		}

		for _, dep := range e.Deps {
			_, depInLeft := leftSet[dep]
			_, depInRight := rightSet[dep]

			cross := (inLeft && depInRight) || (inRight && depInLeft)
			if !cross {
				continue
			}

			a, b := e.Id, dep
			if a > b {
				a, b = b, a
			}
			k := key{a: a, b: b}
			if _, exists := unique[k]; exists {
				continue
			}

			unique[k] = outputCutEdge{
				FromID:   a,
				FromDecl: idToDecl[a],
				ToID:     b,
				ToDecl:   idToDecl[b],
			}
		}
	}

	edges := make([]outputCutEdge, 0, len(unique))
	for _, edge := range unique {
		edges = append(edges, edge)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].FromID != edges[j].FromID {
			return edges[i].FromID < edges[j].FromID
		}
		return edges[i].ToID < edges[j].ToID
	})

	return edges
}

func printTable(headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}

	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			if len(row[i]) > widths[i] {
				widths[i] = len(row[i])
			}
		}
	}

	separator := func() {
		fmt.Print("+")
		for _, w := range widths {
			fmt.Print(strings.Repeat("-", w+2))
			fmt.Print("+")
		}
		fmt.Println()
	}

	printRow := func(cols []string) {
		fmt.Print("|")
		for i, w := range widths {
			cell := ""
			if i < len(cols) {
				cell = cols[i]
			}
			fmt.Printf(" %-*s |", w, cell)
		}
		fmt.Println()
	}

	separator()
	printRow(headers)
	separator()
	for _, row := range rows {
		printRow(row)
	}
	separator()
}
