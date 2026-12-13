---

description: "Task list for the mimir book lookup service"
---

# Tasks: Book Lookup by Barcode (mimir)

**Input**: Design documents from `specs/001-isbn-lookup/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/http-lookup.md,
quickstart.md

**Tests**: included. The plan lists tests per layer, and the constitution's quality gates need
`go test` to pass. Write each story's tests before its code and see them fail first.

**Organization**: tasks are grouped by user story. Each task also names the stacked-PR layer it
belongs to (plan.md, Stacked PRs). Commit on that layer's branch, then run
`gh stack rebase --upstack`. All work happens in this feature's worktree.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on an unfinished task)
- **[Story]**: US1, US2, US3 from spec.md
- Paths are relative to the repo root. `M` = `services/mimir`.

---

## Phase 1: Setup (layer 1, `mimir/1-barcode`)

**Purpose**: the Go module, lint config and layout notes; the repo has no Go code yet.

- [X] T001 Create the stack: `gh stack init mimir/1-barcode` from the feature branch, then `go mod init github.com/ph/cetautomatix` with `go 1.26` in `go.mod`
- [X] T002 [P] Add `.golangci.yml` (version "2"; linters: default standard plus `gosec`, `misspell`; formatters: `gofmt`, `goimports`)
- [X] T003 [P] Add a Layout section and the mimir run command to `CLAUDE.md`: one module at the root, services in `services/<name>/`, private code in `services/<name>/internal/`, run with `go run ./services/mimir`
- [X] T004 [P] Add Go entries to `.gitignore` (`*.test`, `*.out`) and `mimir.db*` (the local catalog and its WAL files)

---

## Phase 2: Foundational (layer 1, `mimir/1-barcode`)

**Purpose**: barcode parsing, which every story needs.

**⚠️ CRITICAL**: no user story work can begin until this phase is complete.

- [X] T005 Write table tests in `M/internal/barcode/barcode_test.go` for every shape in research R2: ISBN-10 with `X` and `x` (`080442957X`); ISBN-10 → ISBN-13 (`0141036141` → `9780141036144`); EAN-13 978/979 → book; 979 book has empty ISBN10; EAN-13 other prefix → other; 12-digit UPC (`883929247318`) → other; 15/18 digits (`978014103614451299`) → first 13 digits; 14/17 digits → first 12 digits; hyphens and spaces stripped; wrong check digit, letters, `ISBN ` prefix, empty, and more than 32 characters → invalid
- [X] T006 Implement `Parse(s string) (Code, error)` in `M/internal/barcode/barcode.go`: `Code{Kind (Book|Other), ISBN13, ISBN10}`, `ErrInvalid`; length > 32 rejected before any other work; mod-11 for ISBN-10, mod-10 for EAN-13/UPC-A
- [X] T007 Add `FuzzParse` in `M/internal/barcode/barcode_test.go`: `Parse` never panics, and every `Book` result has a 13-digit `ISBN13` with a valid check digit
- [X] T008 Run the gates for layer 1 (`go build`, `go vet`, `go test -race`, `golangci-lint run`, `govulncheck ./...`) and commit

**Checkpoint**: codes parse; the user story phases can begin.

---

## Phase 3: User Story 1 - Look up a book the service has never seen (Priority: P1) 🎯 MVP

**Goal**: a new ISBN is fetched from Google Books, stored with a count of 1, and returned with a
cover link.

**Independent Test**: with an empty catalog and a fake Google Books, `GET /lookup/9780141036144`
returns 200, `source: google_books`, `lookup_count: 1`, an `https` cover, and the row exists.

### Tests for User Story 1

- [X] T009 [P] [US1] Layer 2 (`gh stack add mimir/2-catalog`): tests in `M/internal/catalog/catalog_test.go` against SQLite in `t.TempDir()`: `InsertOrIncrement` of a new book stores every column and returns `lookup_count` 1; `authors` round-trips as a JSON array, "`[]` when none"; missing fields stored as `""`/`0`
- [X] T010 [P] [US1] Layer 3 (`gh stack add mimir/3-googlebooks`): tests in `M/internal/googlebooks/googlebooks_test.go` with `httptest.Server`: request is `GET /books/v1/volumes?q=isbn:<isbn13>` with the key in the `X-Goog-Api-Key` header and not in the URL; picks the first item whose `industryIdentifiers` include the ISBN-13 or ISBN-10; maps all fields; `publishedDate` kept as given; cover from `imageLinks.thumbnail`, falling back to `smallThumbnail`, rewritten `http:` → `https:`; no image → empty cover
- [X] T011 [P] [US1] Layer 4 (`gh stack add mimir/4-lookup`): tests in `M/internal/lookup/lookup_test.go` with fake catalog and fetcher: an unknown book is fetched, inserted, and answered with `source: google_books`; and in `M/internal/lookup/handler_test.go`: 200 body matches contracts/http-lookup.md field for field, `Content-Type: application/json`

### Implementation for User Story 1

- [X] T012 [US1] Layer 2: add `M/internal/catalog/schema.sql` (embedded) with table `books` exactly as data-model.md: `isbn13 TEXT PRIMARY KEY`, `isbn10`, `title TEXT NOT NULL`, `subtitle`, `authors` (JSON array), `publisher`, `published_date` ("as given by the source"), `page_count INTEGER` ("0 when unknown"), `language`, `cover_url` ("`https` only; empty when none"), `lookup_count INTEGER NOT NULL` ("≥ 1; starts at 1"), `first_seen TEXT NOT NULL`, `last_looked_up TEXT NOT NULL` (UTC RFC 3339)
- [X] T013 [US1] Layer 2: implement `Open(ctx, path)` in `M/internal/catalog/catalog.go` (modernc.org/sqlite; WAL; `busy_timeout = 5000`; applies the schema) and `InsertOrIncrement(ctx, Book, now)` as one `INSERT … ON CONFLICT(isbn13) DO UPDATE SET lookup_count = lookup_count + 1, last_looked_up = excluded.last_looked_up RETURNING …` (research R4); add the dependency with `go get modernc.org/sqlite@v1.64` and justify it in the commit message (constitution IV)
- [X] T014 [US1] Layer 3: implement `Client{BaseURL, APIKey, HTTPClient}` and `Lookup(ctx, isbn13) (catalog.Book, error)` in `M/internal/googlebooks/googlebooks.go` with a 2.5 s timeout (research R3)
- [X] T015 [US1] Layer 4: implement the fetch path of the flow in `M/internal/lookup/lookup.go` (`Service` with small `Catalog` and `Fetcher` interfaces; data-model.md flow) and the handler for `GET /lookup/{code}` in `M/internal/lookup/handler.go`, writing one slog line per lookup with `code`, `source`, `outcome`, `status`, `duration_ms` (research R7)
- [X] T016 [US1] Layer 4: implement `M/main.go`: env `GOOGLE_BOOKS_API_KEY` (required; refuse to start naming it), `MIMIR_DB` (default `mimir.db`), `MIMIR_PORT` (default `8080`); listen on `127.0.0.1` only (FR-014); slog JSON to stdout; graceful shutdown on SIGINT/SIGTERM; tests in `M/main_test.go` for the missing key and for the listen address being loopback

**Checkpoint**: quickstart rows (a) and (k) pass against the real Google Books with a key.

---

## Phase 4: User Story 2 - Look up a book the service already knows (Priority: P2)

**Goal**: known books come from the catalog without asking Google Books, and each lookup adds 1.

**Independent Test**: three lookups of the same ISBN return counts 1, 2, 3, and the fake Google
Books was called once.

### Tests for User Story 2

- [X] T017 [P] [US2] Layer 2: tests in `M/internal/catalog/catalog_test.go`: `Increment` on an existing row adds 1, updates `last_looked_up`, and returns the row; on a missing row it reports not found and changes nothing; 100 goroutines calling `InsertOrIncrement` for one new ISBN leave one row with `lookup_count = 100` (SC-003)
- [X] T018 [P] [US2] Layer 4: tests in `M/internal/lookup/lookup_test.go`: a known book is answered with `source: catalog` and the fetcher is not called (FR-004, SC-006); the ISBN-10 and the ISBN-13 of one book hit the same row; a known book is still answered when the fetcher fails (SC-004)

### Implementation for User Story 2

- [X] T019 [US2] Layer 2: implement `Increment(ctx, isbn13, now) (Book, bool, error)` in `M/internal/catalog/catalog.go` as one `UPDATE books SET lookup_count = lookup_count + 1, last_looked_up = ? WHERE isbn13 = ? RETURNING …`
- [X] T020 [US2] Layer 4: put the catalog-first step in front of the fetch in `M/internal/lookup/lookup.go`, per the data-model.md flow

**Checkpoint**: quickstart rows (b), (c), (d), (e) pass.

---

## Phase 5: User Story 3 - Get a clear answer when a lookup can't succeed (Priority: P3)

**Goal**: invalid, not supported, not found, temporary failure and internal error each get their
own status and error code, and none stores or counts anything.

**Independent Test**: a malformed code, a DVD barcode, an unknown ISBN, and a new ISBN with Google
Books down each get the contract's answer; the catalog is unchanged.

### Tests for User Story 3

- [X] T021 [P] [US3] Layer 3: tests in `M/internal/googlebooks/googlebooks_test.go`: `totalItems: 0` and items that don't list the ISBN → `ErrNotFound`; HTTP 429, 5xx, timeout and connection refused → `ErrUnavailable`; HTTP 400/401/403 → `ErrRejected`; no error string contains the API key
- [X] T022 [P] [US3] Layer 4: table tests in `M/internal/lookup/handler_test.go`, one row per contract error: 400 `invalid_code` (incl. 33 characters), 422 `not_supported` (`883929247318`), 404 `not_found`, 503 `temporarily_unavailable` (fetcher unavailable, catalog error), 500 `internal_error` (fetcher rejected); body is `{"error": "<code>"}`; fetcher not called for 400/422 (SC-005); catalog writes never happen; POST → 405

### Implementation for User Story 3

- [X] T023 [US3] Layer 3: implement the error mapping in `M/internal/googlebooks/googlebooks.go` (`ErrNotFound`, `ErrUnavailable`, `ErrRejected`; wrap with `%w`; the key travels only in the header)
- [X] T024 [US3] Layer 4: map parse results and errors to outcomes and answers in `M/internal/lookup/lookup.go` and `M/internal/lookup/handler.go` (data-model.md outcome table); failures add `reason_detail` to the log line; an invalid input is logged cut to 32 characters with control characters removed

**Checkpoint**: quickstart rows (f), (g), (h), (i), (j) pass.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [X] T025 Run the full gates on the top layer: `go build ./...`, `go vet ./...`, `go test -race ./...`, `golangci-lint run`, `govulncheck ./...`
- [X] T026 Run quickstart.md end to end with a real Google Books key (rows a–k) and note the results
- [X] T027 [P] Check every spec acceptance scenario and FR-001–FR-014 against the code one by one, and record the result for the PR descriptions (constitution III)
- [X] T028 [P] Review the logs from T026: no API key, no response bodies, one line per lookup (constitution V)

---

## Dependencies & Execution Order

- **Setup (Phase 1)** → **Foundational (Phase 2)** → user stories.
- **US1** needs Phase 2. **US2** and **US3** need US1's packages to exist (catalog, googlebooks,
  lookup), but don't depend on each other: once US1 is done, they can proceed in parallel.
- **Polish** after all stories.
- Within a story: tests first, then catalog (layer 2) → googlebooks (layer 3) → lookup (layer 4).

### Stack layers

| Layer | Branch | Tasks |
|-------|--------|-------|
| 1 | `mimir/1-barcode` | T001–T008 |
| 2 | `mimir/2-catalog` | T009, T012, T013, T017, T019 |
| 3 | `mimir/3-googlebooks` | T010, T014, T021, T023 |
| 4 | `mimir/4-lookup` | T011, T015, T016, T018, T020, T022, T024 |

Work on a lower layer after a higher one exists means: check out that layer, commit, then
`gh stack rebase --upstack`.

## Parallel Example: User Story 1

```text
T009 catalog tests  |  T010 googlebooks tests  |  T011 lookup tests   (different files)
then T012 → T013 (catalog), T014 (googlebooks), T015 → T016 (lookup, main)
```

US2 and US3 can be done in parallel, in separate worktrees on the same stack, once US1 is in place.

## Implementation Strategy

1. **MVP**: Phases 1–3 (US1). Stop and validate with quickstart (a) and (k).
2. **US2**: catalog-first answers and counts; validate (b)–(e).
3. **US3**: clear failure answers; validate (f)–(j).
4. **Polish**: full gates, quickstart, conformance check, then `gh stack submit` on the owner's
   go-ahead.
