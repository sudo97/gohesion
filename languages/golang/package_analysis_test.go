package golang

import (
	"strings"
	"testing"

	"gohesion/core"
	"gohesion/frontend"
)

// These tests pin the confirmed notion of "connected" for Go package analysis:
// A -> B when B (a package-level declaration in the same package) is named in
// A's signature or body, plus method -> receiver type. Cross-package selectors
// resolve to nothing (imports are not nodes).

func TestGoAnalyze_FunctionCallsFunction(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nfunc A() { B() }\nfunc B() {}\n"),
	)
	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "A", "B")
}

func TestGoAnalyze_MethodConnectsToReceiverType(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\ntype Server struct{}\nfunc (s *Server) Handle() {}\n"),
	)
	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Handle", "Server")
}

func TestGoAnalyze_MethodsClusterAroundTheirType(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\ntype S struct{}\nfunc (s S) A() {}\nfunc (s S) B() {}\n"),
	)
	assertEntryCount(t, entries, 3)
	// A and B never reference each other, but both attach to S, so one island.
	assertConnected(t, entries, "A", "B")
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_StructFieldTypeIsAnEdge(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\ntype Store struct{}\ntype Server struct { store *Store }\n"),
	)
	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Server", "Store")
}

func TestGoAnalyze_ConstAndVarInitializersAreEdges(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nfunc New() int { return 0 }\nvar value = New()\n"),
	)
	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "value", "New")
}

func TestGoAnalyze_CrossFileSamePackageReferencesConnect(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nfunc A() { B() }\n"),
		src("b.go", "package p\nfunc B() {}\n"),
	)
	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "A", "B")
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_CrossPackageReferencesAreDropped(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nimport \"fmt\"\nfunc A() { fmt.Println(\"x\") }\n"),
	)
	// The import is not a node and fmt.Println is external: only func A remains.
	assertEntryCount(t, entries, 1)
}

func TestGoAnalyze_UnrelatedDeclarationsStaySeparate(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nfunc A() {}\nfunc B() {}\n"),
	)
	assertEntryCount(t, entries, 2)
	assertIslandCount(t, entries, 2)
}

func TestGoAnalyze_SameNameBuildTaggedDeclsAllConnect(t *testing.T) {
	// Build tags are ignored, so a package can contain several same-named decls
	// (one per build variant). A reference to that name should connect to all of
	// them, not leave the unmatched variants as false singletons.
	entries := analyzeGo(t,
		src("unix.go", "package p\nfunc check() bool { return true }\n"),
		src("windows.go", "package p\nfunc check() bool { return false }\n"),
		src("use.go", "package p\nfunc use() bool { return check() }\n"),
	)
	assertEntryCount(t, entries, 3)
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_LocalShadowingIsNotAnEdge(t *testing.T) {
	entries := analyzeGo(t,
		src("a.go", "package p\nfunc config() int { return 1 }\nfunc A() int {\n  config := 5\n  return config\n}\n"),
	)
	assertEntryCount(t, entries, 2)
	// A's local `config` shadows the package function, so there is no edge.
	assertIslandCount(t, entries, 2)
}

// --- helpers ---

func analyzeGo(t *testing.T, files ...frontend.SourceFile) []core.Entry {
	t.Helper()
	entries, err := Frontend{}.Analyze(frontend.Module{Name: "p", Mode: "package", Files: files})
	if err != nil {
		t.Fatalf("analyze failed: %v", err)
	}
	return entries
}

func src(name string, source string) frontend.SourceFile {
	return frontend.SourceFile{Path: name, Src: source}
}

func lastToken(decl string) string {
	fields := strings.Fields(decl)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func assertEntryCount(t *testing.T, entries []core.Entry, want int) {
	t.Helper()
	if len(entries) != want {
		labels := make([]string, 0, len(entries))
		for _, e := range entries {
			labels = append(labels, e.Decl)
		}
		t.Fatalf("expected %d entries, got %d: %v", want, len(entries), labels)
	}
}

func assertIslandCount(t *testing.T, entries []core.Entry, want int) {
	t.Helper()
	if got := len(core.GroupIslands(entries)); got != want {
		t.Fatalf("expected %d islands, got %d", want, got)
	}
}

func assertConnected(t *testing.T, entries []core.Entry, a string, b string) {
	t.Helper()
	islands := core.GroupIslands(entries)
	islandOf := func(name string) int {
		for i, island := range islands {
			for _, e := range island {
				if lastToken(e.Decl) == name {
					return i
				}
			}
		}
		return -1
	}
	ia, ib := islandOf(a), islandOf(b)
	if ia < 0 {
		t.Fatalf("declaration %q not found", a)
	}
	if ib < 0 {
		t.Fatalf("declaration %q not found", b)
	}
	if ia != ib {
		t.Fatalf("expected %q and %q to be connected (same island), but they are in islands %d and %d", a, b, ia, ib)
	}
}
