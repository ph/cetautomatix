---
description: "Tasks for the Open Library fallback in mimir"
---

# Tasks: Open Library as mimir's Fallback Source

**Input**: Design documents from `specs/005-open-library-fallback/`

**Prerequisites**: plan.md, spec.md (approved 2026-12-13, FR-013 amended), research.md (R1–R9),
data-model.md, contracts/openapi-changes.md, contracts/open-library-requests.md, quickstart.md

**Tests**: included. The constitution's quality gates require tests for new code, and research R9
sets the strategy.

**Organization**: US1 is "a book missing from Google Books is still found" (P1). US2 is "Open
Library trouble is reported honestly" (P2).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on unfinished tasks)
- **[Story]**: US1 or US2
- Paths are from the repository root. Run commands in the dev shell.

## Stack layers (rooted on `trunk`)

| Layer | Branch | Tasks |
|---|---|---|
| 0 | `worktree-005-open-library` | spec, plan, tasks |
| 1 | `openlibrary/1-client` | T001–T009 |
| 2 | `openlibrary/2-fallback` | T010–T022 |
| 3 | `openlibrary/3-records` | T023–T027 |

---

## Phase 1: Setup

- [ ] T001 Create `services/mimir/internal/openlibrary/doc.go`: "Package openlibrary fetches a
  book's details from Open Library's Books API, as mimir's fallback when Google Books has no entry
  (spec 005)."
- [ ] T002 [P] Copy the recorded Open Library answers into
  `services/mimir/internal/openlibrary/testdata/`: `details-9782014002003.json`,
  `details-9782070612758.json`, `data-9782014002003.json`. They are in
  `/tmp/claude-1000/s/450121442014/scratchpad/ol/testdata/`. If that folder is gone, re-fetch them
  with `curl -A cetautomatix 'https://openlibrary.org/api/books?bibkeys=ISBN:<isbn>&format=json&jscmd=details|data'`,
  and drop `source_records`, `local_id`, `last_modified`, `created`, `latest_revision`,
  `revision`, `subjects`, `physical_dimensions`, `weight` and `classifications` from `details`.

---

## Phase 2: Foundational (the `openlibrary` package)

- [ ] T003 [P] Write `services/mimir/internal/openlibrary/languages.go`: `func languageCode(key
  string) string`. It maps `/languages/<marc>` (an ISO 639-2/B code) to ISO 639-1 through a
  table of at least these: eng→en, fre→fr, ger→de, spa→es, ita→it, por→pt, dut→nl, swe→sv,
  dan→da, nor→no, fin→fi, ice→is, pol→pl, cze→cs, slo→sk, hun→hu, rum→ro, bul→bg, gre→el,
  rus→ru, ukr→uk, srp→sr, hrv→hr, slv→sl, tur→tr, ara→ar, heb→he, per→fa, hin→hi, ben→bn,
  urd→ur, chi→zh, jpn→ja, kor→ko, vie→vi, tha→th, ind→id, may→ms, tgl→tl, cat→ca, baq→eu,
  glg→gl, wel→cy, gle→ga, lat→la, epo→eo, lit→lt, lav→lv, est→et, alb→sq, arm→hy, geo→ka,
  afr→af, swa→sw. Anything else, or a malformed key, gives "" (research R7).
- [ ] T004 Write `services/mimir/internal/openlibrary/shared.go` (research R4, R5):
  - **`type gate struct { mu sync.Mutex; interval time.Duration; next time.Time }`** with
    `func (g *gate) wait(ctx context.Context) error`.
    - It reserves the next start time (`max(now, next)`), sets `next = start + interval`, and
      sleeps until `start`.
    - If `ctx` has a deadline before `start`, it returns `ErrUnavailable` at once and releases its
      reservation (sets `next` back) so later callers aren't delayed. If `ctx` ends while
      sleeping, it returns `ErrUnavailable`.
    - Use a `time.Timer` and select on `ctx.Done()`.
  - **`type flight struct { mu sync.Mutex; calls map[string]*call }`** and
    `type call struct { done chan struct{}; book catalog.Book; err error }`, with
    `func (f *flight) do(ctx context.Context, key string, fn func() (catalog.Book, error)) (catalog.Book, error)`.
    - The first caller for a key runs `fn` in a goroutine and closes `done`; later callers share
      it.
    - Every caller selects on `done` and its own `ctx.Done()`; when its context ends first it
      returns `ErrUnavailable`.
    - The key is removed when `fn` returns, so later lookups fetch again.
