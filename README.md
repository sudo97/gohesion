# go-rough (sounds like "graph")

`go-rough` analyzes TypeScript, Svelte, PHP, and Haskell source files and builds dependency graphs to surface:

- **islands** (connected components of declarations)
- **cohesion** (how concentrated dependencies are)
- **seams** (small edge cuts that split a component into two meaningful parts)
- **class-level structure** (same analysis inside each class)

> Note: the project name is **go-rough**, while the current Go module path in code is still `ts-cohesion`.

---

## Quick start

Analyze one file (ASCII report):

```sh
go run . <path-to-file.ts>
```

JSON output:

```sh
go run . --json <path-to-file.ts>
```

Useful flags:

- `-max-cut` (default `2`): max number of edges removed when searching seams
- `-min-cluster` (default `3`): minimum size required on both seam sides
- `-table-max-col` (default `60`): max ASCII table column width (`0` disables wrapping)
- `-report-out` (default: unset): output file path when input is a directory (`stdout` if omitted)

Example:

```sh
go run . -max-cut 2 -min-cluster 3 -table-max-col 80 <path-to-file.ts>
```

---

## Supported inputs

Language frontends currently implemented:

- `typescript` via tree-sitter TSX grammar
- `svelte` via tree-sitter-svelte grammar + TypeScript script extraction
- `php` via tree-sitter-php grammar
- `haskell` via tree-sitter-haskell grammar

Recognized extensions:

- `.ts`, `.tsx`, `.mts`, `.cts`, `.svelte`, `.php`, `.hs`, `.lhs`

If a file extension has no registered frontend, CLI returns an unsupported file type error and lists available language IDs.

---

## Output model (JSON)

Top-level shape:

- `numGroups`: number of module-level islands
- `cohesion`: module-level cohesion score
- `groups[]`: each module island with members and seams
- `classes[]`: class analyses (`className`, `numGroups`, `cohesion`, `groups`)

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
  -> frontend/registry.go      (frontend selection by extension)
  -> languages/typescript/*    (TypeScript parsing + nested class analysis)
  -> languages/svelte/*        (Svelte parsing, script extraction, template-driven links)
  -> languages/php/*           (PHP parsing + class/member analysis)
  -> languages/haskell/*       (Haskell parsing + module-level analysis)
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

For a full architecture walkthrough, see [`ONBOARDING.md`](./ONBOARDING.md).

---

## Directory report mode

Analyze all supported source files under a directory and write a combined report to **stdout**:

```sh
go run . <directory>
```

Choose a custom report file path instead:

```sh
go run . -report-out ./my-report.txt <directory>
```

Behavior:

1. recursively discovers files by **registered frontend extensions** (currently `.ts`, `.tsx`, `.mts`, `.cts`, `.svelte`, `.php`, `.hs`, `.lhs`)
2. runs analysis for each discovered file
3. writes per-file JSON sections into one report file
4. prints processed/failed counts when done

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
