# ts-cohesion

Utilities for grouping declarations into dependency-based islands.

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