- [ ] T005 Write `services/mimir/internal/openlibrary/openlibrary.go` (research R1–R4, R7,
  contracts/open-library-requests.md).
  - **Constants**: `DefaultBaseURL = "https://openlibrary.org"`, `DefaultTimeout = 3500 *
    time.Millisecond`, `DefaultBudget = 4500 * time.Millisecond`, `maxBody = 1 << 20`,
    `maxAuthors = 10`.
  - **Errors**: `ErrNotFound = errors.New("open library: no edition for this ISBN")`,
    `ErrUnavailable = errors.New("open library: unavailable")`.
  - **`type Client struct`** with:
    - `BaseURL string`, `HTTP *http.Client` (default: a client with no cookie jar),
      `Timeout, Budget time.Duration`, and `Contact string`;
    - unexported `once sync.Once`, `gate *gate`, `flight *flight`, set up lazily.
  - **`func ValidateContact(s string) (string, error)`**: trims `s`. "" is valid and means no
    contact. Otherwise it must be 1–254 characters, contain no control characters and none of
    `( ) ;`. The error text must not contain the value.
  - **User-Agent**: `mimir (cetautomatix)`, or `mimir (cetautomatix; <Contact>)`. The gate
    interval is `time.Second` without a contact and `334 * time.Millisecond` with one.
  - **`func (c *Client) Lookup(ctx context.Context, code barcode.Code) (catalog.Book, error)`**:
    returns `c.flight.do(ctx, code.ISBN13, func() { return c.fetch(context.WithoutCancel(ctx),
    code) })`.
  - **`fetch`** first sets `budget := context.WithTimeout(base, Budget)`.
    1. **Edition**: `get(context.WithTimeout(budget, Timeout), "ISBN:"+code.ISBN13, "details")`.
    2. **One redirect**: if `details.type.key == "/type/redirect"` and `location` matches
       `^/books/OL\d+M$`, call `get(…, "OLID:"+id, "details")` once. A second redirect, a
       `/type/delete`, or a missing key in the answer gives `ErrNotFound`.
    3. **ISBN check**: if `isbn_13` or `isbn_10` lists anything, one of them must equal
       `code.ISBN13` or `code.ISBN10` (`strings.EqualFold` for the X), else `ErrNotFound`.
    4. An empty `title` gives `ErrUnavailable` (FR-005).
    5. **Mapping** (research R7): `Title`, `Subtitle`, `Authors` from `authors[].name` (order
       kept, exact duplicates dropped, at most 10), `Publisher = publishers[0]`,
       `PublishedDate = publish_date`, `PageCount = number_of_pages`,
       `Language = languageCode(languages[0].key)`, and
       `CoverURL = "https://covers.openlibrary.org/b/id/<covers[0]>-M.jpg"` when `covers[0] > 0`,
       else "". ISBN13 and ISBN10 come from `code`.
    6. **Authors fallback**: if no authors, call `get(budget, <same bibkey>, "data")` and take
       `authors[].name` with the same rules. Any error there leaves `Authors` empty and does not
       fail the lookup.
  - **`get(ctx, bibkey, jscmd)`**:
    - `c.gate.wait(ctx)` first.
    - `GET <BaseURL>/api/books?bibkeys=<bibkey>&format=json&jscmd=<jscmd>` with `User-Agent` and
      `Accept: application/json` only.
    - 200: decode `io.LimitReader(body, maxBody+1)` into `map[string]json.RawMessage`. More than
      `maxBody` bytes or bad JSON gives `ErrUnavailable`. An empty map gives `ErrNotFound`.
    - Any other status, a network error or a timeout gives `ErrUnavailable`, wrapped with the
      detail: `fmt.Errorf("%w: HTTP %d", ErrUnavailable, code)`.
  - **Types**: unexported `details struct` (Title, Subtitle string; Authors []struct{Name string};
    Publishers []string; PublishDate string `json:"publish_date"`; NumberOfPages int
    `json:"number_of_pages"`; Languages []struct{Key string}; Covers []int; ISBN13, ISBN10
    []string; Type struct{Key string}; Location string) and `data struct` (Authors
    []struct{Name string}). The `jscmd=details` answer wraps the edition as
    `{"<bibkey>": {"details": {...}}}`; `jscmd=data` is `{"<bibkey>": {...}}`.
