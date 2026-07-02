# go-rough Onboarding

This document explains the current structure of the project, main data types, implemented algorithms, and the development process we follow.

---

## 1. What this project does

`ts-cohesion` analyzes TypeScript source and builds dependency graphs to answer:

1. **Module-level cohesion**
   - How declarations in a file form islands (connected components)
2. **Weak links / seams**
   - Where a small cut (1-2 edges by default) can split a graph into meaningful parts
3. **Class-level cohesion/seams**
   - Same analysis but inside each class (member graph)

The tool supports both:

- human-readable ASCII output
- machine-readable JSON output

---

## 2. Project layout

- `main.go`
  - CLI entry point
  - reads file input
  - runs module + class analysis
  - formats JSON/ASCII output

- `parser.go`
  - parses TS/TSX source (tree-sitter)
  - extracts module-level `[]Entry`
  - resolves declaration dependencies
  - supports declarations and imports used in tests

- `islands.go`
  - graph grouping into connected components (Union-Find)
  - cohesion metric on groups

- `seams.go`
  - seam detection (`FindEdgeSeams`) via small edge cuts
  - articulation points (`FindArticulationPoints`)

- `class_analysis.go`
  - extracts class members into entries
  - resolves member-to-member deps (`this.member`, `ClassName.member`)
  - handles constructor parameter properties as fields
  - runs islands/seams per class

- `*_test.go`
  - behavior tests for each subsystem
  - tests are the primary spec

- `generate_report.sh`
  - batch-run analyzer over directory tree of `.ts` files
  - writes combined `report` file

- `README.md`
  - usage docs and mutation testing usage

---

## 3. Core data types

### 3.1 `Entry` (`islands.go`)

```go
type Entry struct {
    Id   int
    Decl string
    Line int
    Col  int
    Deps []int
}
```

- `Id`: unique declaration/member node id in current graph
- `Decl`: label (`const X`, `type Y`, `method foo`, `field bar`, `import Baz`, ...)
- `Line`,`Col`: source location of declaration
- `Deps`: ids of nodes this node depends on

### 3.2 `Islands`

```go
type Islands [][]Entry
```

- each inner slice is one connected component (island)

### 3.3 Class analysis types (`class_analysis.go`)

```go
type ClassAnalysis struct {
    ClassName string
    Members   []Entry
    Islands   Islands
    Seams     []Islands
}
```

- `Members`: class graph nodes as `Entry`
- `Islands`: connected components in class graph
- `Seams`: candidate 2-way partitions found by edge-cut analysis

### 3.4 Output DTOs (`main.go`)

- `outputMember`, `outputCutEdge`, `outputSeam`, `outputGroup`, `outputClass`, `analysisOutput`
- these are serialized to JSON and rendered in ASCII tables

---

## 4. Implemented algorithms

## 4.1 Parsing and dependency extraction

Parser uses tree-sitter TypeScript grammar (`LanguageTSX`).

### Module-level extraction (`parser.go`)

Current top-level extraction includes:

- `type_alias_declaration` -> `type X`
- `interface_declaration` -> `interface X`
- `enum_declaration` -> `enum X`
- `function_declaration` -> `function X`
- `class_declaration` -> `class X`
- `lexical_declaration` (`const`) -> `const X`
  - supports destructuring (`const [a,b]`, `const {a,b}` => separate entries)
- `import_statement`
  - default/named/namespace imports (aliases included)
  - imported symbols become nodes (`import Foo`)

Dependency resolution:

- collect identifiers/type_identifiers used in declaration scope
- remove local bindings (params/local vars)
- map remaining names to known declarations/imports
- produce `Deps` as sorted unique ids

### Class-level extraction (`class_analysis.go`)

Members extracted from class body:

- methods (including constructor)
- fields/properties
- constructor parameter properties (`private/readonly ...`) as synthetic fields

Class member dependencies:

- references from `this.member`
- references from `ClassName.member` (static access)
- constructor implicitly depends on its parameter-property fields

Then class member graph is analyzed with same islands/seams logic.

---

## 4.2 Island detection (connected components)

`GroupIslands(entries)` uses Union-Find (Disjoint Set Union):

- parent + rank arrays
- path compression + union by rank
- unions by dependency links
- outputs stable group order by first-seen root

Complexity: near-linear in practice.

---

## 4.3 Cohesion metric

`Islands.Cohesion()` computes:

`cohesion = Σ (|group_i| / total)^2`

Interpretation:

- `1.0` if all nodes are in one island
- lower when split into multiple similarly-sized groups
- size-aware (unbalanced splits retain higher cohesion than balanced splits)

---

## 4.4 Seam detection (`FindEdgeSeams`)

Purpose:

- find weak links where removing small number of edges splits graph

Approach:

1. build undirected projection of dependency graph
2. per connected component, enumerate edge combinations of size `k=1..maxCutSize`
3. remove candidate edges and recompute components
4. keep candidates that:
   - split into exactly 2 components
   - both sides satisfy `minClusterSize`
5. deduplicate partitions

Output seam is represented as `Islands` with exactly two groups.

---

## 4.5 Articulation points

`FindArticulationPoints` uses DFS low-link (Tarjan-style) on undirected graph to detect nodes whose removal disconnects component.

Used as optional gateway indicator.

---

## 5. CLI behavior

Main command:

```sh
go run . [flags] <path-to-typescript-file>
```

Key flags:

- `--json` -> JSON output
- `-max-cut` (default `2`)
- `-min-cluster` (default `3`)
- `-table-max-col` (ASCII wrapping width; `0` disables wrapping)

JSON includes:

- module-level: `numGroups`, `cohesion`, `groups[]` (members + seams)
- class-level: `classes[]` each with own `numGroups`, `cohesion`, `groups[]`

---

## 6. Development process we follow

We use an iterative, test-first workflow.

### 6.1 TDD-first for new behavior

Typical sequence:

1. add test describing desired behavior
2. run tests and confirm failure (red)
3. implement minimal behavior
4. run tests and confirm pass (green)
5. refactor while keeping tests green

This has been used for:

- seam detection
- class analysis
- static member support
- constructor parameter properties
- import-as-node support
- destructuring support

### 6.2 Mutation testing for test quality

Tool: Gremlins

Run:

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```

Targets:

- prefer 0 lived mutants
- prefer 0 not-covered mutants in core logic

### 6.3 Code health checks

CodeScene is used to identify maintainability hotspots and guide refactoring.

### 6.4 Validation before finishing work

At minimum:

```sh
go test ./...
```

When relevant:

- run analyzer command on real files
- verify output structure and semantics manually

---

## 7. Current assumptions and limitations

- Analysis is per file input (single-file CLI invocation)
- Graph semantics are name-based within analyzed scope
- Class-level v1 focuses on explicit references (`this.*`, `ClassName.*`)
- No full TypeScript type-checker symbol resolution yet
- Seams are edge-cut based and may still need domain filtering in some codebases

---

## 8. Quick start for contributors

1. Read `README.md` for CLI usage
2. Read tests matching your area (`parser_test.go`, `class_analysis_test.go`, `seams_test.go`)
3. Implement via TDD (add/adjust tests first)
4. Run:

```sh
go test ./...
```

5. Optionally run mutation checks:

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```

---

## 9. Suggested next improvements

- richer symbol resolution (reduce name-collision false links)
- optional edge direction display in seam cut edges
- optional filtering/ranking of seams by score
- coupling-analysis mode based on `CouplingMetricsSpec.md`
- editor/protocol integration (MCP/LSP) when needed
