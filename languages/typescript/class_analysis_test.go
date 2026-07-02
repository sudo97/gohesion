package typescript

import (
	"errors"
	"io"
	"reflect"
	"sort"
	"strings"
	"testing"

	"ts-cohesion/core"
)

func TestAnalyzeClassesFromString_BasicMemberGraph(t *testing.T) {
	src := `
	class FormController {
	  state = {};

	  setError(message: string) {
	    this.state = { message };
	    this.render();
	  }

	  clearError() {
	    this.state = {};
	    this.render();
	  }

	  render() {}

	  init() {
	    this.render();
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	if c.ClassName != "FormController" {
		t.Fatalf("expected class name FormController, got %q", c.ClassName)
	}

	assertHasMemberDeclPrefix(t, c.Members, "field state")
	assertHasMemberDeclPrefix(t, c.Members, "method setError")
	assertHasMemberDeclPrefix(t, c.Members, "method clearError")
	assertHasMemberDeclPrefix(t, c.Members, "method render")
	assertHasMemberDeclPrefix(t, c.Members, "method init")

	assertMemberDepsByDeclPrefix(t, c.Members, "field state")
	assertMemberDepsByDeclPrefix(t, c.Members, "method setError", "field state", "method render")
	assertMemberDepsByDeclPrefix(t, c.Members, "method clearError", "field state", "method render")
	assertMemberDepsByDeclPrefix(t, c.Members, "method render")
	assertMemberDepsByDeclPrefix(t, c.Members, "method init", "method render")

	if len(c.Islands) != 1 {
		t.Fatalf("expected 1 island inside class, got %d", len(c.Islands))
	}
}

func TestAnalyzeClassesFromString_SeamInsideClass(t *testing.T) {
	src := `
	class SplitCandidate {
	  leftA() { this.leftB(); }
	  leftB() {}

	  rightA() { this.rightB(); }
	  rightB() {}

	  bridge() {
	    this.leftA();
	    this.rightA();
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	if len(c.Seams) == 0 {
		t.Fatalf("expected at least one seam in class graph")
	}

	if !containsDeclPartition(c.Seams, []string{"method leftA", "method leftB"}, []string{"method rightA", "method rightB", "method bridge"}) {
		t.Fatalf("expected seam partition for left/right clusters via bridge, got %#v", c.Seams)
	}
}

func TestAnalyzeClassesFromString_StaticMembersViaClassName(t *testing.T) {
	src := `
	class Money {
	  static currency = 'USD';

	  static format(value: number): string {
	    return String(value) + ' ' + Money.currency;
	  }

	  toLabel(value: number): string {
	    return Money.format(value);
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	assertHasMemberDeclPrefix(t, c.Members, "field currency")
	assertHasMemberDeclPrefix(t, c.Members, "method format")
	assertHasMemberDeclPrefix(t, c.Members, "method toLabel")

	assertMemberDepsByDeclPrefix(t, c.Members, "field currency")
	assertMemberDepsByDeclPrefix(t, c.Members, "method format", "field currency")
	assertMemberDepsByDeclPrefix(t, c.Members, "method toLabel", "method format")
}

func TestAnalyzeClassesFromString_StaticMethodCallsStaticMethod(t *testing.T) {
	src := `
	class Slug {
	  static normalize(input: string): string {
	    return input.trim().toLowerCase();
	  }

	  static build(input: string): string {
	    return Slug.normalize(input);
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	assertHasMemberDeclPrefix(t, c.Members, "method normalize")
	assertHasMemberDeclPrefix(t, c.Members, "method build")

	assertMemberDepsByDeclPrefix(t, c.Members, "method normalize")
	assertMemberDepsByDeclPrefix(t, c.Members, "method build", "method normalize")
}

func TestAnalyzeClassesFromString_ConstructorParameterPropertyCreatesField(t *testing.T) {
	src := `
	class ReportService {
	  constructor(private readonly apiClient: HttpClient) {}

	  run() {
	    return this.apiClient;
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	assertHasMemberDeclPrefix(t, c.Members, "field apiClient")
	assertHasMemberDeclPrefix(t, c.Members, "constructor")
	assertHasMemberDeclPrefix(t, c.Members, "method run")

	assertMemberDepsByDeclPrefix(t, c.Members, "field apiClient")
	assertMemberDepsByDeclPrefix(t, c.Members, "constructor", "field apiClient")
	assertMemberDepsByDeclPrefix(t, c.Members, "method run", "field apiClient")
}

func TestAnalyzeClassesFromString_MultipleClasses(t *testing.T) {
	src := `
	export class A {
	  one() { this.two(); }
	  two() {}
	}

	export class B {
	  alpha() {}
	  beta() { this.alpha(); }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 2 {
		t.Fatalf("expected 2 class analyses, got %d", len(classes))
	}

	a := findClassByName(t, classes, "A")
	b := findClassByName(t, classes, "B")

	if len(a.Members) != 2 {
		t.Fatalf("class A should have 2 members, got %d", len(a.Members))
	}
	if len(b.Members) != 2 {
		t.Fatalf("class B should have 2 members, got %d", len(b.Members))
	}

	assertMemberDepsByDeclPrefix(t, a.Members, "method one", "method two")
	assertMemberDepsByDeclPrefix(t, b.Members, "method beta", "method alpha")
}

func TestAnalyzeClassesFromString_ExportDefaultAbstractClassIsIncluded(t *testing.T) {
	src := `export default abstract class C {}`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d (%#v)", len(classes), classes)
	}

	if classes[0].ClassName != "C" {
		t.Fatalf("expected class name C, got %q", classes[0].ClassName)
	}
}

func TestAnalyzeClassesFromReader_NilReaderReturnsError(t *testing.T) {
	classes, err := AnalyzeClassesFromReader(nil, 2, 2)
	if err == nil {
		t.Fatalf("expected error for nil reader")
	}
	if !strings.Contains(err.Error(), "reader is nil") {
		t.Fatalf("unexpected error: %v", err)
	}
	if classes != nil {
		t.Fatalf("expected nil classes on error, got %#v", classes)
	}
}

func TestAnalyzeClassesFromReader_PropagatesReadError(t *testing.T) {
	wantErr := errors.New("boom")
	_, err := AnalyzeClassesFromReader(failingReader{err: wantErr}, 2, 2)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected read error to propagate, got %v", err)
	}
}

func TestAnalyzeClassesFromReader_Success(t *testing.T) {
	src := "class C { m() {} }"
	classes, err := AnalyzeClassesFromReader(strings.NewReader(src), 2, 2)
	if err != nil {
		t.Fatalf("analyze classes from reader failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}
	if classes[0].ClassName != "C" {
		t.Fatalf("expected class name C, got %q", classes[0].ClassName)
	}
}

func TestAnalyzeClassesFromString_ReadonlyParameterPropertyCreatesField(t *testing.T) {
	src := `
	class TokenHolder {
	  constructor(readonly token: string) {}
	  use() {
	    return this.token;
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	c := classes[0]
	assertHasMemberDeclPrefix(t, c.Members, "field token")
	assertHasMemberDeclPrefix(t, c.Members, "constructor")
	assertHasMemberDeclPrefix(t, c.Members, "method use")

	assertMemberDepsByDeclPrefix(t, c.Members, "field token")
	assertMemberDepsByDeclPrefix(t, c.Members, "constructor", "field token")
	assertMemberDepsByDeclPrefix(t, c.Members, "method use", "field token")
}

func TestAnalyzeClassesFromString_OptionalMemberExpressionCreatesDependency(t *testing.T) {
	src := `
	class OptionalCallSite {
	  render() {}
	  run() {
	    this?.render();
	  }
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected 1 class analysis, got %d", len(classes))
	}

	assertMemberDepsByDeclPrefix(t, classes[0].Members, "method run", "method render")
}

func TestAnalyzeClassesFromString_AnonymousDefaultClassIsIgnored(t *testing.T) {
	src := `
	export default class {
	  x() {}
	}

	class Named {
	  y() {}
	}
	`

	classes, err := AnalyzeClassesFromString(src, 2, 2)
	if err != nil {
		t.Fatalf("analyze classes failed: %v", err)
	}
	if len(classes) != 1 {
		t.Fatalf("expected only named classes to be analyzed, got %d", len(classes))
	}
	if classes[0].ClassName != "Named" {
		t.Fatalf("expected class Named, got %q", classes[0].ClassName)
	}
}

func assertHasMemberDeclPrefix(t *testing.T, members []core.Entry, prefix string) {
	t.Helper()
	_ = findMemberByDeclPrefix(t, members, prefix)
}

func assertMemberDepsByDeclPrefix(t *testing.T, members []core.Entry, fromPrefix string, depPrefixes ...string) {
	t.Helper()

	from := findMemberByDeclPrefix(t, members, fromPrefix)
	actual := depDeclsForMembers(t, members, from)

	expected := make([]string, 0, len(depPrefixes))
	for _, depPrefix := range depPrefixes {
		dep := findMemberByDeclPrefix(t, members, depPrefix)
		expected = append(expected, dep.Decl)
	}
	sort.Strings(expected)

	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("deps mismatch for %q\nwant: %#v\ngot:  %#v", from.Decl, expected, actual)
	}
}

func findMemberByDeclPrefix(t *testing.T, members []core.Entry, prefix string) core.Entry {
	t.Helper()
	matches := make([]core.Entry, 0, 1)
	for _, e := range members {
		if len(e.Decl) >= len(prefix) && e.Decl[:len(prefix)] == prefix {
			matches = append(matches, e)
		}
	}

	if len(matches) == 0 {
		t.Fatalf("no member declaration found with prefix %q; members: %#v", prefix, members)
	}
	if len(matches) > 1 {
		t.Fatalf("ambiguous member declaration prefix %q; matches: %#v", prefix, matches)
	}
	return matches[0]
}

func depDeclsForMembers(t *testing.T, members []core.Entry, from core.Entry) []string {
	t.Helper()

	idToDecl := map[int]string{}
	for _, m := range members {
		idToDecl[m.Id] = m.Decl
	}

	deps := make([]string, 0, len(from.Deps))
	seen := map[string]struct{}{}
	for _, depID := range from.Deps {
		decl, ok := idToDecl[depID]
		if !ok {
			t.Fatalf("member %q has dependency on unknown id %d", from.Decl, depID)
		}
		if _, exists := seen[decl]; exists {
			continue
		}
		seen[decl] = struct{}{}
		deps = append(deps, decl)
	}
	sort.Strings(deps)
	return deps
}

func containsDeclPartition(candidates []core.Islands, expectedA []string, expectedB []string) bool {
	normalizeDecls(expectedA)
	normalizeDecls(expectedB)

	for _, candidate := range candidates {
		if len(candidate) != 2 {
			continue
		}
		a := declsOfGroup(candidate[0])
		b := declsOfGroup(candidate[1])
		if (reflect.DeepEqual(a, expectedA) && reflect.DeepEqual(b, expectedB)) ||
			(reflect.DeepEqual(a, expectedB) && reflect.DeepEqual(b, expectedA)) {
			return true
		}
	}
	return false
}

func declsOfGroup(group []core.Entry) []string {
	decls := make([]string, 0, len(group))
	for _, e := range group {
		decls = append(decls, e.Decl)
	}
	normalizeDecls(decls)
	return decls
}

func normalizeDecls(decls []string) {
	sort.Strings(decls)
}

func findClassByName(t *testing.T, classes []ClassAnalysis, name string) ClassAnalysis {
	t.Helper()
	for _, c := range classes {
		if c.ClassName == name {
			return c
		}
	}
	t.Fatalf("class %q not found in %#v", name, classes)
	return ClassAnalysis{}
}

type failingReader struct {
	err error
}

func (r failingReader) Read(_ []byte) (int, error) {
	if r.err == nil {
		return 0, io.EOF
	}
	return 0, r.err
}