- [ ] T006 [P] Write `services/mimir/internal/openlibrary/languages_test.go`: a table with
  `/languages/fre`→fr, `/languages/eng`→en, `/languages/xyz`→"", ""→"" and `fre`→"" (no prefix).
- [ ] T007 Write `services/mimir/internal/openlibrary/shared_test.go`.
  - **gate**, under `testing/synctest`: three waits 1 s apart; a wait whose deadline is before its
    slot returns `ErrUnavailable` at once and doesn't push back the next caller; a cancelled wait
    returns `ErrUnavailable`.
  - **flight**: 100 goroutines with one key give 1 call to `fn`, and all get its result. A caller
    whose context is cancelled returns `ErrUnavailable` while the others still get the result. A
    new call after completion runs `fn` again.
- [ ] T008 Write `services/mimir/internal/openlibrary/openlibrary_test.go` against an `httptest`
  server that records each request's path, query and headers and serves from `testdata/` by
  `bibkeys` and `jscmd`. Use `Client{BaseURL: srv.URL, HTTP: srv.Client()}` with a short gate
  interval for speed: add an unexported `interval time.Duration` override on `Client` for tests.
  - **Found 9782014002003**:
    - Book = title `Le meilleur d’Asterix et Obelix - Idéfix` (U+2019), publisher
      `Editions Albert René`, date `2015`, page count 0, language "";
    - cover `https://covers.openlibrary.org/b/id/14569827-M.jpg`;
    - authors `[René Goscinny, Albert Uderzo]` from `data`;
    - ISBN13 `9782014002003`, ISBN10 `2014002007`;
    - exactly 2 requests: `details`, then `data`.
  - **Found 9782070612758**: language `fr`, 120 pages, author `Antoine de Saint-Exupéry` from
    `details`, and only 1 request.
  - **Table cases**:
    - `{}` → `ErrNotFound`;
    - a redirect to `/books/OL1M` followed once (2 requests, the second with `bibkeys=OLID:OL1M`);
    - a redirect to a redirect → `ErrNotFound`;
    - `/type/delete` → `ErrNotFound`;
    - `isbn_13: ["9780000000001"]` → `ErrNotFound`;
    - no ISBNs → found;
    - `isbn_10: ["080442957x"]` for code 9780804429573 → found;
    - empty title → `ErrUnavailable`;
    - 429, 500 and 404 → `ErrUnavailable`;
    - malformed JSON → `ErrUnavailable`;
    - a body over 1 MiB → `ErrUnavailable`;
    - a handler that sleeps past a shortened `Timeout` → `ErrUnavailable`;
    - `covers: [-1]` → empty cover;
    - 12 authors with 2 duplicates → 10 unique, in order;
    - a `data` request that returns 500 → found with no authors.
  - **Requests**: every request uses only path `/api/books` with query keys `bibkeys`, `format`,
    `jscmd`, sends `User-Agent: mimir (cetautomatix)`, and sends no `Cookie` or `Authorization`
    header. With `Contact: "me@example.org"` the agent is `mimir (cetautomatix; me@example.org)`.
  - **`ValidateContact`**: "" ok; "  me@example.org " → trimmed; 255 characters, `a)b`, `a;b`,
    `a(b` and "a\nb" → error whose text doesn't contain the value.
  - **Shared fetch**: 100 concurrent `Lookup`s for one code against a slow handler give 1
    `details` request and 100 equal books.
  - Run with `-race`.
