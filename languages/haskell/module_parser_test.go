package haskell

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"ts-cohesion/core"
)

func TestParseEntriesFromString_ImportAndFunction(t *testing.T) {
	src := `
import Data.Text (pack)

render = pack "hello"
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import pack")
	assertHasDeclPrefix(t, entries, "function render")
	assertDepsByDeclPrefix(t, entries, "function render", "import pack")
}

func TestParseEntriesFromString_StandaloneModuleImportDoesNotCreateImportNode(t *testing.T) {
	src := `
import OtherModule

function1 arg = somethingFromOtherModule arg arg
function2 arg = somethingFromOtherModule arg arg
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertNoDeclPrefix(t, entries, "import OtherModule")
	assertHasDeclPrefix(t, entries, "external somethingFromOtherModule")
	assertDepsByDeclPrefix(t, entries, "function function1", "external somethingFromOtherModule")
	assertDepsByDeclPrefix(t, entries, "function function2", "external somethingFromOtherModule")
}

func TestParseEntriesFromString_SimpleConnectedModule_HasSingleIsland(t *testing.T) {
	src := `
a = 1
b = a
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function a")
	assertHasDeclPrefix(t, entries, "function b")
	assertDepsByDeclPrefix(t, entries, "function a")
	assertDepsByDeclPrefix(t, entries, "function b", "function a")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected one island for connected declarations, got %d", len(islands))
	}
	if islands.Cohesion() != 1 {
		t.Fatalf("expected cohesion 1 for connected declarations, got %f", islands.Cohesion())
	}
}

func TestParseEntriesFromString_FunctionParamShadowsModuleDeclaration(t *testing.T) {
	src := `
a = 1
b a = a + 1
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function a")
	assertHasDeclPrefix(t, entries, "function b")
	assertDepsByDeclPrefix(t, entries, "function b")
}

func TestParseEntriesFromString_LetLocalShadowsModuleDeclaration(t *testing.T) {
	src := `
a = 1
b = let a = 2 in a
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function a")
	assertHasDeclPrefix(t, entries, "function b")
	assertDepsByDeclPrefix(t, entries, "function b")
}

func TestParseEntriesFromString_WhereLocalShadowsModuleDeclaration(t *testing.T) {
	src := `
a = 1
b = a + 1
  where
    a = 2
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function a")
	assertHasDeclPrefix(t, entries, "function b")
	assertDepsByDeclPrefix(t, entries, "function b")
}

func TestParseEntriesFromString_CaseAndDoBindLocalsDoNotLinkModuleDeclarations(t *testing.T) {
	src := `
a = 1

fromCase m = case m of
  Just a -> a
  Nothing -> 0

fromDo action = do
  a <- action
  pure a
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function a")
	assertHasDeclPrefix(t, entries, "function fromCase")
	assertHasDeclPrefix(t, entries, "function fromDo")
	assertNoDeclPrefix(t, entries, "external Just")
	assertNoDeclPrefix(t, entries, "external Nothing")
	assertDepsByDeclPrefix(t, entries, "function fromCase")
	assertDepsByDeclPrefix(t, entries, "function fromDo")
}

func TestParseEntriesFromString_TypeSignatureReferencesConnectToKnownDeclarations(t *testing.T) {
	src := `
data User = User
newtype UserId = UserId Int
type Name = String

makeUser :: UserId -> Name -> User
makeUser _ _ = User
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "data User")
	assertHasDeclPrefix(t, entries, "newtype UserId")
	assertHasDeclPrefix(t, entries, "type Name")
	assertHasDeclPrefix(t, entries, "function makeUser")
	assertDepsByDeclPrefix(t, entries, "function makeUser", "data User", "newtype UserId", "type Name")
}

