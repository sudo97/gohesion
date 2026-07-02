# Haskell Cohesion Support Spec

## Purpose

This document specifies the plan for adding Haskell support to go-rough (`ts-cohesion` module) in a way that preserves the existing architecture and quality guarantees.

Primary goal: support `.hs` / `.lhs` files with meaningful module-level cohesion/island analysis using the same language-agnostic `core` algorithms.

---

## Context and constraints

The current architecture already separates language concerns from graph analysis:

- `core/` contains language-agnostic grouping/cohesion/seam logic.
- `frontend/` defines frontend interfaces and extension-based dispatch.
- `languages/<lang>/` contains parser/dependency extraction per language.

This means Haskell support should be implemented as a new frontend package, with no required algorithm changes in `core/`.

---

## Scope

### In scope (initial release)

- New `haskell` frontend package under `languages/haskell/`
- Extensions: `.hs`, `.lhs`
- Top-level declaration extraction
- Import extraction
- Name-based dependency resolution with local-scope filtering
- Registry integration in `main.go`
- Unit tests and integration tests
- README/Onboarding updates

### Out of scope (initial release)

- Cross-file/project symbol resolution
- Full type-checker-backed resolution
- Template Haskell semantics beyond parser robustness
- CPP-heavy semantic interpretation

---

## High-level design

### Frontend shape

Create `languages/haskell/` with at least:

- `frontend.go`
- `module_parser.go`
- `module_parser_test.go`

Implement:

- `frontend.Frontend` (required)
- `frontend.NestedUnitAnalyzer` (optional; probably deferred for v1)

### Data model mapping to `core.Entry`

Each extracted top-level entity becomes an `Entry`:

- `Id`: per-file unique numeric id
- `Decl`: readable label (`function f`, `data User`, `import Data.Text`, ...)
- `Line`, `Col`: source coordinates
- `Deps`: ids of referenced top-level entries/import entries

---

## Parsing strategy

## Phase 0 parser spike (required before full impl)

Before building full extraction logic:

1. Verify available Tree-sitter Haskell Go binding and import path.
2. Parse representative Haskell files and inspect concrete AST node kinds.
3. Record key node kinds used for:
   - top-level declarations
   - imports
   - identifier references
   - scope-forming constructs (`where`, `let`, lambdas, pattern binds, `do`)

Deliverable: a short internal note (or comments in parser file) mapping grammar node kinds to extraction logic.

---

## Extraction plan (v1)

### Top-level declarations

Extract at minimum:

- function/value bindings
- `type` aliases
- `data` declarations
- `newtype` declarations
- `class` declarations

Optional in v1.1:

- instances (as declarations)
- pattern synonyms

### Imports

Create import nodes for imported module symbols or module alias entries (based on practical AST support), consistent with current TS/Svelte model where imports can participate in islands.

### Dependency resolution

1. Build declaration name -> id index.
2. Collect identifier references per declaration body/signature.
3. Build local-binding set per declaration scope.
4. Exclude local names.
5. Resolve remaining references to known top-level declarations/import nodes.
6. Dedupe/sort dep ids for deterministic output.

---

## Scope rules (critical correctness)

Local names must not form module-level dependencies.

Handle locals from:

- function parameters
- lambda parameters
- `let ... in ...` bindings
- `where` clause bindings
- pattern matches (`case`, function equations)
- `do` notation binds

A name that is local in the current declaration should shadow same-named module-level declarations.

---

## TDD plan

## Phase 1: minimal vertical slice

Tests first:

1. parses `.hs` file with one import + one function
2. parses `.lhs` file dispatch via registry
3. simple connected example => 1 island

Then implement minimal parser to satisfy tests.

## Phase 2: dependency and scope correctness

Add tests:

1. dependency through function call (`b` depends on `a`)
2. local shadowing in function params
3. `let` local names excluded
4. `where` local names excluded
5. case/do bind locals excluded
6. type signature references connect to known type declarations

Implement resolver refinements to pass.

## Phase 3: language fidelity

Add tests for:

- qualified names (`M.f`)
- operator-style references where practical
- record/type constructor references

Implement only when test-backed.

## Phase 4: integration and docs

- add registry tests for `.hs` / `.lhs`
- add/expand fixtures
- update `README.md` and `ONBOARDING.md`
- run full `go test ./...`

---

## Proposed file changes

- `languages/haskell/frontend.go` (new)
- `languages/haskell/module_parser.go` (new)
- `languages/haskell/module_parser_test.go` (new)
- `main.go` (register frontend)
- `main_test.go` (registry/path coverage)
- `README.md` (supported languages/extensions)
- `ONBOARDING.md` (architecture and language section)

Potential dependency updates:

- `go.mod`
- `go.sum`

---

## Determinism and output expectations

Maintain existing project conventions:

- deterministic dep ordering
- deterministic group membership ordering
- stable behavior for tests/snapshots

No changes required to `core/` cohesion/island/seam algorithms.

---

## Acceptance criteria

1. `.hs` and `.lhs` are recognized and analyzed.
2. Typical Haskell module declarations/imports appear as entries.
3. Dependencies are reasonably accurate for common idiomatic code.
4. Local scope filtering prevents obvious false links.
5. New and existing test suites pass with `go test ./...`.
6. Documentation reflects supported language and known limitations.

---

## Risks and mitigations

### Risk: grammar/binding mismatch

Mitigation:

- perform parser spike first
- pin known-good version in `go.mod`

### Risk: false dependencies from poor scope handling

Mitigation:

- prioritize scope tests early (Phase 2)
- treat scope regressions as blocking

### Risk: under-modeling Haskell syntax variants

Mitigation:

- ship v1 with explicit limitations
- expand with focused tests from real-world files

---

## Implementation sequencing recommendation

1. Parser spike + AST node-kind map
2. Phase 1 minimal extractor
3. Phase 2 scope-correct resolver
4. Phase 3 fidelity improvements from real examples
5. Integration/docs + release readiness

This order minimizes rework and keeps progress measurable via tests.
