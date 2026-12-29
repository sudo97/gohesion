package lab

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"

	"gohesion/core"
	"gohesion/frontend"
)

// The CLI enumerates every pair of edges, which takes hours on a module with
// thousands of edges. PairSearch returns the same document faster: a pair {e, f}
// splits a connected graph in exactly two if and only if e is not a bridge and f
// is a bridge of the graph without e, so one linear bridge search per edge is
// enough. It is used only where the CLI is impractical, and Experiment A checks
// it for byte equality against the CLI on every other component.

type fullMember struct {
	ID   int    `json:"id"`
	Decl string `json:"decl"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
}

type fullEdge struct {
	FromID        int    `json:"fromId"`
	FromDecl      string `json:"fromDecl"`
	FromLine      int    `json:"fromLine"`
	FromCol       int    `json:"fromCol"`
	ToID          int    `json:"toId"`
	ToDecl        string `json:"toDecl"`
	ToLine        int    `json:"toLine"`
	ToCol         int    `json:"toCol"`
	Bidirectional bool   `json:"bidirectional"`
}

type fullSeam struct {
	SeamID       int          `json:"seamId"`
	LeftSize     int          `json:"leftSize"`
	RightSize    int          `json:"rightSize"`
	CutSize      int          `json:"cutSize"`
	CutEdges     []fullEdge   `json:"cutEdges"`
	LeftMembers  []fullMember `json:"leftMembers"`
	RightMembers []fullMember `json:"rightMembers"`
}

type fullGroup struct {
	GroupID int          `json:"groupId"`
	Members []fullMember `json:"members"`
	Seams   []fullSeam   `json:"seams"`
}

type fullDoc struct {
	NumGroups  int             `json:"numGroups"`
	Cohesion   json.RawMessage `json:"cohesion"`
	Normalized json.RawMessage `json:"normalizedCohesion"`
	Trivial    bool            `json:"trivial"`
	Groups     []fullGroup     `json:"groups"`
	Classes    json.RawMessage `json:"classes"`
}

type edge struct{ a, b int }

func undirected(a, b int) edge {
	if a > b {
		a, b = b, a
	}
	return edge{a, b}
}

// Edges returns the undirected edges among entries.
func Edges(entries []core.Entry) map[edge]bool {
	ids := map[int]bool{}
	for _, e := range entries {
		ids[e.Id] = true
	}
	edges := map[edge]bool{}
	for _, e := range entries {
		for _, d := range e.Deps {
			if d != e.Id && ids[d] {
				edges[undirected(e.Id, d)] = true
			}
		}
	}
	return edges
}

// Entries runs a gohesion frontend on one file.
func Entries(f frontend.Frontend, path string) []core.Entry {
	src, err := os.ReadFile(path)
	Check(err)
	entries, err := f.Analyze(frontend.Module{Name: path, Mode: "file", Files: []frontend.SourceFile{{Path: path, Src: string(src)}}})
	Check(err)
	return entries
}

// PairSearch produces the CLI's document for -max-cut 2. It does not cover files
// that declare classes, for which ok is false.
func PairSearch(f frontend.Frontend, path string, minCluster int) (raw json.RawMessage, ok bool) {
	raw, err := AnalyzeFile(f.LanguageID(), path, 1, minCluster)
	Check(err)
	var doc fullDoc
	Check(json.Unmarshal(raw, &doc))
	if string(doc.Classes) != "[]" {
		return nil, false
	}
	entries := Entries(f, path)
	for i := range doc.Groups {
		doc.Groups[i].Seams = pairSeams(entries, doc.Groups[i].Members, minCluster)
	}
	var out strings.Builder
	enc := json.NewEncoder(&out)
	Check(enc.Encode(doc))
	return Compact([]byte(out.String())), true
}

func pairSeams(entries []core.Entry, members []fullMember, minCluster int) []fullSeam {
	seams := []fullSeam{}
	if len(members) < 2*minCluster {
		return seams
	}
	byID := map[int]fullMember{}
	for _, m := range members {
		byID[m.ID] = m
	}
	arcs := map[edge]bool{} // directed: a depends on b
	adjacency := map[int][]int{}
	for _, e := range entries {
		if _, ok := byID[e.Id]; !ok {
			continue
		}
		for _, d := range e.Deps {
			if _, ok := byID[d]; ok && d != e.Id {
				arcs[edge{e.Id, d}] = true
			}
		}
	}
	undirectedEdges := map[edge]bool{}
	for a := range arcs {
		undirectedEdges[undirected(a.a, a.b)] = true
	}
	for e := range undirectedEdges {
		adjacency[e.a] = append(adjacency[e.a], e.b)
		adjacency[e.b] = append(adjacency[e.b], e.a)
	}

	found := map[string][2][]int{}
	record := func(side []int) {
		if len(side) < minCluster || len(members)-len(side) < minCluster {
			return
		}
		in := map[int]bool{}
		for _, id := range side {
			in[id] = true
		}
		var a, b []int
		for _, m := range members {
			if in[m.ID] {
				a = append(a, m.ID)
			} else {
				b = append(b, m.ID)
			}
		}
		sort.Ints(a)
		sort.Ints(b)
		ka, kb := joinIDs(a), joinIDs(b)
		if kb < ka {
			a, b, ka, kb = b, a, kb, ka
		}
		found[ka+"|"+kb] = [2][]int{a, b}
	}

	root := members[0].ID
	bridges := map[edge]bool{}
	bridgeSides(adjacency, root, edge{}, func(e edge, side []int) {
		bridges[e] = true
		record(side)
	})
	for e := range undirectedEdges {
		if !bridges[e] {
			bridgeSides(adjacency, root, e, func(_ edge, side []int) { record(side) })
		}
	}

	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		sides := found[k]
		cut := cutEdges(arcs, undirectedEdges, byID, sides[0])
		seams = append(seams, fullSeam{SeamID: i + 1, LeftSize: len(sides[0]), RightSize: len(sides[1]),
			CutSize: len(cut), CutEdges: cut, LeftMembers: pick(byID, sides[0]), RightMembers: pick(byID, sides[1])})
	}
	return seams
}

// bridgeSides reports every bridge of the graph without the skipped edge,
// together with the nodes on its far side (Tarjan's low-link search).
func bridgeSides(adjacency map[int][]int, root int, skip edge, report func(edge, []int)) {
	order := map[int]int{}
	low := map[int]int{}
	var stack []int
	var visit func(u, parent int)
	visit = func(u, parent int) {
		order[u] = len(order) + 1
		low[u] = order[u]
		position := len(stack)
		stack = append(stack, u)
		for _, v := range adjacency[u] {
			if v == parent || undirected(u, v) == skip {
				continue
			}
			if order[v] != 0 {
				low[u] = min(low[u], order[v])
				continue
			}
			visit(v, u)
			low[u] = min(low[u], low[v])
		}
		if parent != 0 && low[u] == order[u] {
			report(undirected(parent, u), stack[position:])
		}
	}
	visit(root, 0)
}

func cutEdges(arcs, edges map[edge]bool, byID map[int]fullMember, left []int) []fullEdge {
	in := map[int]bool{}
	for _, id := range left {
		in[id] = true
	}
	out := []fullEdge{}
	for e := range edges {
		if in[e.a] == in[e.b] {
			continue
		}
		from, to := byID[e.a], byID[e.b]
		forward, backward := arcs[edge{e.a, e.b}], arcs[edge{e.b, e.a}]
		if !forward {
			from, to = to, from
		}
		out = append(out, fullEdge{from.ID, from.Decl, from.Line, from.Col, to.ID, to.Decl, to.Line, to.Col, forward && backward})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FromID != out[j].FromID {
			return out[i].FromID < out[j].FromID
		}
		return out[i].ToID < out[j].ToID
	})
	return out
}

func pick(byID map[int]fullMember, ids []int) []fullMember {
	out := make([]fullMember, 0, len(ids))
	for _, id := range ids {
		out = append(out, byID[id])
	}
	return out
}

func joinIDs(ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

// PairSeams returns the seams of one island for -max-cut 2, for graphs too large
// for the CLI. See PairSearch.
func PairSeams(entries []core.Entry, island []core.Entry, minCluster int) (leftSizes, rightSizes, cutSizes []int) {
	members := make([]fullMember, 0, len(island))
	for _, e := range island {
		members = append(members, fullMember{e.Id, e.Decl, e.Line, e.Col})
	}
	for _, s := range pairSeams(entries, members, minCluster) {
		leftSizes = append(leftSizes, s.LeftSize)
		rightSizes = append(rightSizes, s.RightSize)
		cutSizes = append(cutSizes, s.CutSize)
	}
	return leftSizes, rightSizes, cutSizes
}
