package typescript

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"ts-cohesion/core"
)

func TestParseEntriesFromString_TypeDefinitions(t *testing.T) {
	src := `
	type A = { value: number };
	type B = { a: A };
	type C = B | string;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "type A")
	assertHasDeclPrefix(t, entries, "type B")
	assertHasDeclPrefix(t, entries, "type C")

	assertDepsByDeclPrefix(t, entries, "type A")
	assertDepsByDeclPrefix(t, entries, "type B", "type A")
	assertDepsByDeclPrefix(t, entries, "type C", "type B")
}

func TestParseEntriesFromString_Functions(t *testing.T) {
	src := `
	type User = { id: string };

	function getUser(id: string): User {
	  return { id };
	}

	function printUser(u: User): void {
	  console.log(u.id);
	}

	function run(): void {
	  const u = getUser("42");
	  printUser(u);
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "type User")
	assertHasDeclPrefix(t, entries, "function getUser")
	assertHasDeclPrefix(t, entries, "function printUser")
	assertHasDeclPrefix(t, entries, "function run")

	assertDepsByDeclPrefix(t, entries, "type User")
	assertDepsByDeclPrefix(t, entries, "function getUser", "type User")
	assertDepsByDeclPrefix(t, entries, "function printUser", "type User")
	assertDepsByDeclPrefix(t, entries, "function run", "function getUser", "function printUser")
}

