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
	Seams   []outputSeam   `json:"seams"`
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
}

type groupedSeam struct {
	GroupID int
	Seam    Islands
}

func main() {
	jsonOut := flag.Bool("json", false, "Emit machine-readable JSON")
	maxCut := flag.Int("max-cut", 2, "Maximum number of edges to cut when searching for seams")
	minCluster := flag.Int("min-cluster", 3, "Minimum number of entries required on each side of a seam")
	tableMaxCol := flag.Int("table-max-col", 60, "Max width per column in ASCII table output (0 = no wrapping)")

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
	groupedSeams := make([]groupedSeam, 0)
	for i, group := range islands {
		seamsForGroup := FindEdgeSeams(group, *maxCut, *minCluster)
		for _, seam := range seamsForGroup {
			groupedSeams = append(groupedSeams, groupedSeam{GroupID: i + 1, Seam: seam})
		}
	}
	result := buildAnalysisOutput(entries, islands, groupedSeams)

	if *jsonOut {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(result); err != nil {
			fmt.Fprintf(os.Stderr, "error writing json: %v\n", err)
			os.Exit(1)
		}
		return
	}

	printAsciiReport(path, result, *tableMaxCol)
}

func buildAnalysisOutput(entries []Entry, islands Islands, seams []groupedSeam) analysisOutput {
	groups := make([]outputGroup, 0, len(islands))
	for i, group := range islands {
		groups = append(groups, outputGroup{
			GroupID: i + 1,
			Members: toOutputMembers(group),
			Seams:   []outputSeam{},
		})
	}

	seamCountersByGroup := map[int]int{}
	for _, grouped := range seams {
		partition := grouped.Seam
		if len(partition) != 2 {
			continue
		}
		left := toOutputMembers(partition[0])
		right := toOutputMembers(partition[1])
		cutEdges := seamCutEdges(entries, left, right)
		seamCountersByGroup[grouped.GroupID]++
		outSeam := outputSeam{
			SeamID:       seamCountersByGroup[grouped.GroupID],
			LeftSize:     len(left),
			RightSize:    len(right),
			CutSize:      len(cutEdges),
			CutEdges:     cutEdges,
			LeftMembers:  left,
			RightMembers: right,
		}

		groupIndex := grouped.GroupID - 1
		if groupIndex >= 0 && groupIndex < len(groups) {
			groups[groupIndex].Seams = append(groups[groupIndex].Seams, outSeam)
		}
	}

	return analysisOutput{
		NumGroups: len(islands),
		Cohesion:  islands.Cohesion(),
		Groups:    groups,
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

func printAsciiReport(path string, result analysisOutput, tableMaxCol int) {
	fmt.Println("Analysis")
	fmt.Printf("file: %s\n", path)
	fmt.Printf("numGroups: %d\n", result.NumGroups)
	fmt.Printf("cohesion: %.4f\n", result.Cohesion)
	fmt.Println()

	fmt.Println("Islands")
	islandRows := make([][]string, 0, len(result.Groups))
	for _, group := range result.Groups {
		memberLines := make([]string, 0, len(group.Members))
		for _, member := range group.Members {
			memberLines = append(memberLines, fmt.Sprintf("%s (#%d) [%d:%d]", member.Decl, member.ID, member.Line, member.Col))
		}
		membersCell := "none"
		if len(memberLines) > 0 {
			membersCell = strings.Join(memberLines, "\n")
		}

		islandRows = append(islandRows, []string{
			fmt.Sprintf("%d", group.GroupID),
			fmt.Sprintf("%d", len(group.Members)),
			membersCell,
		})
	}
	if len(islandRows) == 0 {
		islandRows = append(islandRows, []string{"-", "0", "none"})
	}
	printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRows)
	fmt.Println()

	fmt.Println("Potential bridges (seams)")
	seamRows := make([][]string, 0)
	for _, group := range result.Groups {
		for _, seam := range group.Seams {
			seamRows = append(seamRows, []string{
				fmt.Sprintf("%d", group.GroupID),
				fmt.Sprintf("%d", seam.SeamID),
				fmt.Sprintf("%d", seam.LeftSize),
				fmt.Sprintf("%d", seam.RightSize),
				fmt.Sprintf("%d", seam.CutSize),
				joinCutEdges(seam.CutEdges),
				joinMemberLabels(seam.LeftMembers),
				joinMemberLabels(seam.RightMembers),
			})
		}
	}
	if len(seamRows) == 0 {
		seamRows = append(seamRows, []string{"-", "-", "0", "0", "0", "none", "none", "none"})
	}
	printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRows)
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

func wrapForTable(s string, max int) []string {
	rawLines := strings.Split(s, "\n")
	if len(rawLines) == 0 {
		return []string{""}
	}

	if max <= 0 {
		return rawLines
	}

	wrapped := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		runes := []rune(raw)
		if len(runes) == 0 {
			wrapped = append(wrapped, "")
			continue
		}

		for len(runes) > 0 {
			if len(runes) <= max {
				wrapped = append(wrapped, string(runes))
				break
			}
			wrapped = append(wrapped, string(runes[:max]))
			runes = runes[max:]
		}
	}

	if len(wrapped) == 0 {
		return []string{""}
	}
	return wrapped
}

func printTable(maxColWidth int, headers []string, rows [][]string) {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = len(h)
	}

	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			wrapped := wrapForTable(row[i], maxColWidth)
			for _, line := range wrapped {
				if len(line) > widths[i] {
					widths[i] = len(line)
				}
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
		wrappedCols := make([][]string, len(widths))
		maxLines := 1
		for i := range widths {
			cell := ""
			if i < len(cols) {
				cell = cols[i]
			}
			wrappedCols[i] = wrapForTable(cell, maxColWidth)
			if len(wrappedCols[i]) > maxLines {
				maxLines = len(wrappedCols[i])
			}
		}

		for lineIndex := 0; lineIndex < maxLines; lineIndex++ {
			fmt.Print("|")
			for i, w := range widths {
				cellLine := ""
				if lineIndex < len(wrappedCols[i]) {
					cellLine = wrappedCols[i][lineIndex]
				}
				fmt.Printf(" %-*s |", w, cellLine)
			}
			fmt.Println()
		}
	}

	separator()
	printRow(headers)
	separator()
	for _, row := range rows {
		printRow(row)
	}
	separator()
}
