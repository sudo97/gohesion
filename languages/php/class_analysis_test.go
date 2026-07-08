package php

import (
	"reflect"
	"sort"
	"testing"

	"ts-cohesion/core"
)

func TestAnalyzeClassesFromString_BasicMemberGraph(t *testing.T) {
	src := `<?php
class FormController {
    private array $state = [];

    public function setError(string $message): void {
        $this->state = ['message' => $message];
        $this->render();
    }

    public function clearError(): void {
        $this->state = [];
        $this->render();
    }

    public function render(): void {}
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

	assertMemberDepsByDeclPrefix(t, c.Members, "field state")
	assertMemberDepsByDeclPrefix(t, c.Members, "method setError", "field state", "method render")
	assertMemberDepsByDeclPrefix(t, c.Members, "method clearError", "field state", "method render")
	assertMemberDepsByDeclPrefix(t, c.Members, "method render")

	if len(c.Islands) != 1 {
		t.Fatalf("expected 1 island inside class, got %d", len(c.Islands))
	}
}

func TestAnalyzeClassesFromString_ConstructorPropertyPromotionCreatesFields(t *testing.T) {
	src := `<?php
class UserController {
    public function __construct(
        private readonly UserService $service,
        private LoggerInterface $logger,
    ) {}

    public function __invoke(): void {
        $this->logger->info('ok');
        $this->service->list();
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
	assertHasMemberDeclPrefix(t, c.Members, "field service")
	assertHasMemberDeclPrefix(t, c.Members, "field logger")
	assertHasMemberDeclPrefix(t, c.Members, "constructor")
	assertHasMemberDeclPrefix(t, c.Members, "method __invoke")

	assertMemberDepsByDeclPrefix(t, c.Members, "constructor", "field logger", "field service")
	assertMemberDepsByDeclPrefix(t, c.Members, "method __invoke", "field logger", "field service")
}

func TestAnalyzeClassesFromString_StaticReferences(t *testing.T) {
	src := `<?php
class Slug {
    public static function normalize(string $input): string {
        return trim(strtolower($input));
    }

    public static function build(string $input): string {
        return self::normalize($input);
    }

    public function viaStatic(string $input): string {
        return static::normalize($input);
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
	assertHasMemberDeclPrefix(t, c.Members, "method viaStatic")

	assertMemberDepsByDeclPrefix(t, c.Members, "method normalize")
	assertMemberDepsByDeclPrefix(t, c.Members, "method build", "method normalize")
	assertMemberDepsByDeclPrefix(t, c.Members, "method viaStatic", "method normalize")
}

func TestAnalyzeClassesFromString_SharedExternalTypeReferencesConnectMembers(t *testing.T) {
	src := `<?php
class OrderItemService {
    public function createForOrder(Order $order): OrderItem {
        return new OrderItem($order, new Product());
    }

    public function describeStatus(OrderItem $orderItem): string {
        return (string) OrderItem::STATUS_SHIPPED;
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
	assertHasMemberDeclPrefix(t, c.Members, "method createForOrder")
	assertHasMemberDeclPrefix(t, c.Members, "method describeStatus")

	assertMemberDepsByDeclPrefix(t, c.Members, "method createForOrder", "method describeStatus")
	assertMemberDepsByDeclPrefix(t, c.Members, "method describeStatus", "method createForOrder")

	if len(c.Islands) != 1 {
		t.Fatalf("expected one island from shared external type usage, got %d", len(c.Islands))
	}
}

func TestAnalyzeClassesFromString_SharedParameterTypeAloneDoesNotConnectMembers(t *testing.T) {
	src := `<?php
class EngineHelper {
    public function normalize(Engine $engine): void {}
    public function render(Engine $engine): void {}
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
	assertMemberDepsByDeclPrefix(t, c.Members, "method normalize")
	assertMemberDepsByDeclPrefix(t, c.Members, "method render")
	if len(c.Islands) != 2 {
		t.Fatalf("expected 2 islands when only parameter type is shared, got %d", len(c.Islands))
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