func TestParseEntriesFromString_Consts(t *testing.T) {
	src := `
	const BASE = 10;
	const LIMIT = BASE * 2;
	const ACTUAL = LIMIT + BASE;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const BASE")
	assertHasDeclPrefix(t, entries, "const LIMIT")
	assertHasDeclPrefix(t, entries, "const ACTUAL")

	assertDepsByDeclPrefix(t, entries, "const BASE")
	assertDepsByDeclPrefix(t, entries, "const LIMIT", "const BASE")
	assertDepsByDeclPrefix(t, entries, "const ACTUAL", "const BASE", "const LIMIT")
}

func TestParseEntriesFromString_KeyofTypeofParam_DoesNotHideModuleReference(t *testing.T) {
	src := `
	const serviceUrls = {
	  personnel: new Map<string, string>(),
	};

	function getServiceUrl(serviceType: keyof typeof serviceUrls, env: string): string {
	  const url = serviceUrls[serviceType].get(env);
	  if (!url) {
	    throw new Error(env);
	  }
	  return url;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const serviceUrls")
	assertHasDeclPrefix(t, entries, "function getServiceUrl")

	assertDepsByDeclPrefix(t, entries, "const serviceUrls")
	assertDepsByDeclPrefix(t, entries, "function getServiceUrl", "const serviceUrls")
}

func TestParseEntriesFromString_ClassesModuleLevelOnly(t *testing.T) {
	src := `
	type UserId = string;

	class UserRepo {
	  find(id: UserId): UserId {
	    return id;
	  }
	}

	class Service {
	  constructor(private repo: UserRepo) {}
	  get(id: UserId): UserId {
	    return this.repo.find(id);
	  }
	}

	const repo = new UserRepo();
	const service = new Service(repo);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	// Module-level declarations only. Methods should not be separate entries.
	if len(entries) != 5 {
		t.Fatalf("expected exactly 5 module-level entries, got %d (%#v)", len(entries), entries)
	}

	assertHasDeclPrefix(t, entries, "type UserId")
	assertHasDeclPrefix(t, entries, "class UserRepo")
	assertHasDeclPrefix(t, entries, "class Service")
	assertHasDeclPrefix(t, entries, "const repo")
	assertHasDeclPrefix(t, entries, "const service")

	assertDepsByDeclPrefix(t, entries, "type UserId")
	assertDepsByDeclPrefix(t, entries, "class UserRepo", "type UserId")
	assertDepsByDeclPrefix(t, entries, "class Service", "class UserRepo", "type UserId")
	assertDepsByDeclPrefix(t, entries, "const repo", "class UserRepo")
	assertDepsByDeclPrefix(t, entries, "const service", "class Service", "const repo")
}

func TestParseEntriesFromString_ExportedDeclarationsAreIncluded(t *testing.T) {
	src := `
	export const A = 1;
	const B = A + 1;
	export const C = () => B;
	export interface I {
	  x: string;
	}
	export const D = (v: I): I => v;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const A")
	assertHasDeclPrefix(t, entries, "const B")
	assertHasDeclPrefix(t, entries, "const C")
	assertHasDeclPrefix(t, entries, "interface I")
	assertHasDeclPrefix(t, entries, "const D")

	assertDepsByDeclPrefix(t, entries, "const A")
	assertDepsByDeclPrefix(t, entries, "const B", "const A")
	assertDepsByDeclPrefix(t, entries, "const C", "const B")
	assertDepsByDeclPrefix(t, entries, "interface I")
	assertDepsByDeclPrefix(t, entries, "const D", "interface I")
}

func TestParseEntriesFromString_ExportDefaultAbstractClassIsIncluded(t *testing.T) {
	src := `export default abstract class C {}`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d (%#v)", len(entries), entries)
	}

	assertHasDeclPrefix(t, entries, "class C")
	assertDepsByDeclPrefix(t, entries, "class C")
}

func TestParseEntriesFromString_EnumsAreIncluded(t *testing.T) {
	src := `
	export enum Status {
	  Open = 'open',
	  Closed = 'closed',
	}

	export const DEFAULT_STATUS = Status.Open;
	export const isOpen = (value: Status): boolean => value === Status.Open;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "enum Status")
	assertHasDeclPrefix(t, entries, "const DEFAULT_STATUS")
	assertHasDeclPrefix(t, entries, "const isOpen")

	assertDepsByDeclPrefix(t, entries, "enum Status")
	assertDepsByDeclPrefix(t, entries, "const DEFAULT_STATUS", "enum Status")
	assertDepsByDeclPrefix(t, entries, "const isOpen", "enum Status")
}

func TestParseEntriesFromString_ConstDestructuringCreatesDistinctEntries(t *testing.T) {
	src := `
	const [getTheme, setTheme] = createContext();
	const useBoth = () => {
	  getTheme();
	  setTheme('x');
	};
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const getTheme")
	assertHasDeclPrefix(t, entries, "const setTheme")
	assertHasDeclPrefix(t, entries, "const useBoth")

	assertDepsByDeclPrefix(t, entries, "const getTheme")
	assertDepsByDeclPrefix(t, entries, "const setTheme")
	assertDepsByDeclPrefix(t, entries, "const useBoth", "const getTheme", "const setTheme")
}

func TestParseEntriesFromString_ImportedSymbolsAreNodesForCohesion(t *testing.T) {
	src := `
	import type { List, Nil, Cons } from './list';

	export const head = <T>(xs: List<T>): T => {
	  if ((xs as Nil).Nil) throw new Error('no head');
	  return (xs as Cons<T>).head;
	};

	export const append = <T>(xs: List<T>, val: T): List<T> => Cons(val, xs);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import List")
	assertHasDeclPrefix(t, entries, "import Nil")
	assertHasDeclPrefix(t, entries, "import Cons")
	assertHasDeclPrefix(t, entries, "const head")
	assertHasDeclPrefix(t, entries, "const append")

	assertDepsByDeclPrefix(t, entries, "const head", "import List", "import Nil", "import Cons")
	assertDepsByDeclPrefix(t, entries, "const append", "import List", "import Cons")
}

func TestParseEntriesFromString_ValueImportsDefaultNamedNamespace(t *testing.T) {
	src := `
	import ListDefault, { Cons, Nil as N } from './list';
	import * as ListNS from './listns';

	const mk = (x: number) => Cons(x, ListDefault.empty());
	const isNil = (value: unknown) => value instanceof N;
	const viaNS = () => ListNS.make();
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import ListDefault")
	assertHasDeclPrefix(t, entries, "import Cons")
	assertHasDeclPrefix(t, entries, "import N")
	assertHasDeclPrefix(t, entries, "import ListNS")

	assertDepsByDeclPrefix(t, entries, "const mk", "import Cons", "import ListDefault")
	assertDepsByDeclPrefix(t, entries, "const isNil", "import N")
	assertDepsByDeclPrefix(t, entries, "const viaNS", "import ListNS")
}

func TestParseEntriesFromString_TSXComponentRendersAnother_ComponentCohesion(t *testing.T) {
	src := `
	const Child = () => <span>Child</span>;
	const Parent = () => <div><Child /></div>;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const Child")
	assertHasDeclPrefix(t, entries, "const Parent")
	assertDepsByDeclPrefix(t, entries, "const Child")
	assertDepsByDeclPrefix(t, entries, "const Parent", "const Child")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected one island for connected TSX components, got %d", len(islands))
	}
	if islands.Cohesion() != 1 {
		t.Fatalf("expected cohesion 1 for two connected components, got %f", islands.Cohesion())
	}
}

func TestParseEntriesFromString_SideEffectImportDoesNotCreateDeclarationNode(t *testing.T) {
	src := `
	import './polyfill';
	const run = () => 1;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const run")
	assertNoDeclPrefix(t, entries, "import ")
}

func TestParseEntriesFromString_LetDeclarationsAreIncluded(t *testing.T) {
	src := `
	let A = 1;
	let B = A + 1;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "let A")
	assertHasDeclPrefix(t, entries, "let B")
	assertDepsByDeclPrefix(t, entries, "let A")
	assertDepsByDeclPrefix(t, entries, "let B", "let A")
}

func TestParseEntriesFromString_OptionalAndRestParamsAreLocalBindings(t *testing.T) {
	src := `
	const external = 10;
	const sum = (x?: number, ...rest: number[]) => {
	  const local = x ?? 0;
	  return external + local + rest.length;
	};
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const external")
	assertHasDeclPrefix(t, entries, "const sum")
	assertDepsByDeclPrefix(t, entries, "const sum", "const external")
}

func TestParseEntriesFromString_ClassReadonlyParameterShadowsModuleName(t *testing.T) {
	src := `
	const token = 'module';

	class Holder {
	  constructor(readonly token: string) {}

	  use() {
	    return this.token;
	  }
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const token")
	assertHasDeclPrefix(t, entries, "class Holder")
	assertDepsByDeclPrefix(t, entries, "class Holder")
}

func assertHasDeclPrefix(t *testing.T, entries []core.Entry, prefix string) {
	t.Helper()
	_ = findEntryByDeclPrefix(t, entries, prefix)
}

func assertNoDeclPrefix(t *testing.T, entries []core.Entry, prefix string) {
	t.Helper()
	for _, e := range entries {
		if strings.HasPrefix(e.Decl, prefix) {
			t.Fatalf("did not expect declaration with prefix %q; found %q in %#v", prefix, e.Decl, entries)
		}
	}
}

func assertDepsByDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, depPrefixes ...string) {
	t.Helper()

	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	actualDeps := depDeclsForEntry(t, entries, from)

	expected := make([]string, 0, len(depPrefixes))
	for _, depPrefix := range depPrefixes {
		depEntry := findEntryByDeclPrefix(t, entries, depPrefix)
		expected = append(expected, depEntry.Decl)
	}
	sort.Strings(expected)

	if !reflect.DeepEqual(expected, actualDeps) {
		t.Fatalf("deps mismatch for %q\nwant: %#v\ngot:  %#v", from.Decl, expected, actualDeps)
	}
}

func findEntryByDeclPrefix(t *testing.T, entries []core.Entry, prefix string) core.Entry {
	t.Helper()
	matches := make([]core.Entry, 0, 1)
	for _, e := range entries {
		if strings.HasPrefix(e.Decl, prefix) {
			matches = append(matches, e)
		}
	}

	if len(matches) == 0 {
		t.Fatalf("no declaration found with prefix %q; entries: %#v", prefix, entries)
	}
	if len(matches) > 1 {
		t.Fatalf("ambiguous declaration prefix %q; matches: %#v", prefix, matches)
	}
	return matches[0]
}

func depDeclsForEntry(t *testing.T, entries []core.Entry, from core.Entry) []string {
	t.Helper()

	idToDecl := map[int]string{}
	for _, e := range entries {
		idToDecl[e.Id] = e.Decl
	}

	seen := map[string]struct{}{}
	for _, depID := range from.Deps {
		depDecl, ok := idToDecl[depID]
		if !ok {
			t.Fatalf("entry %q has dependency on unknown id %d", from.Decl, depID)
		}
		seen[depDecl] = struct{}{}
	}

	deps := make([]string, 0, len(seen))
	for decl := range seen {
		deps = append(deps, decl)
	}
	sort.Strings(deps)
	return deps
}

func entryModel(entries []core.Entry) map[string][]string {
	idToDecl := map[int]string{}
	for _, e := range entries {
		idToDecl[e.Id] = e.Decl
	}

	model := map[string][]string{}
	for _, e := range entries {
		depSet := map[string]struct{}{}
		for _, depID := range e.Deps {
			if decl, ok := idToDecl[depID]; ok {
				depSet[decl] = struct{}{}
			}
		}
		deps := make([]string, 0, len(depSet))
		for dep := range depSet {
			deps = append(deps, dep)
		}
		sort.Strings(deps)
		model[e.Decl] = deps
	}
	return model
}
