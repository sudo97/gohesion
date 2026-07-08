package php

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"ts-cohesion/core"
)

func TestParseEntriesFromString_SymfonyControllerImportsAttributesAndDeps(t *testing.T) {
	src := `<?php
namespace App\Controller {
    use App\Service\UserService;
    use Symfony\Component\Routing\Attribute\Route;

    class UserController {
        public function __construct(private readonly UserService $service) {}

        #[Route('/users')]
        public function __invoke(): void {
            $this->service->list();
        }
    }

    function run(UserController $controller): void {
        $controller();
    }
}
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import UserService")
	assertHasDeclPrefix(t, entries, "import Route")
	assertHasDeclPrefix(t, entries, "class UserController")
	assertHasDeclPrefix(t, entries, "function run")

	assertDepsByDeclPrefix(t, entries, "import UserService")
	assertDepsByDeclPrefix(t, entries, "import Route")
	assertDepsByDeclPrefix(t, entries, "class UserController", "import Route", "import UserService")
	assertDepsByDeclPrefix(t, entries, "function run", "class UserController")
}

func TestParseEntriesFromString_UseAliasesAndGroupUse(t *testing.T) {
	src := `<?php
use Symfony\Component\HttpFoundation\{Request, Response as HttpResponse};
use Symfony\Component\Routing\Attribute\Route as HttpRoute;

function handle(Request $request): HttpResponse {
    return new HttpResponse();
}

#[HttpRoute('/ping')]
function ping(): string {
    return 'pong';
}
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import Request")
	assertHasDeclPrefix(t, entries, "import HttpResponse")
	assertHasDeclPrefix(t, entries, "import HttpRoute")
	assertHasDeclPrefix(t, entries, "function handle")
	assertHasDeclPrefix(t, entries, "function ping")

	assertDepsByDeclPrefix(t, entries, "function handle", "import HttpResponse", "import Request")
	assertDepsByDeclPrefix(t, entries, "function ping", "import HttpRoute")
}

func TestParseEntriesFromString_DocblockReferencesLinkImports(t *testing.T) {
	src := `<?php
use Doctrine\Common\Collections\ArrayCollection;
use App\Service\AbstractProvider;
use App\Entity\Item;

/**
 * @phpstan-import-type ProviderData from AbstractProvider
 * @phpstan-import-type ItemData from Item
 */
class ExampleService {
    /** @var ArrayCollection<int, string> $items */
    private array $items = [];
}
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "import ArrayCollection")
	assertHasDeclPrefix(t, entries, "import AbstractProvider")
	assertHasDeclPrefix(t, entries, "import Item")
	assertHasDeclPrefix(t, entries, "class ExampleService")

	assertDepsByDeclPrefix(t, entries, "class ExampleService", "import AbstractProvider", "import ArrayCollection", "import Item")
}

func TestParseEntriesFromString_ConstDeclarations(t *testing.T) {
	src := `<?php
const BASE = 10;
const LIMIT = BASE + 2;
`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertHasDeclPrefix(t, entries, "const BASE")
	assertHasDeclPrefix(t, entries, "const LIMIT")

	assertDepsByDeclPrefix(t, entries, "const BASE")
	assertDepsByDeclPrefix(t, entries, "const LIMIT", "const BASE")
}

func assertHasDeclPrefix(t *testing.T, entries []core.Entry, prefix string) {
	t.Helper()
	_ = findEntryByDeclPrefix(t, entries, prefix)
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
	deps := make([]string, 0, len(from.Deps))
	for _, depID := range from.Deps {
		decl, ok := idToDecl[depID]
		if !ok {
			t.Fatalf("entry %q depends on unknown id %d", from.Decl, depID)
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
