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

type outputGroup struct {
	GroupID int            `json:"groupId"`
	Members []outputMember `json:"members"`
	Seams   []outputSeam   `json:"seams"`
}

type outputClass struct {
	ClassName string        `json:"className"`
	NumGroups int           `json:"numGroups"`
	Cohesion  float64       `json:"cohesion"`
	Groups    []outputGroup `json:"groups"`
}

type analysisOutput struct {
	NumGroups int           `json:"numGroups"`
	Cohesion  float64       `json:"cohesion"`
	Groups    []outputGroup `json:"groups"`
	Classes   []outputClass `json:"classes"`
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
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading file: %v\n", err)
		os.Exit(1)
	}

	src := string(data)
	entries, err := ParseEntriesFromString(src)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing module entries: %v\n", err)
		os.Exit(1)
	}

	classAnalyses, err := AnalyzeClassesFromString(src, *maxCut, *minCluster)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error analyzing classes: %v\n", err)
		os.Exit(1)
	}

	islands := GroupIslands(entries)
	result := analysisOutput{
		NumGroups: len(islands),
		Cohesion:  islands.Cohesion(),
		Groups:    buildOutputGroups(entries, islands, *maxCut, *minCluster),
		Classes:   buildOutputClasses(classAnalyses, *maxCut, *minCluster),
	}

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

func buildOutputClasses(classes []ClassAnalysis, maxCutSize int, minClusterSize int) []outputClass {
	out := make([]outputClass, 0, len(classes))
	for _, c := range classes {
		out = append(out, outputClass{
			ClassName: c.ClassName,
			NumGroups: len(c.Islands),
			Cohesion:  c.Cohesion(),
			Groups:    buildOutputGroups(c.Members, c.Islands, maxCutSize, minClusterSize),
		})
	}
	return out
}

func buildOutputGroups(entries []Entry, islands Islands, maxCutSize int, minClusterSize int) []outputGroup {
	groups := make([]outputGroup, 0, len(islands))
	for i, group := range islands {
		groups = append(groups, outputGroup{
			GroupID: i + 1,
			Members: toOutputMembers(group),
			Seams:   []outputSeam{},
		})
	}

	for i, island := range islands {
		seams := FindEdgeSeams(island, maxCutSize, minClusterSize)
		for seamIndex, partition := range seams {
			if len(partition) != 2 {
				continue
			}
			left := toOutputMembers(partition[0])
			right := toOutputMembers(partition[1])
			cutEdges := seamCutEdges(entries, left, right)

			groups[i].Seams = append(groups[i].Seams, outputSeam{
				SeamID:       seamIndex + 1,
				LeftSize:     len(left),
				RightSize:    len(right),
				CutSize:      len(cutEdges),
				CutEdges:     cutEdges,
				LeftMembers:  left,
				RightMembers: right,
			})
		}
	}

	return groups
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

	fmt.Println("Module islands")
	printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRowsForGroups(result.Groups))
	fmt.Println()

	fmt.Println("Module potential bridges (seams)")
	printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRowsForGroups(result.Groups))
	fmt.Println()

	fmt.Println("Classes")
	if len(result.Classes) == 0 {
		fmt.Println("none")
		return
	}

	for _, class := range result.Classes {
		fmt.Printf("class: %s\n", class.ClassName)
		fmt.Printf("numGroups: %d\n", class.NumGroups)
		fmt.Printf("cohesion: %.4f\n", class.Cohesion)
		printTable(tableMaxCol, []string{"groupId", "size", "members"}, islandRowsForGroups(class.Groups))
		printTable(tableMaxCol, []string{"groupId", "seamId", "leftSize", "rightSize", "cutSize", "cutEdges", "leftMembers", "rightMembers"}, seamRowsForGroups(class.Groups))
		fmt.Println()
	}
}

func islandRowsForGroups(groups []outputGroup) [][]string {
	rows := make([][]string, 0, len(groups))
	for _, group := range groups {
		memberLines := make([]string, 0, len(group.Members))
		for _, member := range group.Members {
			memberLines = append(memberLines, fmt.Sprintf("%s (#%d) [%d:%d]", member.Decl, member.ID, member.Line, member.Col))
		}
		membersCell := "none"
		if len(memberLines) > 0 {
			membersCell = strings.Join(memberLines, "\n")
		}

		rows = append(rows, []string{
			fmt.Sprintf("%d", group.GroupID),
			fmt.Sprintf("%d", len(group.Members)),
			membersCell,
		})
	}
	if len(rows) == 0 {
		rows = append(rows, []string{"-", "0", "none"})
	}
	return rows
}

func seamRowsForGroups(groups []outputGroup) [][]string {
	rows := make([][]string, 0)
	for _, group := range groups {
		for _, seam := range group.Seams {
			rows = append(rows, []string{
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
	if len(rows) == 0 {
		rows = append(rows, []string{"-", "-", "0", "0", "0", "none", "none", "none"})
	}
	return rows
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
