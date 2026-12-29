# gohesion Onboarding

This document describes the **current** codebase layout and architecture of gohesion.

---

## 1) What the project does

gohesion analyzes TypeScript/TSX, Svelte, PHP, Haskell, and Go source and produces dependency-graph insights at two levels:

1. **Module level**
   - declarations/imports become graph nodes (`Entry`)
   - dependency references become edges (`Deps`)
   - nodes are grouped into connected components (**islands**)
   - weak bridges are detected as small edge cuts (**seams**)

2. **Class level**
   - class members become nodes
   - member references (`this.x`, `ClassName.x`) become edges
   - islands/cohesion/seams are computed per class

Go is **package-level only** (no class level): a Go module is a whole package (all `.go` files in a directory), nodes are the package-level declarations, and edges connect a declaration to another package-level declaration it names — plus every method to its receiver type. Imports are not nodes, so cross-package references drop out.

Outputs are available as:

- ASCII tables (default)
- JSON (`--json`)

---

## 2) Project layout (current)

```text
.
├── main.go
├── core/
│   ├── entry.go
│   ├── islands.go
│   └── seams.go
├── frontend/
│   ├── interface.go
│   └── registry.go
├── languages/
│   ├── typescript/
│   │   ├── frontend.go
│   │   ├── module_parser.go
│   │   ├── class_analysis.go
│   │   └── ast_helpers.go
│   ├── svelte/
│   │   ├── frontend.go
│   │   ├── script_blocks.go
│   │   ├── module_parser.go
│   │   └── class_analysis.go
│   ├── php/
│   │   ├── frontend.go
│   │   ├── module_parser.go
│   │   ├── class_analysis.go
│   │   └── ast_helpers.go
│   ├── haskell/
│   │   ├── frontend.go
│   │   └── module_parser.go
│   └── golang/
│       ├── frontend.go
│       └── package_parser.go
├── README.md
└── ONBOARDING.md
```

### Responsibilities by package

- `main.go`
  - CLI parsing and validation
  - frontend registry initialization
  - file analysis orchestration
  - directory report generation orchestration
  - rendering JSON / ASCII output

- `core/` (language-agnostic analysis)
  - `Entry` model and `Islands` cohesion metric
  - connected-components grouping (Union-Find)
  - seam detection (small undirected edge cuts)
  - articulation-point detection (Tarjan low-link)

- `frontend/` (language abstraction)
  - `Frontend` interface (`Modes`/`Resolve`/`Analyze`) — each language owns how a path becomes modules
  - optional `NestedUnitAnalyzer` interface for class-like units
  - `Module`/`SourceFile`/`FS` resolution types
  - registry keyed by language id (CLI dispatch via `-language`) and by extension

- `languages/typescript/` (concrete TypeScript frontend)
  - tree-sitter TSX parser integration
  - module declaration/import extraction + deps
  - class member extraction + deps
  - adapter implementing frontend interfaces

- `languages/svelte/` (concrete Svelte frontend)
  - tree-sitter-svelte parser integration
  - extraction of both `<script>` and `<script context="module">` blocks
  - re-use of TypeScript parser for script-level declarations/dependencies
  - legacy `$:` statements rewritten to equivalent TypeScript before that parser runs (`reactive_statements.go`): `$: x = expr` declares a node like `let x = $derived(expr)`, every other form connects what it mentions like `$effect`
  - template syntax the grammar does not know (`{@attach …}`, regex literals with quotes or slashes, `as` assertions in `{#each}`) rewritten to equivalent syntax of the same length (`markup_normalize.go`)
  - template-driven synthetic nodes (`template *`) for UI expression links
  - optional nested class analysis delegated to TypeScript class analyzer

- `languages/php/` (concrete PHP frontend)
  - tree-sitter-php parser integration
  - module-level declarations/import extraction (`class`, `function`, `const`, `use`)
  - class-member extraction (`property`, `method`, constructor-promoted properties)
  - class/member dependency resolution (`$this->x`, `self::x`, `static::x`) including Symfony-style attributes

