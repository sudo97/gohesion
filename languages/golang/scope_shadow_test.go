package golang

import "testing"

// Local bindings in Go are scoped to the block or statement that introduces them.
// Treating one as a shadow for a whole declaration drops real references to a
// package-level name of the same spelling, which surfaces as a phantom island.

func TestGoAnalyze_BareBlockShadowDoesNotHidePackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run() int {
	used := Limit
	{
		Limit := 99
		_ = Limit
	}
	return used
}
`))

	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Run", "Limit")
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_IfBlockShadowDoesNotHidePackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run(flag bool) int {
	if flag {
		Limit := 99
		return Limit
	}
	return Limit
}
`))

	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Run", "Limit")
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_IfInitShadowDoesNotHidePackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run(flag bool) int {
	if Limit := 99; flag {
		return Limit
	}
	return Limit
}
`))

	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Run", "Limit")
	assertIslandCount(t, entries, 1)
}

func TestGoAnalyze_ForBodyShadowDoesNotHidePackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run(n int) int {
	total := 0
	for i := 0; i < n; i++ {
		Limit := i
		total += Limit
	}
	return total + Limit
}
`))

	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Run", "Limit")
	assertIslandCount(t, entries, 1)
}

// Control: a shadow in the function's own statement list still shadows.
func TestGoAnalyze_FunctionBodyShadowStillHidesPackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run() int {
	Limit := 99
	return Limit
}
`))

	assertEntryCount(t, entries, 2)
	assertIslandCount(t, entries, 2)
}

// Control: a closure's own statement list is its own scope, so a shadow declared
// directly there still shadows.
func TestGoAnalyze_ClosureBodyShadowStillHidesPackageReference(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run() int {
	inner := func() int {
		Limit := 99
		return Limit
	}
	return inner()
}
`))

	assertEntryCount(t, entries, 2)
	assertIslandCount(t, entries, 2)
}

// Control: closure parameters shadow wherever the closure appears.
func TestGoAnalyze_ClosureParameterInsideBlockStillShadows(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

func Run(flag bool) int {
	if flag {
		inner := func(Limit int) int { return Limit }
		return inner(1)
	}
	return 0
}
`))

	assertEntryCount(t, entries, 2)
	assertIslandCount(t, entries, 2)
}

// Control: a package-level var initializer still links to what it references.
func TestGoAnalyze_PackageLevelVarSpecStillResolvesReferences(t *testing.T) {
	entries := analyzeGo(t, src("a.go", `package p

const Limit = 10

var Ceiling = Limit * 2
`))

	assertEntryCount(t, entries, 2)
	assertConnected(t, entries, "Ceiling", "Limit")
	assertIslandCount(t, entries, 1)
}