- [ ] T009 Run `nix develop .#ci -c scripts/check` on `openlibrary/1-client`. Nothing calls the
  package yet, and every gate passes.

**Checkpoint**: Open Library can be queried safely; mimir doesn't use it yet.

---

## Phase 3: User Story 1 — A book missing from Google Books is still found (P1) 🎯

**Goal**: after Google Books' not found, the book comes from Open Library, is stored with count
1, and is answered with `source: open_library`. Catalog hits and Google Books hits never reach
Open Library (FR-001–FR-004, FR-006, FR-009, FR-011, FR-012).

**Independent Test**: `TestLookupFallback` with fake fetchers. Live: quickstart rows a–f.

- [ ] T010 [US1] Update `services/mimir/internal/lookup/lookup.go` (research R8, data-model
  "Lookup flow").
  - Add `SourceOpenLibrary Source = "open_library"`.
  - Add `Fallback Fetcher` to `Service`, documented "consulted only when Fetcher reports
    googlebooks.ErrNotFound; may be nil".
  - Add `Fallback string` to `Result`: "", `found`, `not_found` or `unavailable`.
  - In `Lookup`, when `errors.Is(err, googlebooks.ErrNotFound) && s.Fallback != nil`:
    - call `s.Fallback.Lookup(ctx, code)`;
    - `openlibrary.ErrNotFound` → return `Result{ISBN13, Source: SourceOpenLibrary, Fallback:
      "not_found"}` with the error;
    - any other error → the same with `Fallback: "unavailable"`, and the error wrapped so that
      `errors.Is(err, openlibrary.ErrUnavailable)` holds;
    - success → set the scanned ISBNs, `InsertOrIncrement`, and return
      `Result{Book, Source: SourceOpenLibrary, Fallback: "found"}`.
  - Wrap the whole lookup in `context.WithTimeout(ctx, lookupDeadline)`, where
    `var lookupDeadline = 7500 * time.Millisecond`, after parsing (research R6).
  - Update the package doc: "otherwise from Google Books, or from Open Library when Google Books
    has no entry".
- [ ] T011 [US1] Update `services/mimir/internal/lookup/handler.go`.
  - `outcome`: `openlibrary.ErrNotFound` → not_found/404, alongside `googlebooks.ErrNotFound`.
    `openlibrary.ErrUnavailable` → temporary_failure/503.
  - On success the log outcome is `fetched` whenever `res.Source != SourceCatalog`.
  - When `res.Fallback != ""`, add `slog.String("open_library", res.Fallback)` to the log
    attributes, on both success and failure (FR-012).
- [ ] T012 [US1] Update `services/mimir/openapi.yaml` exactly as contracts/openapi-changes.md
  lists:
  - info and operation descriptions; the 404 and 503 descriptions;
  - `published_date` and `cover_url` descriptions;
  - the `source` enum `[catalog, google_books, open_library]` and its description;
  - the `Error.error` value descriptions.

  Then run `go generate ./services/mimir/client` and commit the regenerated
  `services/mimir/client/client.gen.go`, which must contain `OpenLibrary BookSource =
  "open_library"`.
