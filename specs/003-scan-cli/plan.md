# Implementation Plan: Scan Books from the Terminal (mimir-cli)

**Branch**: `worktree-003-lookup-cli` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/003-scan-cli/spec.md`

## Summary

`cmd/mimir-cli` is a command-line tool that sends scanned or typed codes to mimir through the
generated client `services/mimir/client`, and shows each result.

- **With arguments**, it looks the codes up in order and prints one plain line per code.
- **With piped input**, it does the same, one code per line.
- **With keyboard input**, it runs an interactive Bubble Tea v2 session. Lookups run
  concurrently, results appear in scan order with spinners while waiting, and a running count
  is shown. Quitting waits for pending lookups and prints a summary.

One mapping function turns every possible answer into a plain-language result. One session
engine holds the order, the counts, draining and cancellation, and is shared by the UI and the
plain session.

## Technical Context

**Language/Version**: Go 1.27 toolchain (`go_1_27`), module `go 1.26.0`.

**Primary Dependencies**:
- Bubble Tea v2 (`charm.land/bubbletea/v2` v2.3.0), Bubbles v2 (`charm.land/bubbles/v2` v2.2.2)
  and Lip Gloss v2 (`charm.land/lipgloss/v2` v2.1.1), all new (research R1).
- Already in the module: `services/mimir/client` with the oapi-codegen runtime, and kin-openapi,
  used by tests only.

**Storage**: none.

**Testing**: `go test -race`:
- unit tests for `scan`, with fixtures taken from `openapi.yaml`'s examples;
- `session`, with a fake lookup;
- the `tui` model, through `Update` and `View`;
- `run()` against `httptest`.

Plus manual terminal checks (quickstart).

**Target Platform**: the owner's Linux machine, in a terminal, on the same host as mimir.

**Project Type**: CLI tool.

**Performance Goals**:
- a result on screen within 1 s for books already in the catalog (SC-002);
- 20 scans at about one per second with none lost or out of order (SC-001).

**Constraints**:
- 127.0.0.1 only; only the port can be changed;
- a 10 s limit per lookup;
- no terminal control codes when output is redirected;
- `NO_COLOR` honoured.

**Scale/Scope**: one binary, four small internal packages, about 600 lines plus tests.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Status |
|---|---|---|
| I. Monorepo, layout (1.4.0) | The tool is in `cmd/mimir-cli/`, with private packages in `cmd/mimir-cli/internal/`. It imports only mimir's public `services/mimir/client`, never `services/mimir/internal`. | Pass |
| II. OpenTofu | No cloud resources. | N/A |
| III. Spec-first | Spec approved 2026-12-13 after an independent review. Conformance goes in the PR. | Pass |
| IV. Simplicity, stdlib first | Three Charm modules, justified: the owner asked for Bubble Tea, and the standard library has no terminal UI (R1). Terminal detection, flags and signals use the standard library. No config file, no history, no concurrency cap. | Pass (justified) |
| V. Observability (tools) | The tool prints for a person, not JSON logs. It handles no secrets. Every failure shows a reason (R3). | Pass |
| Dev environment | No new tools. The Go modules come through `go.mod`. | Pass |
| Quality gates | All existing gates. The new code is built, tested with `-race`, linted and scanned. | Pass |
| Stacked PRs, worktree | Worktree `003-lookup-cli`, stack below. | Pass |

Re-check after Phase 1: unchanged, all pass.

## Project Structure

### Documentation (this feature)

```text
specs/003-scan-cli/
├── spec.md, plan.md, research.md (R1–R8), data-model.md, quickstart.md
├── contracts/cli.md         # usage, modes, output, exit status, session keys
├── checklists/requirements.md
└── tasks.md                 # /speckit-tasks
```

### Source Code (repository root)

```text
cmd/mimir-cli/
├── main.go                  # main → os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
├── run.go                   # flags, -port check, mode selection (R4), argument/piped modes, exit codes
├── run_test.go
└── internal/
    ├── scan/                # Lookup(ctx, client, code) Result; Failure reasons and messages (R3); row text (R7)
    │   ├── scan.go
    │   └── scan_test.go     # fixtures from services/mimir/openapi.yaml examples
    ├── session/             # Engine: Submit, ordered release, counts, Quit, Cancel (R5)
    │   ├── session.go
    │   └── session_test.go
    ├── plain/               # plain session: keyboard lines in, plain rows out, SIGINT handling (R6)
    │   ├── plain.go
    │   └── plain_test.go
    └── tui/                 # Bubble Tea model: input, rows, spinner, header, drain, styles (R7)
        ├── model.go
        ├── styles.go
        └── model_test.go
CLAUDE.md                    # Layout: add the mimir-cli bullet and how to run it
```

**Structure Decision**: a tool layout under `cmd/` (constitution 1.4.0, Principle I). The
packages are split by concern so that the mapping and the engine are tested without a terminal.

### Stack layers

1. **`cli/1-lookups`** (US2 + US3): `scan`, `run.go` with flags, argument mode and piped mode,
   exit codes, `main.go`, and CLAUDE.md. This is usable on its own: `mimir-cli <codes>`, and
   `… | mimir-cli`.
2. **`cli/2-session`** (US1): `session` engine, `tui` model, `plain` session, and their wiring
   into `run.go`.
3. **`cli/3-records`**: quickstart results (live terminal checks, SC-001 timing), conformance.

## Complexity Tracking

No violations. The three Charm dependencies are justified under Principle IV above.
