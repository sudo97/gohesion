package typescript

import "testing"

func TestParseEntriesFromString_AssignmentStatementConnectsDeclarations(t *testing.T) {
	src := `
	let source = 0;
	let mirror = 0;

	mirror = source;
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "let source", "let mirror")
	assertDepsByDeclPrefix(t, entries, "let mirror", "let source")
}

func TestParseEntriesFromString_CallStatementConnectsArguments(t *testing.T) {
	src := `
	const email = "a@b.c";
	const password = "secret";

	login(email, password);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "const email", "const password")
	assertDepsByDeclPrefix(t, entries, "const password", "const email")
}

func TestParseEntriesFromString_CallStatementConnectsCalleeAndArguments(t *testing.T) {
	src := `
	import { api } from "./api";

	const email = "a@b.c";
	const password = "secret";

	api.login(email, password);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "import api", "const email", "const password")
	assertDepsByDeclPrefix(t, entries, "const email", "import api", "const password")
	assertDepsByDeclPrefix(t, entries, "const password", "import api", "const email")
}

func TestParseEntriesFromString_StatementCliqueSkipsCallbackParameters(t *testing.T) {
	src := `
	const items = [1, 2];
	const total = 0;
	const scale = 2;

	items.forEach((total) => total * scale);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	// `total` is shadowed by the callback parameter, so the statement connects
	// only `items` and `scale`.
	assertDepsByDeclPrefix(t, entries, "const items", "const scale")
	assertDepsByDeclPrefix(t, entries, "const scale", "const items")
	assertDepsByDeclPrefix(t, entries, "const total")
}

func TestParseEntriesFromString_SingleReferenceStatementAddsNoEdge(t *testing.T) {
	src := `
	const a = 1;
	const b = 2;

	console.log(a);
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "const a")
	assertDepsByDeclPrefix(t, entries, "const b")
}

func TestParseEntriesFromString_StatementInsideFunctionBodyAddsNoModuleEdge(t *testing.T) {
	src := `
	const a = 1;
	const b = 2;

	function unrelated() {
	  return 0;
	}
	`

	entries, err := ParseEntries(src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	assertDepsByDeclPrefix(t, entries, "const a")
	assertDepsByDeclPrefix(t, entries, "const b")
	assertDepsByDeclPrefix(t, entries, "function unrelated")
}
