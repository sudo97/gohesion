# go-rough (g'raph)

Utilities for grouping declarations into dependency-based islands.

## CLI usage

Analyze a TypeScript file:

```sh
go run . <path-to-file.ts>
```

The default output is an ASCII report with:

- module-level islands
- module cohesion
- potential seam/bridge candidates
- class-level analysis (per class: islands, cohesion, seams)

### JSON output

Use `--json` for machine-readable output:

```sh
go run . --json <path-to-file.ts>
```

JSON includes:

- `numGroups`
- `cohesion`
- `groups` (module-level groups; each group includes `members` and `seams`)
- `classes` (per-class analysis with `className`, `numGroups`, `cohesion`, and `groups`)

### Useful flags

- `-max-cut` (default `2`): max cut size for seam detection
- `-min-cluster` (default `3`): minimum group size on each seam side
- `-table-max-col` (default `60`): max table column width in ASCII mode (`0` disables wrapping)

Example:

```sh
go run . -max-cut 2 -min-cluster 3 -table-max-col 80 <path-to-file.ts>
```

## Bulk report script

To analyze all `.ts` files in a directory tree and write one combined report file:

```sh
./generate_report.sh <directory>
```

This script:

1. builds the analyzer binary
2. finds all `*.ts` files recursively under `<directory>`
3. runs `--json` analysis per file
4. appends output to `report` in the project root

Output file:

- `./report`

Note:

- Script expects `bash`, `find`, and `go` to be available on the machine.

## Mutation testing

We use mutation testing to verify that tests are strong enough to catch behavioral regressions, not just execute code paths.

### Tool

This project uses [Gremlins](https://github.com/go-gremlins/gremlins).

Install it locally:

```sh
go install github.com/go-gremlins/gremlins/cmd/gremlins@latest
```

If your `GOPATH` is default, the binary is usually:

```sh
~/go/bin/gremlins
```

### Run mutation tests

From the project root:

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```

Notes:

- `-E main.go` excludes the demo entrypoint file from mutation analysis.
- `--workers 1 --test-cpu 1` keeps runs deterministic and light for local development.

### Read the output

Gremlins reports:

- **Killed**: mutant was detected by tests (good)
- **Lived**: mutant survived (tests missed a behavior change)
- **Not covered**: mutated code was never executed by tests
- **Test efficacy**: `Killed / (Killed + Lived)`
- **Mutator coverage**: `(Killed + Lived) / Total mutants`

Targets for this repo:

- Prefer **0 lived mutants**
- Prefer **0 not-covered mutants** in core logic (`islands.go`)

## Test realism and domain invariants

Tests should reflect realistic input constraints.

Important invariant for this project:

- `Entry.Id` values are expected to be **unique** within a single `GroupIslands` input.

Because of that, we avoid tests that rely on duplicate IDs in `GroupIslands` input data.

At the same time, tests for helper behavior (for example field-by-field equality checks) may still construct synthetic edge cases when needed to verify comparisons correctly detect data changes.

## Standard checks

Run unit tests:

```sh
go test ./...
```

Run mutation tests:

```sh
~/go/bin/gremlins unleash . -E main.go --workers 1 --test-cpu 1
```
