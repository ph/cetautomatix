---
description: "Tasks for the read-only catalog search page"
---

# Tasks: Search the Book Catalog in a Browser

**Input**: Design documents from `specs/007-catalog-search/`

**Prerequisites**: plan.md, spec.md (approved 2026-12-13), research.md (R1–R11), data-model.md,
contracts/search-api.md, contracts/page.md, quickstart.md

**Tests**: included. The constitution's gates require tests for new code, and research R11 sets
the strategy.

**Organization**: the spec has one story, US1 "Find a book in the catalog" (P1). The guard
(FR-009) protects every mimir route, the existing lookups included. It is foundational and ships
first.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on unfinished tasks)
- **[Story]**: US1
- Paths are from the repository root. Run commands in the dev shell.

## Stack layers (rooted on `trunk`)

| Layer | Branch | Tasks |
|---|---|---|
| 0 | `worktree-007-catalog-search` | spec, plan, tasks |
| 1 | `catalogsearch/1-guard` | T001–T005 |
| 2 | `catalogsearch/2-search-api` | T006–T014 |
| 3 | `catalogsearch/3-page` | T015–T027 |
| 4 | `catalogsearch/4-records` | T028–T031 |

---

## Phase 1: Setup

- [X] T001 Create `services/mimir/internal/guard/doc.go`: "Package guard refuses requests that
  could come from another web site through the owner's browser: a foreign Host (DNS rebinding)
  or a request the browser marks as cross-site (spec 007 FR-009)."

---

## Phase 2: Foundational — the guard on every route (layer 1)

**Purpose**: FR-009 for every request mimir serves. It closes today's hole, where any site's
`<img src=http://127.0.0.1:8080/lookup/…>` raises lookup counts.

