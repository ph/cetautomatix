# Implementation Plan: Book Covers in the mimir-cli Session

**Branch**: `worktree-006-cli-covers` (stacked on `cli/3-records`) | **Date**: 2026-12-13 |
**Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/006-cli-covers/spec.md`

## Summary

mimir-cli's interactive session shows the latest found book's cover to the right of the results.
It is drawn with Bubble Tea v2's own image support, which uses the Kitty, iTerm2 or sixel protocol,
whichever the terminal supports.

- **Detection** runs in the background (`RequestImageSupport`), and covers stay off until it
  answers with a real protocol.
- **Fetching**: a new `internal/cover` package downloads covers under strict limits (https only,
  5 s, 2 MiB, 4096×4096, JPEG/PNG/GIF) and keeps the last 100 as small copies.
- **The model** tags each cover with its entry's index, so a late cover never replaces the latest
  book's.
- **Flag**: `-covers auto|on|off`, where `on` forces sixel.
- Nothing changes outside the terminal session.

## Technical Context

**Language/Version**: Go 1.27 toolchain, module `go 1.26.0`.

**Primary Dependencies**: nothing new. Bubble Tea v2.3.0 provides the images (`View.Images`,
`ImageSupportMsg`, `WithImageProtocol`); the standard library provides `image/jpeg`, `image/png`,
`image/gif` and `net/http`.

**Storage**: none. Covers are kept in memory for the session.

**Testing**: `go test -race`:
- `cover` against an `httptest` TLS server;
- the `tui` model through `Update` and `View().Images`;
- `run()` for the flag.

Plus manual checks in real picture-capable terminals (quickstart).

**Target Platform**: the owner's Linux machine, in a terminal.

**Project Type**: CLI tool (an extension of `cmd/mimir-cli`).

**Performance Goals**:
- a cover within 2 s of its row for at least 19 of 20 catalog scans (SC-001);
- no added delay to results, scans, startup or quitting (SC-003 to SC-005).

**Constraints**:
- downloads only while covers are on;
- https only, redirects included (at most 3);
- 5 s, 2 MiB and 4096×4096 limits;
- no cookies or credentials;
- `NO_COLOR` turns covers off in auto mode.

**Scale/Scope**: one new package (about 200 lines) and changes to `tui` and `run.go` (about 150
lines), plus tests.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Status |
|---|---|---|
| I. Monorepo, layout | New code stays in `cmd/mimir-cli/internal/`. mimir is unchanged; covers come from links in its answers. | Pass |
| II. OpenTofu | No infrastructure. | N/A |
| III. Spec-first | Spec 006 has been reviewed independently. It is still **Draft** and needs the owner's approval before any code (tasks/implement wait for it). The R3 amendment ("on" forces sixel) is part of what the owner approves. | Pending approval |
| IV. Simplicity, stdlib first | No new module. Images use Bubble Tea, already a dependency; scaling is a small box filter, not `x/image`. | Pass |
| V. Observability (tools) | Covers are best effort and failures show "no cover". No secrets; requests carry nothing about the user. | Pass |
| Quality gates | Existing gates; new code is tested with `-race`. | Pass |
| Stacked PRs, worktree | Worktree `006-cli-covers` stacked on the spec 003 stack (#134–#137). It merges after that stack. | Pass |

Re-check after Phase 1: unchanged.

## Project Structure

### Documentation (this feature)

```text
specs/006-cli-covers/
├── spec.md, plan.md, research.md (R1–R8), data-model.md, quickstart.md
├── contracts/cli-covers.md      # -covers option, help line, cover area states
└── checklists/requirements.md
specs/003-scan-cli/contracts/cli.md   # updated: -covers row, usage line (FR-008)
```

### Source Code

```text
cmd/mimir-cli/
├── run.go                       # -covers flag (auto|on|off, else exit 2); NO_COLOR; WithImageProtocol(Sixel) for "on"
├── run_test.go                  # flag misuse, help line
└── internal/
    ├── cover/                   # new
    │   ├── cover.go             # Fetcher: https-only client, redirects ≤ 3, 5 s, 2 MiB, DecodeConfig limits, decode, shrink
    │   ├── cache.go             # LRU of small copies, 100 entries, successes only
    │   └── cover_test.go        # TLS test server cases (research R8)
    └── tui/
        ├── model.go             # cover state, detection message, latest/coverMsg ordering, layout and View.Images
        └── model_test.go        # detection, NO_COLOR, ordering, small terminal, off mode
```

**Structure Decision**: `cover` is its own package, so the fetch limits can be tested without a
terminal; the model owns only the ordering and layout.

### Stack layers (on top of `cli/3-records`)

1. **`covers/1-fetch`**: the `cover` package with its tests, plus the spec 006 docs and the spec
   003 contract update.
2. **`covers/2-session`**: the model changes, the `-covers` flag, help text and tests.
3. **`covers/3-records`**: quickstart results from real terminals, and the conformance table.

## Complexity Tracking

No violations.
