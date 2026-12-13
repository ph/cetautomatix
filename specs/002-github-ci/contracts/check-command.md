# Contract: the `scripts/check` command

The single command that runs the quality gates, locally and in CI (FR-013).

## Usage

```sh
nix develop .#ci -c scripts/check            # every gate
nix develop .#ci -c scripts/check <gate>...  # the named gates, in order
```

`all` is the same as giving no gate. An unknown gate name prints the list of gates and exits 2.

## Gates

| Name | Runs | Applies when | Not applicable message |
|------|------|--------------|------------------------|
| `go-build` | `go build ./...` | `go.mod` exists | `not applicable: no Go code found (no go.mod)` |
| `go-vet` | `go vet ./...` | `go.mod` exists | same |
| `go-test` | `go test -race -count=1 ./...` | `go.mod` exists | same |
| `openapi-client` | `go generate ./services/mimir/client`, then fails if the client changed, printing the diff (spec 004) | `go.mod` exists | same |
| `golangci-lint` | `golangci-lint run` | `go.mod` exists | same |
| `govulncheck` | `govulncheck ./...` | `go.mod` exists | same |
| `nix-fmt` | `nix fmt`, then fails if `git diff` shows changes, printing the diff | always | — |
| `statix` | `statix check .` | always | — |

## Output and exit codes

- Each gate starts with a line `==> <gate>` and ends with `<gate>: passed`, `<gate>: failed` or
  `<gate>: not applicable (<reason>)`.
- Exit 0: every gate run passed or was not applicable. Exit 1: at least one gate failed; with
  several gates, the rest still run. Exit 2: usage error.
- When `GITHUB_STEP_SUMMARY` is set (in CI), each gate also appends a row
  `| <gate> | passed / failed / not applicable |` to the run's summary page.
- The script never prints environment variables or secrets.

## Environment

- Runs from the repository root; fails with a usage error elsewhere.
- Needs only the tools of the `ci` dev shell and network access (Go modules and the Go
  vulnerability database).