func TestParseEntriesFromString_QualifiedReferenceDependsOnImportAlias(t *testing.T) {
	src := `
import qualified Data.Text as T

render = T.pack "hello"
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import T")
	assertHasDeclPrefix(t, entries, "function render")
	assertDepsByDeclPrefix(t, entries, "function render", "import T")
}

func TestParseEntriesFromString_InstanceDeclarationLinksImportedClassAndDataType(t *testing.T) {
	src := `
import Control.Exception (Exception)

data ParseError = ParseError

instance Exception ParseError
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import Exception")
	assertHasDeclPrefix(t, entries, "data ParseError")
	assertHasDeclPrefix(t, entries, "instance ")
	assertDepsByDeclPrefix(t, entries, "instance ", "import Exception", "data ParseError")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected one island for import/data/instance chain, got %d", len(islands))
	}
}

func TestParseEntriesFromString_QualifiedClassInInstanceHeadDependsOnQualifiedImport(t *testing.T) {
	src := `
import qualified Data.Semigroup as Semigroup

data P = P

instance Semigroup.Semigroup P where
  (<>) = undefined
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import Semigroup")
	assertHasDeclPrefix(t, entries, "data P")
	assertHasDeclPrefix(t, entries, "instance ")
	assertDepsByDeclPrefix(t, entries, "instance ", "import Semigroup", "data P")
}

func TestParseEntriesFromString_WildcardClassImportMethodsRemainUnresolvedWithoutTypeInfo(t *testing.T) {
	src := `
import Control.DeepSeq (NFData(..))

onError err = seq (rnf (show err)) "error"
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import NFData")
	assertHasDeclPrefix(t, entries, "function onError")
	assertHasDeclPrefix(t, entries, "external rnf")
	assertDepContainsByDeclPrefix(t, entries, "function onError", "external rnf")
	assertDepNotContainsByDeclPrefix(t, entries, "function onError", "import NFData")
}

func TestParseEntriesFromString_ExplicitChildrenImportLinksChildSymbolToParentImport(t *testing.T) {
	src := `
import M (T(C1, C2))

use1 = C1
use2 = C2
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import T")
	assertHasDeclPrefix(t, entries, "function use1")
	assertHasDeclPrefix(t, entries, "function use2")
	assertNoDeclPrefix(t, entries, "external C1")
	assertNoDeclPrefix(t, entries, "external C2")
	assertDepsByDeclPrefix(t, entries, "function use1", "import T")
	assertDepsByDeclPrefix(t, entries, "function use2", "import T")
}

func TestParseEntriesFromString_QualifiedImportWithExplicitListUsesAliasAsDependency(t *testing.T) {
	src := `
import qualified Control.Applicative as A (Alternative(..), liftA2)

combine = A.liftA2 (+) (Just 1) (Just 2)
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import A")
	assertHasDeclPrefix(t, entries, "function combine")
	assertDepContainsByDeclPrefix(t, entries, "function combine", "import A")
	assertNoDeclPrefix(t, entries, "import Alternative")
	assertNoDeclPrefix(t, entries, "import liftA2")
}

func TestParseEntriesFromString_OperatorStyleReferenceLinksToTopLevelOperatorDeclaration(t *testing.T) {
	src := `
(<+>) x y = x + y
combine a b = a <+> b
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function <+>")
	assertHasDeclPrefix(t, entries, "function combine")
	assertDepsByDeclPrefix(t, entries, "function combine", "function <+>")
}

func TestParseEntriesFromString_RecordConstructorReferencesLinkToDataDeclaration(t *testing.T) {
	src := `
type Name = String
data User = User { userName :: Name }

mkUser :: Name -> User
mkUser name = User { userName = name }
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "type Name")
	assertHasDeclPrefix(t, entries, "data User")
	assertHasDeclPrefix(t, entries, "function mkUser")
	assertDepsByDeclPrefix(t, entries, "function mkUser", "data User", "type Name")
}