- [ ] T013 [US1] Wire it in `services/mimir/main.go`.
  - `config` gains `olContact string`. `loadConfig` sets it from
    `openlibrary.ValidateContact(getenv("MIMIR_OPENLIBRARY_CONTACT"))`. On error it returns
    `errors.New("environment variable MIMIR_OPENLIBRARY_CONTACT is not a valid contact: 1–254
    characters, no control characters or ( ) ;")`, without the value.
  - `lookup.Service{…, Fallback: &openlibrary.Client{Contact: c.olContact}}`.
  - The "listening" log adds `"open_library_contact", "set"` or `"unset"`, never the value.
- [ ] T014 [US1] Update `cmd/mimir-cli/internal/scan/scan.go` line ~177: "new" when `b.Source !=
  client.Catalog` (spec Dependency). In `cmd/mimir-cli/internal/scan/scan_test.go`, add a Row
  case with `Source: client.OpenLibrary` that ends `· new`.
- [ ] T015 [US1] Extend `services/mimir/internal/lookup/lookup_test.go` with a `fakeFallback`
  (book, err, call count), next to the existing `fakeFetcher`.
  - **`TestLookupFallback`**: Google Books `ErrNotFound` with Open Library found gives source
    `open_library`, `Fallback` "found", count 1, and the scanned ISBNs stored even when the fake
    returns other ISBNs. A second lookup is a catalog hit with count 2, and neither fetcher is
    called again.
  - **`TestFallbackNotUsed`**: a table in which the Fallback call count must stay 0:
    - an invalid code;
    - a non-book EAN;
    - a stored book;
    - a Google Books hit;
    - Google Books `ErrUnavailable`;
    - Google Books `ErrRejected` (FR-002, SC-008).
  - **`TestFallbackNotFound`**: both not found gives an error that `errors.Is` matches
    `openlibrary.ErrNotFound`, `Fallback` "not_found", and nothing stored.
  - **`TestNilFallback`**: Google Books not found with `Fallback` nil keeps today's answer.
  - **`TestConcurrentFallbackRealCatalog`**: with the real catalog (as
    `TestConcurrentFirstLookupsRealCatalog`) and a real `openlibrary.Client` against an
    `httptest` server serving `testdata/details-9782014002003.json`, 100 concurrent lookups give
    one record with count 100, each answer `open_library`, and at most 1 `details` request
    (SC-007).
- [ ] T016 [US1] Extend `services/mimir/internal/lookup/handler_test.go`:
  - an `open_library` success answers 200 with `"source":"open_library"`;
  - the log line has `outcome=fetched` and `open_library=found`;
  - a catalog hit's log line has no `open_library` attribute.
- [ ] T017 [US1] Extend `services/mimir/internal/lookup/openapi_test.go`.
  - In `TestGeneratedClient`'s "book" case, add a run where Google Books has no entry and a fake
    Fallback has the book, expecting `client.OpenLibrary` and count 1.
  - Add an `outcomeCases` entry answered from a fake Fallback, so `TestOpenAPICoverage` sees
    `open_library` (FR-011).
  - Add a 404 case from `openlibrary.ErrNotFound`.
- [ ] T018 [P] [US1] Extend `services/mimir/main_test.go`: `TestLoadConfigDefaults` expects
  `olContact == ""`. A new `TestLoadConfigContact` table covers `" me@example.org "` → trimmed
  and `"a) b"` → error not containing `a) b`. In `TestRunServesAndStops`, with a contact set, the
  output contains `"open_library_contact":"set"` and not the address.

**Checkpoint**: US1 works end to end against fakes.

---

## Phase 4: User Story 2 — Open Library trouble is reported honestly (P2)

**Goal**: when Open Library is unreachable, slow, rate-limited or unusable, the answer is
"temporarily unavailable", nothing is stored, and no lookup takes longer than 8 s (FR-005,
FR-008, FR-010, SC-003, SC-005, SC-006).

**Independent Test**: `TestFallbackUnavailable` and `TestLookupDeadline`. Live: quickstart rows g
and h.