- `languages/haskell/` (concrete Haskell frontend)
  - tree-sitter-haskell parser integration
  - module-level declaration/import extraction (`function/value`, `type`, `data`, `newtype`, `class`, `import`)
  - local-scope-aware dependency resolution for common Haskell constructs (`let`, `where`, lambdas, `case`, `do` binds)

- `languages/golang/` (concrete Go frontend, package-level only)
  - tree-sitter-go parser integration
  - `Resolve` groups `.go` files into packages by `(directory, package clause)`; a single-file input expands to its whole enclosing package
  - `Analyze` unions every file's package-level declarations (funcs, methods, types, consts, vars) into one graph
  - edges: a declaration to any package-level declaration it names, plus each method to its receiver type; imports are not nodes (cross-package selectors drop out); local bindings are excluded so shadowing is not a false edge
  - includes in-package `_test.go` files (they are part of the package)

---

## 3) End-to-end runtime flow

`main.go` drives this pipeline:

1. Parse CLI flags:
   - `-language` (**required**; the language is chosen explicitly, not by extension)
   - `-mode` (optional; defaults to the language's default mode)
   - `-ignore` (optional; comma-separated filename globs excluded from analysis)
   - `--json`
   - `-max-cut`
   - `-min-cluster`
   - `-table-max-col`
   - `-report-out` (optional; defaults to stdout in directory mode)
2. Build frontend registry and register TypeScript + Svelte + PHP + Haskell + Go frontends.
3. Select the frontend for `-language` (`selectFrontend` -> `Registry.ByLanguage`) and resolve the requested mode against the language's `Modes()` (`resolveMode`, which rejects unknown modes).
4. Build the filesystem: `frontend.OSFileSystem()` wrapped with `frontend.WithIgnore(...)` for any `-ignore` globs. The wrapper filters `WalkFiles`, so exclusion applies to every language for free (no per-language handling).
5. Inspect input path type.
6. If input is a **file**:
   - resolve the path into modules via `Frontend.Resolve(fs, path, opts)` (`opts` bundles the mode)
   - analyze the resolved module via `Frontend.Analyze`
   - optionally run nested-unit analysis (`NestedUnitAnalyzer`)
   - compute islands/cohesion and seam details
   - emit JSON (`--json`) or ASCII
7. If input is a **directory**:
   - the selected language resolves the directory into its modules via `Frontend.Resolve`
   - analyze each module
   - append each result as JSON into one combined report destination (`stdout` by default or file via `-report-out`)

---

## 4) Core domain types

### `core.Entry` (`core/entry.go`)

```go
type Entry struct {
    Id   int
    Decl string
    Line int
    Col  int
    Deps []int
}
```

- `Id`: unique node id within one analyzed graph
- `Decl`: display label (`const x`, `method foo`, `import Bar`, ...)
- `Line`, `Col`: 1-based source location
- `Deps`: IDs this entry depends on

### `core.Islands`

```go
type Islands [][]Entry
```

Each inner slice is one connected component.

### `frontend.UnitAnalysis` (`frontend/interface.go`)

```go
type UnitAnalysis struct {
    Kind    UnitKind
    Name    string
    Entries []core.Entry
    Islands core.Islands
    Seams   []core.Islands
}
```

Current `UnitKind` values:

- `class`

### CLI output DTOs (`main.go`)

- `analysisOutput`
- `outputNormalizedScore` (embedded in `analysisOutput` and `outputClass`)
- `outputClass`
- `outputGroup`
- `outputSeam`
- `outputCutEdge`
- `outputMember`

These DTOs back both JSON serialization and ASCII rendering.

---

## 5) Algorithms in `core/`

## 5.1 Connected components: `GroupIslands` (`core/islands.go`)

Implementation uses Union-Find (Disjoint Set Union):

- path compression
- union by rank
- union applied for each dependency edge `entry.Id -> depId` when dep exists

Output group order is stable by first-seen root traversal.

### Complexity

Near-linear in practice for typical graph sizes.

---

## 5.2 Cohesion: `Islands.Cohesion()` (`core/entry.go`)

Formula:

`sum((|island_i| / total)^2)`

Interpretation:

- `1.0` when all entries belong to one island
- lower values when split across similarly sized islands
- for equal island count, larger dominant island => higher cohesion

Range: `[1/n, 1]`, where `n` is the total number of entries. For empty input, cohesion returns `1`.

### Normalized score: `Islands.NormalizedCohesion()`

Formula:

`(C - 1/n) / (1 - 1/n)`

Range: `[0, 1]`. `0` means all entries are isolated and `1` means a single island, regardless of module size.

The formula is undefined for `n = 0` and `n = 1`. The method then returns `ok = false`, and the output marks the module or class as trivial (`normalizedCohesion: null`, `trivial: true` in JSON) instead of reporting a number.

---

## 5.3 Seam detection: `FindEdgeSeams` (`core/seams.go`)

Purpose: find weak links where a small cut disconnects a component.

Approach:

1. Build undirected graph projection from `Entry` dependencies.
2. Compute connected components.
3. For each component, enumerate edge combinations of size `k=1..maxCutSize`.
4. Remove a candidate cut and recompute components.
5. Keep candidate when split is exactly 2 components and each side size `>= minClusterSize`.
6. Canonicalize and deduplicate partitions.

Returns seams as `[]Islands`, where each seam is exactly two groups.

### Determinism

Results are sorted using canonical partition keys for reproducible output.

---

## 5.4 Articulation points: `FindArticulationPoints` (`core/seams.go`)

Implements DFS low-link articulation detection (Tarjan style) over the undirected graph.

- returns entries whose removal disconnects the graph
- currently available in core API
- not currently surfaced in CLI output

---

## 6) Frontend abstraction layer (`frontend/`)

### `Frontend` interface

```go
type Frontend interface {
    LanguageID() string
    Extensions() []string
    Modes() []string                                       // supported modes; Modes()[0] is the default
    Resolve(fsys FS, path string, opts ResolveOptions) ([]Module, error)
    Analyze(m Module) ([]core.Entry, error)
}

// ResolveOptions bundles the resolution knobs (currently just the mode).
type ResolveOptions struct {
    Mode string
}
```

Each language **owns resolution end to end**: given an input path (file or directory) and `opts`, `Resolve` selects the files that belong to it and groups them into modules according to its own module model. `Analyze` then parses one resolved module into its declaration-dependency graph.

### Resolution model (`Module`, `SourceFile`, `FS`)

```go
type SourceFile struct {
    Path string
    Src  string
}

type Module struct {
    Name  string        // display label: a file path, or a package/directory name
    Mode  string        // the resolution mode that produced this module
    Files []SourceFile
}

// Filesystem seam used by Resolve; OSFileSystem() in production, in-memory in tests.
type FS interface {
    ReadFile(name string) ([]byte, error)
    Stat(name string) (fs.FileInfo, error)
    WalkFiles(root string, fn func(path string) error) error
}
```

A `Module` is the unit of analysis, and it may hold one file or many. TypeScript, Svelte, PHP, and Haskell are one-file-per-module by default; TypeScript `barrel` mode and Go `package` mode produce multi-file modules. Because the interface allows many files per module, adding such a language needs no change to `core/` or the CLI.

**File exclusion is generic, not per-language.** `frontend.WithIgnore(fsys, patterns)` wraps an `FS` so `WalkFiles` skips files whose base name matches a glob (`ReadFile`/`Stat` pass through). Since every frontend discovers its files via `WalkFiles`, the `-ignore` flag applies uniformly to all languages with zero per-language code — e.g. `-ignore '*_test.go'` removes Go test files (and, with them, external `_test` packages).

### Optional nested analysis

```go
type NestedUnitAnalyzer interface {
    AnalyzeUnits(m Module, opts AnalysisOptions) ([]UnitAnalysis, error)
}
```

`main.go` detects this capability by type assertion and runs nested analysis only when supported.

### Registry behavior (`frontend/registry.go`)

- registers frontends by normalized language id
- indexes extension ownership (`.ts`, `.tsx`, etc.)
- prevents duplicate language IDs and duplicate extension owners
- `ByLanguage` resolves a frontend by language id — the path the CLI uses for the `-language` flag
- `ByPath` (extension → frontend) still exists but is no longer used for CLI dispatch
- reports `SupportedLanguages()` for user-facing errors

---

## 7) TypeScript frontend internals (`languages/typescript/`)

## 7.1 Adapter (`frontend.go`)

`TSXFrontend` implements both:

- `frontend.Frontend` (resolution + module parsing)
- `frontend.NestedUnitAnalyzer` (class analysis)

Language metadata and resolution:

- `LanguageID() => "typescript"`
- extensions: `.ts`, `.tsx`, `.mts`, `.cts`
- `Modes() => ["file"]`
- `Resolve` walks the input path and emits one single-file `Module` per matching source file
- `Analyze` parses that module's source via the package-level `ParseEntries`

---

## 7.2 Module parser (`module_parser.go`)

Parser setup:

- tree-sitter parser with `LanguageTSX`

Extraction includes top-level:

- `type_alias_declaration` -> `type X`
- `interface_declaration` -> `interface X`
- `enum_declaration` -> `enum X`
- `function_declaration` -> `function X`
- `class_declaration` -> `class X`
- `lexical_declaration` limited to `const` -> `const X`
- `import_statement` -> import nodes:
  - default import
  - namespace import
  - named imports (alias-aware)
- handles `export_statement` by recursively extracting wrapped declarations

Const destructuring support:

- binding identifiers are extracted recursively from patterns (`object_pattern`, `array_pattern`, rest/assignment patterns)

Dependency resolution strategy:

1. Build declaration name -> id index.
2. Collect all identifier/type_identifier names within declaration scope.
3. Collect local bindings (locals + function parameters).
4. Exclude local names.
5. Link remaining names to known declarations/import nodes.
6. Dedupe and sort dep IDs.

This is name-based resolution (no TypeScript type checker).

---

## 7.3 Class analysis (`class_analysis.go`)

Top-level class discovery:

- direct `class_declaration`
- class declarations wrapped in `export_statement`

Member extraction supports:

- methods (`method_definition`)
- fields/properties (`public_field_definition`, `field_definition`, `property_definition`)
- constructor parameter properties as synthetic fields
  - detects accessibility modifiers or `readonly`

Special constructor handling:

- adds synthetic field nodes for parameter properties
- adds explicit `constructor` member node
- constructor dependencies include parameter-property fields

Class member dependencies:

- references from `member_expression` and `optional_member_expression`
- only when object is `this` or class name (`ClassName.member`)
- deduped and sorted

Per class, analyzer computes:

- `Members` (`[]core.Entry`)
- `Islands` (`core.GroupIslands`)
- `Seams` (`core.FindEdgeSeams` on each island)

---

## 8) CLI behavior and output assembly (`main.go`)

## 8.1 Validation rules

CLI requires exactly one positional path argument.

- `-language` is required (missing => usage error)
- `-max-cut` must be `> 0`
- `-min-cluster` must be `> 0`

Invalid usage exits with status `2`. An unknown `-language` value or an unsupported `-mode` for the chosen language is a runtime error (exit `1`).

---

## 8.2 Group/seam output construction

`buildOutputGroups(entries, islands, seam)` (where `seam` bundles `maxCut`/`minCluster` as a `seamOptions`):

1. create one `outputGroup` per island with sorted members
2. recompute seams per island via `core.FindEdgeSeams`
3. for each seam partition, compute cross-cut edges from original entry deps
4. sort cut edges for deterministic output

Cut edge reconstruction treats graph as undirected in presentation (`A <-> B`) and deduplicates by ordered node IDs.

---

## 8.3 ASCII renderer

ASCII output sections:

- analysis summary (file, numGroups, cohesion, normalizedCohesion)
- module islands table
- module seams table
- per-class section with islands + seams tables

Table engine supports:

- configurable per-column wrapping (`-table-max-col`)
- multi-line cells
- deterministic formatting for snapshots/human scanning

## 8.4 Directory report mode

When CLI input path is a directory, `main.go` switches to report mode:

- the selected language resolves the directory into its modules (`Frontend.Resolve`), sorted by module name for stable output
- analyzes each module with the same analysis pipeline
- writes a combined report to `stdout` by default (or to file if `-report-out` is set)

Report format:

- header with report name, generation timestamp, and target directory
- repeated per-module sections:
  - separator + `FILE: <module name>` (the file path for file-per-module languages)
  - pretty JSON analysis result
  - or explicit error block if a module fails to analyze

The CLI prints a final summary with processed and failed counts.

---

## 9) Extension architecture: adding a new language frontend

Minimal steps:

1. Add package under `languages/<lang>/`.
2. Implement `frontend.Frontend`:
   - `LanguageID()`
   - `Extensions()`
   - `Modes()` (declare the supported modes; the first is the default)
   - `Resolve(fsys, path, opts)` — own the grouping of files into `Module`s (file-per-module, package, barrel, …)
   - `Analyze(m Module)` — parse one module into `[]core.Entry`
3. Optionally implement `frontend.NestedUnitAnalyzer` (`AnalyzeUnits(m Module, opts)`).
4. Register it in `newDefaultFrontendRegistry()` in `main.go`.
5. Add unit tests for parser + registry behavior.

Because `core` is language-agnostic and the CLI already handles multi-file modules, no changes to islands/seams/cohesion or the report loop are required.

---

## 10) Testing and development process

Current test files:

- `core/islands_test.go`
- `core/seams_test.go`
- `frontend/registry_test.go`
- `languages/typescript/*_test.go`
- `languages/svelte/*_test.go`

Recommended validation:

```sh
go test ./...
```

Mutation testing:

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```

---

## 11) Current limitations / behavior notes

- The four current languages are file-per-module, so analysis is effectively single-file today. The resolution layer (`Module` holding many `SourceFile`s) supports multi-file modules, but no current language builds a cross-module/project-wide symbol graph.
- Dependency resolution is AST/name-based, not type-checker-backed.
- Articulation points exist in core API but are not printed by CLI.
- `frontend.UnitAnalysis.Seams` is produced by TS frontend, while CLI currently recomputes seams from `Entries + Islands` for output.
- Directory report output is a concatenated human-readable report with per-file JSON blocks (not a single strict JSON document).
- **Seam search cost grows quickly with module size.** `FindEdgeSeams` enumerates every combination of up to `-max-cut` edges per component and recomputes components for each one, so the cost is roughly `E^k * (V + E)`. With the default `-max-cut 2` it did not finish (over six minutes with no output) on directories of open-source projects containing very large modules (aeson `src/`, ShellCheck `src/`, zod `packages/zod/src`; the exact modules that stalled were not recorded, aeson has files of about 2,800 lines). `-max-cut 1` finished all three. Possible fixes: find single-edge cuts with a linear bridge search (Tarjan), and prune the pair search to edges inside the same biconnected component.
- **Svelte: `$store` in a script is not linked to `store`.** The template resolves `{$store}` to the declaration `store`, but script code goes through the TypeScript frontend, which sees `$store` as an unknown name. This holds for runes components and for `$:` statements alike. It matters most for stores obtained with `getContext`, such as `const i18n = getContext('i18n')`.
- **Haskell: names from outside the module become nodes.** `resolveDeclarationDeps` creates an `external <name>` node for every referenced name that is not declared in the module and not in the built-in list, whether or not it is imported. Shared outside names therefore link declarations that have nothing else in common, and in large modules most nodes are outside names (in xmonad, 727 of 1,140). Scores are not directly comparable with the TypeScript frontend, which creates nodes for imports only.
- **TypeScript: a class declaration can go missing.** In typeorm's `packages/typeorm/src/schema-builder/RdbmsSchemaBuilder.ts` (typeorm commit `5bdc678`) the frontend finds neither the exported class nor its members, so the file is reported as 21 isolated import nodes (cohesion 0.048, no `classes` entry). A small class with the same shape (`export class X implements Y`, string-literal property name) is analysed correctly, so the trigger is something else in that file; not yet isolated. Check whether other large class files are affected.

---

## 12) Quick contributor workflow

1. Read this doc + `README.md`.
2. Locate relevant tests first.
3. Implement via small, focused changes.
4. Run `go test ./...`.
5. Optionally run mutation testing for critical logic.

---

## 13) Feasibility snapshot: adding support for another language

This section summarizes a practical investigation of what it would take to add a new language frontend.

### 13.1 Architecture readiness

The codebase is already structured for multi-language support:

- language-agnostic graph algorithms live in `core/`
- language plug-in interface lives in `frontend/`
- concrete language implementation lives in `languages/<lang>/`
- `main.go` only needs frontend registration in `newDefaultFrontendRegistry()`

Because of this separation, adding a language is primarily frontend/parser work, not algorithm work.

### 13.2 Required implementation changes

For a new language `<lang>`:

1. create `languages/<lang>/`
2. implement `frontend.Frontend`:
   - `LanguageID()`
   - `Extensions()`
   - `Modes()`
   - `Resolve(fsys, path, opts)` (the language owns how paths become modules)
   - `Analyze(m Module)`
3. optionally implement `frontend.NestedUnitAnalyzer` (`AnalyzeUnits`) for class-like nested analysis
4. register the frontend in `newDefaultFrontendRegistry()` (`main.go`)
5. add tests (`languages/<lang>/*_test.go`, and integration coverage where useful)
6. update `README.md` / `ONBOARDING.md` supported-language docs

### 13.3 Practical option: JavaScript first

A low-risk first expansion is JavaScript support (`.js`, `.jsx`, `.mjs`, `.cjs`).

Why this is attractive:

- current TypeScript frontend uses TSX grammar and already handles many JS constructs (imports/functions/classes)
- class-level analysis logic is largely reusable for JS classes

Important gap discovered:

- module declaration extraction currently models `lexical_declaration` as **`const` only**
- `let` / `var` declarations are currently not modeled as graph nodes, which can under-represent JS module structure

### 13.4 Rough effort estimates

- **Minimal JS support** (extensions + basic parser behavior): ~0.5–1 day
- **Usable JS support** (include `let`/`var` extraction + tests): ~1–2 days
- **New grammar language** (e.g. Python/Go/Java with fresh frontend): ~2–5 days for an initial useful implementation

Actual time depends on desired declaration coverage and nested-unit semantics.

### 13.5 Validation notes

Current repository tests pass:

```sh
go test ./...
```

The investigation also exercised JS-like snippets through the existing TS frontend logic to confirm current compatibility and identify the `let`/`var` limitation above.

### 13.6 Known constraints that still apply

Regardless of added language, current global limitations remain:

- analysis is single-file (not project-wide symbol resolution)
- dependency resolution is AST/name-based (not type-checker-backed)
- nested output is class-oriented today (`UnitKindClass`, `classes[]` in output)