- [X] T002 Write `services/mimir/internal/guard/guard.go` (research R6, data-model "Guard
  decision"): `func New(next http.Handler, port string, logger *slog.Logger) http.Handler`.
  - **Allowed hosts**: exactly `localhost:<port>`, `127.0.0.1:<port>` and `[::1]:<port>`,
    compared case-insensitively on the host name. `r.Host` must equal one of them. Otherwise
    refuse with `reason=host`.
  - **Sec-Fetch-Site**: `cross-site` or `same-site` → refuse with `reason=cross_site`.
    `same-origin`, `none` or absent → continue.
  - **Origin**: when `Sec-Fetch-Site` is absent and `Origin` is present, it must equal
    `http://` + one of the allowed hosts. `Origin: null` is refused. Otherwise refuse with
    `reason=cross_site`.
  - **Refusal**:
    - status 403, `Content-Type: text/plain; charset=utf-8`, body `forbidden\n`;
    - one log line `logger.Warn("rejected", "reason", …, "method", r.Method, "path",
      sanitized r.URL.Path, "status", 403)`;
    - never log `r.URL.RawQuery`, `RequestURI`, the Host value or the Origin value (all
      attacker-chosen);
    - limit the logged path to 64 bytes with control characters removed, as the lookup handler
      does for codes.
  - It never adds CORS headers.
- [X] T003 Wire it in `services/mimir/main.go`.
  - In `run`, after `net.Listen`, take the actual port from `ln.Addr()` (so `MIMIR_PORT=0` in
    tests works).
  - Set `srv.Handler = guard.New(mux, port, logger)` before `srv.Serve(ln)`.
  - `newServer` keeps building the server; only the handler is set later.
- [X] T004 Write `services/mimir/internal/guard/guard_test.go`, a table over
  `httptest.NewRequest` with a handler that records whether it was called.
  - **Passes**:
    - Host `127.0.0.1:8099`, `localhost:8099`, `LOCALHOST:8099`, `[::1]:8099`, with no
      browser headers (like mimir-cli);
    - `Sec-Fetch-Site: same-origin`;
    - `Sec-Fetch-Site: none`;
    - `Origin: http://localhost:8099` without `Sec-Fetch-Site`.
  - **Refused with `reason=host`**:
    - Host `evil.example:8099`;
    - `127.0.0.1:9999`;
    - `127.0.0.1` without a port;
    - `localhost.evil.example:8099`;
    - an empty Host.
  - **Refused with `reason=cross_site`**:
    - `Sec-Fetch-Site: cross-site`;
    - `same-site`;
    - `Origin: https://evil.example` without `Sec-Fetch-Site`;
    - `Origin: null`;
    - `Origin: http://localhost:9999`.
  - **For refusals, check**:
    - 403 with body `forbidden\n`;
    - the next handler wasn't called;
    - exactly one JSON log line with that reason;
    - no log line contains `evil.example`, a query marker `q=SECRET`, or the Origin value.
  - **Run with `-race`.**
- [X] T005 Extend `services/mimir/main_test.go`'s `TestRunServesAndStops`.
  - A request to `http://127.0.0.1:<port>/lookup/12345` with `Sec-Fetch-Site: cross-site`
    answers 403.
  - The same request without it still answers 400.
  - Update `services/mimir/openapi.yaml`'s `info.description` with the 403 rule, exactly as
    contracts/search-api.md "Other changes" words it (the 403 sentence only). Add a test case
    in `services/mimir/internal/lookup/openapi_test.go`'s `TestPlainTextAnswers` only if that
    test drives `main`'s handler; otherwise leave it.
  - Run `nix develop .#ci -c scripts/check` on `catalogsearch/1-guard`: every gate passes.

**Checkpoint**: every mimir route refuses cross-site and foreign-host requests; mimir-cli works
unchanged.

---

## Phase 3: User Story 1 — Find a book in the catalog (P1) 🎯

**Goal**: the owner opens `http://127.0.0.1:<port>/`, types part of a title, author, publisher
or an ISBN, and sees the matching books (FR-001–FR-014).

**Independent Test**:
- `go test ./services/mimir/...` (matcher tables, read-only, contract).
- `npm test` in `services/mimir/web`.
- Live: quickstart rows a–q.

### Search request (layer 2)

- [X] T006 [P] [US1] Add read-only methods to `services/mimir/internal/catalog/catalog.go`.
  - `func (s *Store) Size(ctx) (int, error)`: `SELECT COUNT(*) FROM books`.
  - `func (s *Store) Get(ctx, isbn13 string) (Book, bool, error)`: `SELECT … WHERE isbn13 = ?`,
    reusing `scan`.
  - `func (s *Store) Each(ctx, fn func(Book) error) error`: `SELECT … ORDER BY last_looked_up
    DESC, isbn13 ASC`. It stops and returns the error when `fn` returns one.
  - Only `SELECT` statements, with no transaction that writes.
  - Tests in `services/mimir/internal/catalog/catalog_test.go`: counts, a missing ISBN gives
    `ok=false`, order, stopping early.
- [X] T007 [P] [US1] Write `services/mimir/internal/search/normalise.go` (data-model
  "Normalised text").
  - `func normalise(s string) string`, steps in this order:
    1. NFD, then remove `unicode.Mn`, using `golang.org/x/text/unicode/norm`, `.../runes` and
       `.../transform`;
    2. `strings.ToLower`;
    3. map U+2019, U+2018, U+02BC and `` ` `` to `'`;
    4. collapse white space with `strings.Fields` and join with `" "`.
  - `func recordText(b catalog.Book) string`: `normalise(title + " " + subtitle + " " +
    strings.Join(authors, " ") + " " + publisher + " " + isbn13 + " " + isbn10)`.
  - Run `go get golang.org/x/text@latest`, so it moves from `// indirect` to a direct
    requirement, then `go mod tidy`.
  - Tests in `normalise_test.go`:
    - `Idéfix` → `idefix`;
    - `ASTÉRIX` → `asterix`;
    - `d’Asterix` → `d'asterix`;
    - `  a \t b ` → `a b`;
    - `Ærø` keeps `æ` and `ø` (they have no decomposition);
    - an empty string.
- [X] T008 [US1] Write `services/mimir/internal/search/search.go` (research R3, R4, R5).
  - `type Catalog interface { Size(ctx) (int, error); Get(ctx, string) (catalog.Book, bool,
    error); Each(ctx, func(catalog.Book) error) error }`.
  - `const MaxQuery = 200`, `const MaxBooks = 100`.
  - `type Result struct { CatalogSize, Matches int; Books []catalog.Book; Mode string }`.
  - `func Run(ctx, c Catalog, q string) (Result, error)`:
    - If `q` isn't valid UTF-8, or `utf8.RuneCountInString(q) > MaxQuery`, return
      `ErrInvalidQuery`.
    - **empty mode**: `strings.TrimSpace(q) == ""` → `Size` only.
    - **isbn mode**: remove spaces and hyphens. When the remainder `barcode.Parse`s with
      `Kind == barcode.Book`, then `Size` and `Get(code.ISBN13)` → 0 or 1 book.
    - **text mode**: split `normalise(q)` on spaces. `Each` over all records keeps those whose
      `recordText` contains every word, counts them, and appends while `len < MaxBooks`. Then
      `Size`.
    - Catalog errors are returned wrapped with `ErrUnavailable`.
- [X] T009 [US1] Write `services/mimir/internal/search/handler.go`:
  `func Register(mux *http.ServeMux, c Catalog, logger *slog.Logger)` registers
  `GET /search`.
  - **Answers**:
    - JSON `{"catalog_size","matches","books"}`; each book is
      `{isbn13,title,subtitle,authors,publisher,published_date,cover_url,lookup_count}`;
      `authors` is never null;
    - `Content-Type: application/json`;
    - `X-Content-Type-Options: nosniff`;
    - `Referrer-Policy: no-referrer`;
    - 400 `{"error":"invalid_query"}`;
    - 503 `{"error":"temporarily_unavailable"}`.
  - **Log**: exactly one line, `logger.Info("search", "mode", …, "outcome",
    "ok|invalid_query|temporary_failure", "matches", n, "status", …, "duration_ms", …)`, plus
    `reason_detail` on 503 (`Warn`/`Error` levels as in the lookup handler). It never includes
    `q`, `r.URL.RawQuery` or `RequestURI` (FR-012).
  - Register it in `services/mimir/main.go` with the same `store`.
- [X] T010 [US1] Update `services/mimir/openapi.yaml` exactly as contracts/search-api.md says:
  - path `/search` with operationId `searchCatalog`, parameter `q`, and responses 200/400/503;
  - schemas `SearchResult` and `CatalogBook`, both `additionalProperties: false` with every
    field required;
  - `invalid_query` added to `Error.error`, with its description;
  - the `info.description` paths sentence.

  Then run `go generate ./services/mimir/client` and commit the regenerated
  `services/mimir/client/client.gen.go`.
- [X] T011 [US1] Update `services/mimir/internal/lookup/openapi_test.go` for two operations.
  - Replace `lookupOperation`'s "exactly one path" check with `operation(t, doc, path)`, and
    assert the paths are exactly `/lookup/{code}` and `/search`.
  - Extend `TestHandlerMatchesOpenAPI` and `TestOpenAPICoverage` with `/search` cases driven
    through a mux holding both `lookup.Register` and `search.Register` over a fake catalog:
    - empty query;
    - text match;
    - ISBN match;
    - no match;
    - over 100 matches;
    - 201-character query (400);
    - a failing catalog (503).
  - Coverage then requires statuses 200, 400 and 503 on `/search`, and `invalid_query` in the
    produced error codes.
  - `TestGeneratedClient` gains a `SearchCatalogWithResponse` call that decodes `JSON200`.
- [X] T012 [US1] Write `services/mimir/internal/search/search_test.go`.
  - **SC-002**, a fixed catalog of about 12 books including:
    - the Astérix album (`Le meilleur d’Asterix et Obelix - Idéfix`, René Goscinny, Albert
      Uderzo, Editions Albert René, 9782014002003/2014002002);
    - Dune (Frank Herbert, 9780441013593);
    - 1984 (George Orwell);
    - a book with title `<script>alert(1)</script>`;
    - a title holding `100% _wild_ "quotes" \back*`;
    - a book with no title.
  - **SC-002, a table of at least 20 queries with their exact ISBN-13 sets**:
    - `idefix`, `IDÉFIX`, `asterix uderzo`, `asterix herbert` (none), `gosc`, `d'asterix`,
      `d’asterix`, `albert rené`;
    - `9782014002003`, `2014002002`, `978-2-01-400200-3`, `978 2 01 400200 3`;
    - `9782014002004` (bad check digit → text mode → none), `2014002002 asterix` (text →
      match), `978201` (text → partial ISBN match);
    - `herbert`, `100%`, `_wild_`, `\back*`, `"quotes"`, `zzzz`, empty and spaces.
  - **Over 100**: 150 matching records give `Matches == 150`, 100 books, newest first, and ties
    ordered by ISBN-13.
  - **Errors**: a 200-character query works; a 201-character query and invalid UTF-8 give
    `ErrInvalidQuery`; a failing `Each` gives `ErrUnavailable`.
  - **SC-003**, with the real `catalog.Store` in a temp file:
    1. fill it with 50 books through `InsertOrIncrement`;
    2. hash every row: `SELECT *` ordered by isbn13, concatenated, SHA-256;
    3. run 200 searches of every mode through the handler;
    4. hash again; the two hashes must be equal.
- [X] T013 [US1] Write `services/mimir/internal/search/handler_test.go`.
  - Answer shapes and headers for the 200, 400 and 503 cases.
  - The log has exactly one `search` line per request, with `mode`, `outcome`, `matches`,
    `status` and `duration_ms`.
  - FR-012: search for `SECRETMARKER` and confirm the string appears in no log line, including
    one that goes through `guard.New`, `lookup.Register` and `search.Register` together.
- [X] T014 [US1] Add `services/mimir/internal/search/load_test.go`.
  - **SC-009**: a real catalog with 10,000 generated records. One goroutine runs 10 searches a
    second for 5 s, of mixed modes. Meanwhile 50 lookups of new ISBNs run through
    `lookup.Service` with a fake fetcher, alongside 50 catalog hits. Every lookup succeeds, and
    each catalog-hit lookup takes under 1 s (spec 001 SC-002 bound for catalog hits).
  - **SC-001**: `BenchmarkSearch10k` covers a text query, a two-word query and an ISBN query
    over the same 10,000 rows. Record the ns/op in tasks.md, then check it with T028.
  - Skip the load test under `-short`.
  - Run `nix develop .#ci -c scripts/check` on `catalogsearch/2-search-api`: all gates pass.

### The page (layer 3)

- [X] T015 [US1] Add Node to the dev environment in `flake.nix`.
  - Add `pkgs.nodejs_24` to `gateTools`, so both shells get it.
  - Run `nix fmt`; `statix check .` and `deadnix .` stay clean.
  - Check that `nix develop .#ci -c node --version` prints `v24.22.3`.
- [X] T016 [US1] Scaffold `services/mimir/web/` (research R1, R2).
  - `go.mod` containing only `module ignore` and a comment line explaining why
    (`node_modules` must not be seen by `go ./...`).
  - `package.json`:
    - `"private": true`, `"type": "module"`;
    - `engines.node` `>=24`;
    - scripts:
      - `dev`: `vite`;
      - `build`: `vite build`;
      - `test`: `vitest run`;
      - `typecheck`: `tsc --noEmit -p tsconfig.app.json`;
      - `lint`: `eslint .`;
      - `format`: `prettier --write .`;
      - `format:check`: `prettier --check .`;
      - `gen:api`: `openapi-typescript ../openapi.yaml -o src/api/schema.d.ts`.
  - Install the R2 packages with `npm install` (`--save-dev` for build and dev tools) and
    commit `package-lock.json`.
  - `vite.config.ts`:
    - `react({ babel: { plugins: [["babel-plugin-react-compiler"]] } })` and `tailwindcss()`;
    - `build.outDir: "../internal/webui/dist"`, `emptyOutDir: true`, `assetsDir: "assets"`;
    - `base: "/"`;
    - `server.proxy` for `/search` to `http://127.0.0.1:8080` for `npm run dev`;
    - a Vitest `test` block with `environment: "jsdom"`.
  - `tsconfig.json`, `tsconfig.app.json` and `tsconfig.node.json`: strict, `@/*` → `src/*`.
  - `index.html` with `<title>mimir — catalog</title>`, no inline script or style (the CSP
    forbids them).
  - `.prettierrc` (`{}`) and `.prettierignore` (`node_modules`, `../internal/webui/dist`,
    `src/api/schema.d.ts`).
  - `.gitignore` (`node_modules`).
- [X] T017 [US1] Add shadcn/ui.
  - Run `npx shadcn@latest init` (Vite, TypeScript, neutral base colour, CSS variables) in
    `services/mimir/web`, which writes `components.json`, `src/lib/utils.ts` and
    `src/index.css`.
  - Then run `npx shadcn@latest add input card alert skeleton`, which adds them under
    `src/components/ui/`.
  - Read every generated file before committing. Remove anything the four components don't use.
- [X] T018 [US1] Write `services/mimir/web/eslint.config.js`:
  - `typescript-eslint` recommended type-checked;
  - `eslint-plugin-react-hooks` `recommended`, which carries the React Compiler rules;
  - a `no-restricted-syntax` rule forbidding the JSX attribute `dangerouslySetInnerHTML`
    (FR-010);
  - ignores `node_modules`, `src/api/schema.d.ts` and the build output.
- [X] T019 [US1] Run `npm run gen:api` to generate `services/mimir/web/src/api/schema.d.ts`.
  Then write `src/api/search.ts`:
  - `type SearchResult = components["schemas"]["SearchResult"]`;
  - `async function search(q: string, signal: AbortSignal): Promise<SearchResult>`:
    - `fetch("/search?q=" + encodeURIComponent(q), { signal, headers: { Accept:
      "application/json" } })`;
    - a 5 s timeout through `AbortSignal.any([signal, AbortSignal.timeout(5000)])`;
    - status 200 → parsed body;
    - anything else (network error, 503, a timeout, unexpected JSON) → throw `Unreachable`;
    - the caller's own abort rethrows as an `AbortError` and is ignored.
- [X] T020 [P] [US1] Write `src/components/Cover.tsx`.
  - Render `<img src referrerPolicy="no-referrer" loading="lazy" alt={title}>` only when
    `url.startsWith("https://")`.
  - Otherwise, or on `onError`, render a lucide `BookOpen` placeholder in a 64×96 box.
- [X] T021 [P] [US1] Write `src/components/BookCard.tsx` (contracts/page.md):
  - a shadcn `Card` with `Cover`;
  - title, or `(untitled)`;
  - subtitle when present;
  - authors joined by `, ` when present;
  - one line holding publisher · date · `ISBN <isbn13>` · `looked up N time(s)`, leaving out
    missing parts.
  - All values are rendered as text.
- [X] T022 [US1] Write `src/App.tsx` and `src/main.tsx` (research R8, contracts/page.md "What
  the owner sees").
  - A shadcn `Input`, autofocused, `type="search"`, `aria-label="Search the catalog"`.
  - The query is cut to 200 characters, with the notice shown.
  - A search runs 300 ms after the last change, or immediately on Enter. Each search aborts
    the previous one's `AbortController`; only the latest answer is applied.
  - States: opening with N books; empty catalog; waiting (`Skeleton` cards, previous results
    kept); M matches; over 100; no match `No book matches “q”`; unreachable (`Alert`, never the
    no-match text).
  - Initial load sends `q=""` for the size.
  - Layout: a single column, max width 48 rem, readable at 400 px.
  - No router, no global state.
- [X] T023 [US1] Write `services/mimir/web/src/App.test.tsx` and `BookCard.test.tsx`, with
  Vitest, Testing Library and `user-event`, fake timers, and `fetch` stubbed with `vi.fn`.
  - Opening shows `N books in the catalog`; an empty catalog shows its message.
  - Typing `ide` sends no request before 300 ms, and exactly one after. Enter sends at once.
  - A slow answer for `a` arriving after the answer for `ab` doesn't replace it.
  - 205 characters are cut to 200, with the notice shown.
  - `matches: 150` shows the over-100 message.
  - A no-match answer shows `No book matches “zzzz”`.
  - Unreachable states (SC-007) show the alert and never the no-match text:
    - fetch rejects;
    - 503;
    - no answer within 5 s, with timers advanced.
  - SC-005: a book titled `<script>alert(1)</script>` and `<b>bold</b>` shows that exact
    text, and the DOM contains no `script` or `b` element from it.
  - SC-008: an `https` cover renders `<img referrerpolicy="no-referrer">`. An `http:` or
    `javascript:` cover renders the placeholder and no `img`.
- [X] T024 [US1] Write `services/mimir/internal/webui/webui.go` (research R7, contracts/page.md
  "Response headers").
  - `//go:embed all:dist` with `var dist embed.FS`.
  - `func Register(mux *http.ServeMux)`:
    - `GET /{$}` serves `dist/index.html` with the CSP, `Referrer-Policy: no-referrer`,
      `X-Content-Type-Options: nosniff`, `Cache-Control: no-cache` and
      `Content-Type: text/html; charset=utf-8`;
    - `GET /assets/` serves files from `dist/assets` with the same CSP, `nosniff` and
      `Referrer-Policy`, plus `Cache-Control: public, max-age=31536000, immutable`;
    - a missing asset is the plain-text 404.
  - No directory listings.
  - Register it in `services/mimir/main.go`.
  - Tests in `webui_test.go`: the headers on `/` and on one asset; `/assets/` and
    `/assets/missing.js` give 404; `/other` is still the plain-text 404.
  - Run `npm run build`, which writes `services/mimir/internal/webui/dist/`, and commit the
    output.
- [X] T025 [US1] Add five gates to `scripts/check` (research R10).
  - `web-format`, `web-lint`, `web-typecheck` and `web-test` run their npm scripts in
    `services/mimir/web`.
  - `web-build` runs `npm run gen:api && npm run build`, then
    `git diff --exit-code -- services/mimir/web/src/api services/mimir/internal/webui/dist`
    and `git status --porcelain` on those paths, so new untracked build files also fail.
  - A shared `needs_web` helper reports "not applicable" without
    `services/mimir/web/package.json`. It runs `npm ci` when `node_modules` is missing or older
    than `package-lock.json`.
  - Add the gates to `GATES`, to `usage`, and to the summary table.
- [X] T026 [US1] Add one step per new gate to `.github/workflows/ci.yml`, after `openapi-client`,
  in the same form: `run: nix develop .#ci -c scripts/check web-format`, and so on.
  - No new action and no secret.
  - Optionally cache `~/.npm` with the already-pinned `actions/cache`, keyed on
    `services/mimir/web/package-lock.json`.
  - Add `.gitattributes` entries: `services/mimir/internal/webui/dist/** linguist-generated=true`
    and `services/mimir/web/src/api/schema.d.ts linguist-generated=true`.
- [X] T027 [US1] Update `CLAUDE.md`.
  - mimir bullet: it serves a read-only search page at `http://127.0.0.1:8080/` and
    `GET /search` (spec `specs/007-catalog-search/`), and refuses cross-site and foreign-host
    requests.
  - New paragraph: the page's sources are in `services/mimir/web/` (React, React Compiler,
    shadcn/ui). It has `npm run dev` with a proxy to mimir. The build is committed in
    `internal/webui/dist/`, so run `npm run gen:api && npm run build` after changing the page
    or `openapi.yaml`. The stub `go.mod` hides `node_modules` from Go.
  - Add Node to the dev shell list and the five `web-*` gates to the gates list.
  - Run `nix develop .#ci -c scripts/check` on `catalogsearch/3-page`: every gate passes.

**Checkpoint**: US1 works end to end; every gate, old and new, passes.

---

## Phase 4: Polish and records (layer 4)

- [ ] T028 Run `nix develop .#ci -c scripts/check` on each layer before pushing, and
  `govulncheck ./...` with 0 vulnerabilities reached. The only `go.mod` change is
  `golang.org/x/text` becoming direct (and its version).
- [ ] T029 Live quickstart rows a–o with the real Google Books key from `.envrc.local` (never
  printed) on a fresh catalog. Record each result, the search times from the log, and the
  benchmark from T014.
- [ ] T030 Conformance table (constitution III) in the layer-4 PR: US1 scenarios 1–7, the edge
  cases, FR-001–FR-014 and SC-001–SC-009, each with its evidence. SC-006, the visual rows p and
  q, and the browser part of SC-007 are the owner's check.
- [ ] T031 Record the results in `specs/007-catalog-search/tasks.md` and `quickstart.md` on
  `catalogsearch/4-records`.

---

## Dependencies & Execution Order

- **Setup → Foundational**: T001 → T002 → T003 → T004, T005.
- **US1 search request**: needs the guard layer only for T013's combined test. T006 and T007 run
  in parallel → T008 → T009 → T010 → T011 → T012, T013 → T014.
- **US1 page**: T015 → T016 → T017 → T018 → T019 (needs T010's `openapi.yaml`) → T020 and T021
  in parallel → T022 → T023 → T024 → T025 → T026 → T027.
- **Polish**: T028 on every layer; T029–T031 last.

## Parallel Examples

```text
Layer 2: T006 (catalog.go) ‖ T007 (normalise.go)
Layer 3: T020 (Cover.tsx) ‖ T021 (BookCard.tsx)
```

## Implementation Strategy

- **Layer 1** ships the guard alone. It fixes the existing cross-site lookup hole even if the
  rest waits.
- **Layer 2** ships a working `GET /search` usable with curl. It is testable without any
  frontend.
- **Layer 3** adds the page, the Node toolchain and the five gates together, as the constitution
  requires.
- **MVP**: layers 1–3. Layer 4 is evidence.
