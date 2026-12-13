# Implementation Plan: Book Lookup by Barcode (mimir)

**Branch**: `worktree-001-isbn-lookup` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/001-isbn-lookup/spec.md` (approved 2026-12-13)

## Summary

`mimir` is a small Go HTTP service that runs on the owner's machine. `GET /lookup/{code}` takes a
scanned barcode or a typed ISBN, answers from a local SQLite catalog when it knows the book, and
otherwise fetches the book from Google Books, stores it and answers. Every successful lookup adds
one to the book's count in a single atomic SQL statement. Non-book barcodes get "not supported
yet". It listens on `127.0.0.1` only, with no auth, as an MVP.

## Technical Context

**Language/Version**: Go 1.27.5 toolchain from the dev shell; `go.mod` at the repo root says
`go 1.26`, module `github.com/ph/cetautomatix` (created by this feature: it is the first Go code)

**Primary Dependencies**: standard library (`net/http`, `database/sql`, `encoding/json`,
`log/slog`); `modernc.org/sqlite` v1.64.x, the only third-party dependency (research R1)

**Storage**: SQLite file, default `./mimir.db`, WAL mode, one table `books`
([data-model.md](data-model.md))

**Testing**: `go test` with the standard library only. SQLite tests use a real database in
`t.TempDir()`. Google Books is faked with `httptest.Server`. Handler tests use `httptest`. Races
are checked with `-race`.

**Target Platform**: the owner's Linux machine, run with `go run ./services/mimir`

**Project Type**: local web service (JSON over HTTP)

**Performance Goals**: catalog hits p95 < 300 ms at 10 lookups/s (SC-001); first-time lookups p95
< 3 s (SC-002), with a 2.5 s Google Books timeout

**Constraints**: listens on 127.0.0.1 only (FR-014); a Google Books key is required (research R3);
the key never appears in logs or URLs

**Scale/Scope**: one user, tens to hundreds of new books a day, catalog in the low thousands

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Rule | Status | Notes |
|------|--------|-------|
| I. Monorepo, one Go module | Pass | Root `go.mod`; code in `services/mimir/` with private packages in `services/mimir/internal/`; nothing in the root `internal/` |
| II. Infrastructure as code | Pass (no cloud resources) | Runs locally, so nothing to declare. The Google Books key comes from the environment and is never committed |
| III. Spec-first, approved | Pass | Spec reviewed independently and approved by the owner on 2026-12-13. One assumption was corrected after approval (key required, research R3) and is flagged for the owner |
| IV. Standard library first | Pass | One dependency, `modernc.org/sqlite`: the standard library has no SQLite driver, and the pure-Go driver avoids cgo |
| V. Observability without leaks | Pass | slog JSON to stdout, one line per lookup, no API key, no response bodies (research R7) |
| Platform: Cloud Run, `ko`, Pub/Sub | **Deviation** | Runs locally as a plain binary; see Complexity Tracking |
| Quality gates | Pass | `go build`, `go vet`, `go test`, `golangci-lint`, `govulncheck`; no OpenTofu changes |
| Stacked PRs, worktrees | Pass | Four layers below, built in this feature's worktree |

Re-check after Phase 1: unchanged. The design adds no further dependencies or services.

## Project Structure

### Documentation (this feature)

```text
specs/001-isbn-lookup/
├── spec.md
├── plan.md                  # this file
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/http-lookup.md
├── checklists/requirements.md
└── tasks.md                 # /speckit-tasks
```

### Source Code (repository root)

```text
go.mod, go.sum                        # module github.com/ph/cetautomatix
.golangci.yml                         # standard linters + gosec, misspell; gofmt, goimports
services/mimir/
├── main.go                           # config from env, wiring, server on 127.0.0.1, shutdown
├── main_test.go
└── internal/
    ├── barcode/                      # Parse(code) → Code{Kind, ISBN13, ISBN10} (R2)
    ├── catalog/                      # SQLite store: Increment, InsertOrIncrement (R4)
    │   └── schema.sql                # embedded, applied at startup
    ├── googlebooks/                  # Client.Lookup(ctx, isbn13) → Book, ErrNotFound/ErrUnavailable/ErrRejected (R3)
    └── lookup/                       # the flow in data-model.md, and the HTTP handler (contract)
```

**Structure Decision**: one service under `services/mimir/`, as the constitution requires. Each
`internal/` package has one job and is tested alone. `lookup` depends on small interfaces for the
catalog and Google Books, so its flow is tested with fakes and the real pieces are tested against
SQLite and `httptest`.

### Stacked PRs

| Layer | Branch | Contents |
|-------|--------|----------|
| 1 | `mimir/1-barcode` | `go.mod`, `.golangci.yml`, `CLAUDE.md` layout notes, `internal/barcode` with table tests and a fuzz test |
| 2 | `mimir/2-catalog` | `internal/catalog` with the schema; tests for increment, insert, the race (100 goroutines), missing fields |
| 3 | `mimir/3-googlebooks` | `internal/googlebooks`; tests against `httptest` for match, no match, wrong-ISBN items, http→https, 429/5xx/timeout, 401/403 |
| 4 | `mimir/4-lookup` | `internal/lookup` flow and handler, `main.go`; tests for every row of the contract; quickstart run |

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Runs locally as a plain binary instead of on Cloud Run built with `ko` | The owner decided the MVP runs on their machine (spec Assumptions, FR-014). Without auth or rate limiting (FR-012), deploying it would expose it | Cloud Run would need auth, rate limiting, a hosted database and OpenTofu config, all out of scope for the MVP. Running a `ko` image locally adds Docker for no benefit |
