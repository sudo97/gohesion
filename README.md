# gohesion

`gohesion` analyzes TypeScript, Svelte, PHP, Haskell, and Go source and builds dependency graphs to surface:

- **islands** (connected components of declarations)
- **cohesion** (how concentrated dependencies are), as a raw and a [size-normalized score](#cohesion-scores)
- **seams** (small edge cuts that split a component into two meaningful parts)
- **class-level structure** (same analysis inside each class)

---

## Quick start

The language is selected explicitly with `-language` (required); the file extension is **not** auto-detected.

Analyze one file (ASCII report):

```sh
go run . -language typescript <path-to-file.ts>
```

JSON output:

```sh
go run . -language typescript --json <path-to-file.ts>
```

Useful flags:

- `-language` (**required**): source language to analyze — one of `typescript`, `svelte`, `php`, `haskell`, `go`
- `-mode` (default: the language's default): how the input path is grouped into modules. Modes are language-specific:
  - `file` — one module per source file (typescript, svelte, php, haskell)
  - `barrel` — typescript; groups an `index` file that re-exports from local siblings together with those siblings, and otherwise falls back to `file`
  - `package` — go (only mode); one module per package (directory), and a single file expands to its whole enclosing package
- `-ignore` (default: unset): comma-separated filename globs to exclude, applied to every language (e.g. `-ignore '*_test.go'` for Go, `-ignore '*.test.ts,*.spec.ts'` for TypeScript)
- `-max-cut` (default `2`): max number of edges removed when searching seams
- `-min-cluster` (default `3`): minimum size required on both seam sides
- `-table-max-col` (default `60`): max ASCII table column width (`0` disables wrapping)
- `-report-out` (default: unset): output file path when input is a directory (`stdout` if omitted)

Example:

```sh
go run . -language typescript -max-cut 2 -min-cluster 3 -table-max-col 80 <path-to-file.ts>
```

---

## Supported inputs

Language frontends currently implemented:

- `typescript` via tree-sitter TSX grammar
- `svelte` via tree-sitter-svelte grammar + TypeScript script extraction
- `php` via tree-sitter-php grammar
- `haskell` via tree-sitter-haskell grammar
- `go` via tree-sitter-go grammar (package-level analysis)

Recognized extensions (per language, used by that language to select its own files):

- typescript: `.ts`, `.tsx`, `.mts`, `.cts`
- svelte: `.svelte`
- php: `.php`
- haskell: `.hs`, `.lhs`
- go: `.go`

The language is chosen with `-language`, not by extension. If `-language` is missing the CLI errors out; an unknown value lists the available language IDs; and if the chosen language doesn't own the input file, the CLI reports that there is no analyzable module for that path.

---

## Cohesion scores

Two scores are reported for every module and every class. `n` is the number of nodes and `s_i` is the size of the i-th island.

| Score | Formula | Range |
| --- | --- | --- |
| `cohesion` (raw) | `C = Σ (s_i / n)²` | `[1/n, 1]` |
| `normalizedCohesion` | `C_norm = (C − 1/n) / (1 − 1/n)` | `[0, 1]` |

Both are `1` when all nodes form a single island. When all nodes are isolated, the raw score is `1/n`, which depends on module size, while the normalized score is always `0`. Use the normalized score to compare modules of different sizes.

| Islands | `cohesion` | `normalizedCohesion` |
| --- | --- | --- |
| 2 + 3 | 0.52 | 0.4 |
| 5 + 5 | 0.5 | 0.444 |
| 9 + 1 | 0.82 | 0.8 |

**Trivial modules.** With `n = 0` or `n = 1` the normalized formula is undefined, so no number is reported. JSON output has `"normalizedCohesion": null` and `"trivial": true`; ASCII output shows `n/a (trivial: fewer than 2 nodes)`. The raw score is still `1` for these modules. Exclude them when computing statistics over either score. The same applies to classes with fewer than two members.

---

## Output model (JSON)

Top-level shape:

- `numGroups`: number of module-level islands
- `cohesion`: module-level raw cohesion score
- `normalizedCohesion`: module-level normalized cohesion score, or `null` for a trivial module
- `trivial`: `true` when the module has fewer than two nodes
- `groups[]`: each module island with members and seams
- `classes[]`: class analyses (`className`, `numGroups`, `cohesion`, `normalizedCohesion`, `trivial`, `groups`)

Each `groups[]` item:

- `groupId`
- `members[]` (`id`, `decl`, `line`, `col`)
- `seams[]` with:
  - `seamId`, `leftSize`, `rightSize`, `cutSize`
  - `cutEdges[]` (`fromId`, `fromDecl`, `fromLine`, `fromCol`, `toId`, `toDecl`, `toLine`, `toCol`)
  - `leftMembers[]`, `rightMembers[]`

---

## Architecture at a glance

```text
main.go (CLI + output)
  -> frontend/registry.go      (frontend lookup by -language id)
  -> languages/<lang>.Resolve  (language turns the input path into modules)
  -> languages/typescript/*    (TypeScript parsing + nested class analysis)
  -> languages/svelte/*        (Svelte parsing, script extraction, template-driven links)
  -> languages/php/*           (PHP parsing + class/member analysis)
  -> languages/haskell/*       (Haskell parsing + module-level analysis)
  -> languages/golang/*        (Go package-level analysis across all files in a package)
  -> core/islands.go           (connected components + cohesion)
  -> core/seams.go             (edge-cut seams + articulation points)
```

Key packages:

- `core/`: language-agnostic graph primitives and algorithms
- `frontend/`: language frontend interfaces + runtime registry
- `languages/typescript/`: concrete TypeScript frontend implementation
- `languages/svelte/`: concrete Svelte frontend implementation
- `languages/php/`: concrete PHP frontend implementation
- `languages/haskell/`: concrete Haskell frontend implementation
- `languages/golang/`: concrete Go frontend implementation (package-level)

For a full architecture walkthrough, see [`ONBOARDING.md`](./ONBOARDING.md).

---

## Directory report mode

Analyze every module of the selected language under a directory and write a combined report to **stdout**:

```sh
go run . -language typescript <directory>
```

Choose a custom report file path instead:

```sh
go run . -language typescript -report-out ./my-report.txt <directory>
```

Behavior:

1. the selected language resolves the directory into its modules — one per file (`file`), one per barrel (`barrel`), or one per package/directory (`go`)
2. runs analysis for each module
3. writes per-module JSON sections into one report file
4. prints processed/failed counts when done

For Go specifically, pointing at a single `.go` file still analyzes its whole enclosing package (a Go package is a directory, not a file).

---

## Development checks

Run tests:

```sh
go test ./...
```

Mutation testing (Gremlins):

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```

Install Gremlins:

```sh
go install github.com/go-gremlins/gremlins/cmd/gremlins@latest
```