- [ ] T019 [US2] Add `TestFallbackUnavailable` to `services/mimir/internal/lookup/lookup_test.go`.
  Google Books `ErrNotFound` with the Fallback returning `openlibrary.ErrUnavailable`, or a bare
  `errors.New("boom")`, gives an error matching `openlibrary.ErrUnavailable`, `Fallback`
  "unavailable", no record stored and no count changed. The handler maps it to 503
  `temporarily_unavailable` (extend `TestHandlerErrors`), and the log has
  `open_library=unavailable`.
- [ ] T020 [US2] Add `TestLookupDeadline` to `services/mimir/internal/lookup/lookup_test.go` under
  `testing/synctest`. Google Books blocks until its context ends, then returns `ErrNotFound` at
  the end of its 2.5 s budget. The fake Fallback blocks until its context ends. The lookup must
  return within `lookupDeadline` (7.5 s of fake time) with an unavailable error. Assert that
  `time.Since(start) <= 7500*time.Millisecond` inside the bubble.
- [ ] T021 [US2] Add to `services/mimir/internal/openlibrary/openlibrary_test.go`: with a server
  that never answers, `Lookup` returns `ErrUnavailable` within `Budget`, using synctest or a
  shortened `Budget`. With a gate already reserved past the deadline, it returns `ErrUnavailable`
  without sending a request.
- [ ] T022 [P] [US2] Update `CLAUDE.md`'s mimir bullet: "with a local SQLite catalog and Google Books as the
  source, falling back to Open Library when Google Books has no entry (spec
  `specs/005-open-library-fallback/`)". Add under Dev environment: "`MIMIR_OPENLIBRARY_CONTACT`
  (optional, an email for Open Library's higher rate limit) also goes in `.envrc.local`."

**Checkpoint**: both stories done; every gate passes on `openlibrary/2-fallback`.

---

## Phase 5: Polish and records

- [ ] T023 Run `nix develop .#ci -c scripts/check` on each layer before pushing. CI passes on
  each PR.
- [ ] T024 [P] Run `govulncheck ./...`: 0 vulnerabilities reached. `git diff origin/trunk -- go.mod
  go.sum` is empty (no new module).
- [ ] T025 Live quickstart (rows a–j) with the real Google Books key from `.envrc.local` (never
  printed) and the real Open Library, on a fresh catalog. Record the times for row a (SC-001,
  SC-002), and check that the key and the contact appear in no log line.
- [ ] T026 Conformance table (constitution III) in the layer-3 PR: US1 1–4, US2 1–3, edge cases,
  FR-001–FR-013, SC-001–SC-008, each with its evidence.
- [ ] T027 Record the results in `specs/005-open-library-fallback/tasks.md` and `quickstart.md` on
  `openlibrary/3-records`.

---

## Dependencies & Execution Order

- **Setup → Foundational**: T001 → T002, T003 in parallel → T004 → T005 → T006 (parallel), T007,
  T008 → T009.
- **US1** needs Foundational: T010 → T011 → T012 → T013. T014 and T018 can run any time after T012
  and T013. T015–T017 come after T010–T012.
- **US2** needs T010 and T011: T019, T020; T021 needs only Foundational. T022 can run any time.
- **Polish**: T023 on every layer, T024 in parallel, T025–T027 last.

## Parallel Examples

```text
Foundational: T003 (languages.go) ‖ T002 (testdata) ‖ T006 (languages_test.go)
US1:          T014 (mimir-cli scan) ‖ T018 (main_test) ‖ T015–T017 (lookup tests)
US2:          T021 (openlibrary test) ‖ T019–T020 (lookup tests)
```

## Implementation Strategy

- **Layer 1**: the `openlibrary` package alone, fully tested against recorded answers.
- **Layer 2**: US1 and US2 together. Both live in `lookup.Lookup`'s fallback branch, and US2's
  checks are its error paths, so the layer passes the gates on its own.
- **Layer 3**: live results, records, conformance.
- **MVP**: layers 1 and 2. SC-001 (the Astérix album found, stored and counted) is checked live in
  T025.
