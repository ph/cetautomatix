# Implementation Plan: Open Library as mimir's Fallback Source

**Branch**: `worktree-005-open-library` (on `trunk`) | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/005-open-library-fallback/spec.md`

## Summary

When Google Books answers "no entry", mimir asks Open Library before answering "book not found".

- **New package** `services/mimir/internal/openlibrary` calls Open Library's Books API
  (`/api/books?bibkeys=ISBN:…&jscmd=details`). A second call with `jscmd=data` happens only when
  the edition lists no authors. That's at most 2 requests per lookup.
- **Limits**: requests start at least 1 s apart, the unidentified client's limit, or 334 ms when
  the owner sets `MIMIR_OPENLIBRARY_CONTACT` (FR-013 as amended). Simultaneous
  lookups of the same ISBN share one fetch. The edition is checked against the scanned ISBN.
- **`lookup.Service`** uses it as a fallback after Google Books' not found only, under a 7.5 s
  deadline for the whole lookup.
- **Answers** say `source: open_library`, and the log says what Open Library answered.
- **OpenAPI and client** gain the new source value and descriptions that name both sources.
- **mimir-cli** shows "new" for any source other than the catalog (the spec's Dependency).

## Technical Context

**Language/Version**: Go 1.27 toolchain, module `go 1.26.0`.

**Primary Dependencies**: none new. Uses the standard library's `net/http` and `encoding/json`.
The singleflight and the 1-per-second gate are written by hand (research R4, R5).

**Storage**: the existing SQLite catalog, with an unchanged schema.

**Testing**:
- `go test -race`;
- `httptest` with the real Open Library answers recorded on 2026-12-13, trimmed;
- `testing/synctest` for the deadlines;
- the existing OpenAPI conformance test, extended;
- a live quickstart against the real services.

**Target Platform**: mimir on the owner's machine (`127.0.0.1`).

**Project Type**: a web service (`services/mimir`) plus a one-line change to the CLI tool.

**Performance Goals**:
- 95% of fallback lookups within 6 s (SC-002);
- never over 8 s (SC-003);
- Google Books lookups no slower (SC-004).

**Constraints**:
- Open Library only after Google Books' not found;
- only edition requests by ISBN, or by OLID for one redirect;
- no credentials; identification is the project name, plus a contact only when the owner sets one
  (never logged);
- at most 1 request per second;
- nothing stored on any Open Library failure.

**Scale/Scope**: one person scanning. About 250 lines for the new package, about 60 for `lookup`
and the handler, the OpenAPI edits, plus tests.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Status |
|---|---|---|
| I. Monorepo, layout | The new code goes in `services/mimir/internal/openlibrary`. The CLI change uses only the public client (`client.Catalog`). | Pass |
| II. OpenTofu | No infrastructure. | N/A |
| III. Spec-first | Spec 005 was reviewed independently and approved by the owner on 2026-12-13. FR-013 was amended at the owner's request the same day (optional contact). | Pass |
| IV. Simplicity, stdlib first | No new module. The singleflight and rate gate are small and hand-written; `x/sync` and `x/time` are not added. | Pass |
| V. Observability | The lookup log line gains `open_library=<outcome>`. The contact address is personal: it is never logged (startup logs only set or unset), and it lives in `.envrc.local`. | Pass |
| Contract (spec 004) | `openapi.yaml` stays the source of truth. The client is regenerated and the conformance test extended (FR-011). | Pass |
| Quality gates | Existing gates, including `openapi-client`. | Pass |
| Stacked PRs, worktree | Worktree `005-open-library`, rebased on `trunk`. The stack is rooted on `trunk` (see the memory "stack on the open stack"). | Pass |

Re-check after Phase 1: unchanged. One design note: research R2 meets the spec's "authors
from the first work, at most 10, partial names kept" with one `jscmd=data` request instead of
one request per author. The behaviour the spec describes is the same: work authors when the
edition has none, at most 10, and no authors rather than no book when that request fails.

## Project Structure

### Documentation (this feature)

```text
specs/005-open-library-fallback/
├── spec.md, plan.md, research.md (R1–R9), data-model.md, quickstart.md
├── contracts/openapi-changes.md         # source enum value, descriptions
├── contracts/open-library-requests.md   # the only requests sent (FR-013)
└── checklists/requirements.md
```

### Source Code

```text
services/mimir/
├── openapi.yaml                       # source enum + descriptions (contracts/openapi-changes.md)
├── client/client.gen.go               # regenerated: client.OpenLibrary
├── main.go                            # Fallback: &openlibrary.Client{Contact: …}; validates MIMIR_OPENLIBRARY_CONTACT
└── internal/
    ├── openlibrary/                   # new
    │   ├── openlibrary.go             # Client.Lookup: requests, checks, mapping, errors
    │   ├── shared.go                  # in-flight map (singleflight) and the 1 s gate
    │   ├── languages.go               # MARC → ISO 639-1 table
    │   ├── openlibrary_test.go
    │   └── testdata/                  # recorded answers (details 9782014002003, 9782070612758; data 9782014002003)
    └── lookup/
        ├── lookup.go                  # Fallback, SourceOpenLibrary, Result.Fallback, 7.5 s deadline
        ├── handler.go                 # outcome mapping, log attribute, "fetched" for any non-catalog source
        ├── lookup_test.go, handler_test.go, openapi_test.go
cmd/mimir-cli/internal/scan/scan.go    # "new" when Source != client.Catalog
cmd/mimir-cli/internal/scan/scan_test.go
CLAUDE.md                              # mimir bullet: Google Books, then Open Library; MIMIR_OPENLIBRARY_CONTACT in .envrc.local
```

**Structure Decision**: Open Library gets its own package, like `googlebooks`, so each source's
parsing and errors stay apart. `lookup` only decides when to call it.

### Stack layers (rooted on `trunk`)

1. **`worktree-005-open-library`**: spec, plan and tasks.
2. **`openlibrary/1-client`**: the `openlibrary` package and its tests. Nothing calls it yet.
3. **`openlibrary/2-fallback`**: the `lookup` changes, handler, `openapi.yaml`, regenerated
   client, `main.go`, the mimir-cli "new" rule, CLAUDE.md.
4. **`openlibrary/3-records`**: live quickstart results and the conformance table.

## Complexity Tracking

No violations.