func TestParseEntriesFromString_UnresolvedSharedNameConnectsFunctionsViaExternalNode(t *testing.T) {
	src := `
function1 arg = somethingFromOtherModule arg arg
function2 arg = somethingFromOtherModule arg arg
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "external somethingFromOtherModule")
	assertDepsByDeclPrefix(t, entries, "function function1", "external somethingFromOtherModule")
	assertDepsByDeclPrefix(t, entries, "function function2", "external somethingFromOtherModule")

	islands := core.GroupIslands(entries)
	if len(islands) != 1 {
		t.Fatalf("expected one island when two functions share same unresolved dependency, got %d", len(islands))
	}
}

func TestParseEntriesFromString_DifferentUnresolvedNamesDoNotConnectFunctions(t *testing.T) {
	src := `
function1 arg = fromModuleA arg
function2 arg = fromModuleB arg
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "external fromModuleA")
	assertHasDeclPrefix(t, entries, "external fromModuleB")
	assertDepsByDeclPrefix(t, entries, "function function1", "external fromModuleA")
	assertDepsByDeclPrefix(t, entries, "function function2", "external fromModuleB")

	islands := core.GroupIslands(entries)
	if len(islands) != 2 {
		t.Fatalf("expected two islands when unresolved dependencies differ, got %d", len(islands))
	}
}

func TestParseEntriesFromString_PreludeConstructorsAndTypesDoNotCreateExternalNodes(t *testing.T) {
	src := `
fromMaybe m = case m of
  Just x -> x
  Nothing -> 0

flag = True

plusOne :: Int -> Int
plusOne x = x + 1
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "function fromMaybe")
	assertHasDeclPrefix(t, entries, "function flag")
	assertHasDeclPrefix(t, entries, "function plusOne")
	assertNoDeclPrefix(t, entries, "external Just")
	assertNoDeclPrefix(t, entries, "external Nothing")
	assertNoDeclPrefix(t, entries, "external True")
	assertNoDeclPrefix(t, entries, "external Int")
}

func TestParseEntriesFromString_LocalShadowingDoesNotCreateExternalDependency(t *testing.T) {
	src := `
something = 1
f something = something
g = something
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertNoDeclPrefix(t, entries, "external something")
	assertDepsByDeclPrefix(t, entries, "function f")
	assertDepsByDeclPrefix(t, entries, "function g", "function something")
}

func TestParseEntriesFromString_TypeParameterIsLocalBinding_NotExternal(t *testing.T) {
	src := `
type GraphM a = ExceptT String IO a

runGraph :: GraphM Int -> GraphM Int
runGraph x = x
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "type GraphM")
	assertHasDeclPrefix(t, entries, "function runGraph")
	assertNoDeclPrefix(t, entries, "external Int")
	assertNoDeclPrefix(t, entries, "external a")
	assertDepsByDeclPrefix(t, entries, "function runGraph", "type GraphM")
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

func assertDepContainsByDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, depPrefixes ...string) {
	t.Helper()

	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	actualDeps := depDeclsForEntry(t, entries, from)
	actualSet := map[string]struct{}{}
	for _, dep := range actualDeps {
		actualSet[dep] = struct{}{}
	}

	for _, depPrefix := range depPrefixes {
		depEntry := findEntryByDeclPrefix(t, entries, depPrefix)
		if _, ok := actualSet[depEntry.Decl]; !ok {
			t.Fatalf("expected dependency for %q to contain %q; got %#v", from.Decl, depEntry.Decl, actualDeps)
		}
	}
}

func assertDepNotContainsByDeclPrefix(t *testing.T, entries []core.Entry, fromPrefix string, depPrefix string) {
	t.Helper()

	from := findEntryByDeclPrefix(t, entries, fromPrefix)
	actualDeps := depDeclsForEntry(t, entries, from)
	depEntry := findEntryByDeclPrefix(t, entries, depPrefix)
	for _, dep := range actualDeps {
		if dep == depEntry.Decl {
			t.Fatalf("expected dependency for %q not to contain %q; got %#v", from.Decl, depEntry.Decl, actualDeps)
		}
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
