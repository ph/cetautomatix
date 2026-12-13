# Research: Catalog Search Page (007)

Each decision lists what was chosen, why, and what else was considered. Facts marked "checked"
were tried in this repository on 2026-12-13.

## R1. Where the page's code lives and how mimir serves it

- **Decision**:
  - The frontend sources live in `services/mimir/web/` (Constitution I: it belongs to the
    mimir service). That folder holds a one-line stub `go.mod` (`module ignore`).
  - Vite builds the page into `services/mimir/internal/webui/dist/`. A small Go package there
    embeds it (`//go:embed all:dist`), and mimir serves it at `/`.
  - The built files are committed, like the generated Go client. A `web-build` gate rebuilds
    them and fails if they differ from what is committed. `.gitattributes` marks `dist/` and the
    generated API types as generated, so reviews collapse them.
- **Rationale**:
  - **Go walks `node_modules`.** A `.go` file inside an npm package becomes a package of our
    module and breaks `go vet ./...` (checked). A stub `go.mod` makes `web/` a separate module
    that `./...` skips (checked: `go list` and `go vet` then ignore it). Go's embed can't reach
    into another module, so the output goes to a folder inside mimir's module.
  - **Committing the build** keeps `go run ./services/mimir` and `go build ./...` working
    without Node, as they do today. The owner runs mimir exactly as before, and the Go gates
    don't depend on a frontend build. Vite's output is deterministic for the same sources,
    lockfile and Node (Node comes pinned from the flake), so the rebuild-and-diff check is
    reliable.
- **Alternatives**:
  - A separate frontend server: a second process to run, and a second origin, which makes the
    cross-site rules weaker. Rejected; the spec says mimir serves the page.
  - Building at `go generate` time without committing: `go run` would need Node first.
  - Serving from disk at runtime: `go run` from another directory would lose the page.

## R2. Frontend stack and its libraries (Constitution 1.5.0 "Frontend", Principle IV)

- **Decision**: React and TypeScript, built with Vite, with the React Compiler enabled through
  `babel-plugin-react-compiler` in `@vitejs/plugin-react`, and shadcn/ui components. Versions are
  the current releases when implementation starts, pinned by `package-lock.json`.

| Package | Kind | Why it is needed |
|---|---|---|
| `react`, `react-dom` | runtime | Required by the constitution |
| `vite`, `@vitejs/plugin-react` | build | Bundles the page; the plugin runs Babel, which the React Compiler needs |
| `babel-plugin-react-compiler` | build | The React Compiler (constitution) |
| `tailwindcss`, `@tailwindcss/vite` | build | shadcn/ui components are styled with Tailwind; nothing ships unused CSS |
| `class-variance-authority`, `clsx`, `tailwind-merge` | runtime | Used by the shadcn/ui component sources (`cn()` helper, variants) |
| `lucide-react` | runtime | shadcn/ui's icon set: search icon, cover placeholder |
| `typescript` | dev | Type check gate |
| `openapi-typescript` | dev | Generates the search answer's TypeScript types from `openapi.yaml`, so spec 004 stays the single source of truth |
| `eslint`, `typescript-eslint`, `eslint-plugin-react-hooks` | dev | Lint gate. The hooks plugin includes the React Compiler's rules, which flag code the compiler can't optimise |
| `prettier` | dev | Format gate |
| `vitest`, `jsdom`, `@testing-library/react`, `@testing-library/user-event` | dev | Component tests in a simulated browser |

- **shadcn/ui components used**: `input`, `card`, `alert` and `skeleton`, copied into
  `web/src/components/ui/` by the shadcn CLI, as shadcn intends. They are our source from then
  on. No Radix package is needed for these four.
- **Alternatives**: Biome instead of ESLint and Prettier: it lacks the React Compiler's lint
  rules. A hand-written fetch type instead of `openapi-typescript`: it would drift from the API
  description.

## R3. The search request

- **Decision**: `GET /search?q=<query>` answers JSON:
  `{"catalog_size": N, "matches": M, "books": [...]}`.
  - `books` holds at most 100 entries, most recently looked up first, ties broken by ISBN-13
    (FR-006).
  - Each entry is a **catalog book**: isbn13, title, subtitle, authors, publisher,
    published_date, cover_url and lookup_count (FR-003).
  - An empty or all-space `q` answers `matches: 0` and no books, with the catalog size (FR-005).
  - `q` longer than 200 characters, or not valid UTF-8, answers 400 `invalid_query`. The page
    cuts the query to 200 characters before sending it and says so (spec edge case), so this 400
    only reaches other clients.
  - A catalog read error answers 503 `temporarily_unavailable` (FR-011).
  - It is described in `openapi.yaml` (spec 004), and the Go client is regenerated.
- **Rationale**: one request answers everything the page shows, and its name and shape match the
  existing lookup's conventions (lower-case JSON, the shared `Error` schema).
- **Alternatives**: a POST with a body would keep the query out of URLs. But mimir logs no URLs
  (R9), the page doesn't put the query in its own address, and GET keeps the API simple and
  cacheable-off.

## R4. How matching works

- **Decision**:
  - **ISBN query (FR-002)**: if the whole query, with spaces and hyphens removed, parses as a
    book code with the existing `barcode.Parse` (spec 001 FR-002a: ISBN-13 starting 978/979 or
    ISBN-10, check digit verified), mimir reads that one record by ISBN-13.
  - **Text query (FR-001)**:
    - mimir reads every record read-only, newest look-up first. For each record it normalises
      title, subtitle, authors, publisher, ISBN-13 and ISBN-10 into one string.
    - Normalising means: Unicode NFD with combining marks removed, lower case, `’ ‘ ʼ \``
      turned into `'`, and runs of spaces collapsed.
    - The query gets the same normalisation and is split on spaces. A record matches when its
      string contains every word.
    - mimir counts all matches and keeps the first 100.
  - **Library**: normalisation uses `golang.org/x/text/unicode/norm`, `x/text/runes` and
    `x/text/transform`. `golang.org/x/text` is already in the module graph (indirect, v0.14.0).
    It becomes a direct dependency, upgraded to the current release if `govulncheck` asks.
- **Rationale**:
  - Substring matching on every word answers `gosc` → Goscinny and mid-word fragments, which the
    spec allows.
  - Matching in Go needs no schema change and no index to keep in step. It treats `%`, `_`, `*`,
    `"` and `\` literally (they are plain characters to `strings.Contains`), and one function is
    used by both the tests and the server.
  - A scan of 10,000 records with short strings stays well under SC-001's 1 s. A benchmark measures
    it, and the design is revisited only if it doesn't.
  - Writing a new SQLite read alongside lookups is safe: the catalog is already in WAL mode with
    a 5 s busy timeout, so readers never block the lookup's writes (FR-014).
- **Alternatives**:
  - SQLite FTS5 with the trigram tokenizer: substring-capable, but it needs a second table kept
    in step with every insert, plus a migration, and its diacritic handling depends on the
    bundled SQLite version.
  - A stored normalised column with `LIKE`: needs a migration and escaping, and gains nothing at
    this size.

## R5. Read-only by construction (FR-007, SC-003)

- **Decision**: the catalog gains read-only methods, `Size` and `Each` (a `SELECT` in look-up
  order, streamed to a callback), plus `Get` (a `SELECT` by ISBN-13). The search handler holds
  only an interface with those three methods, so it can't call `Increment` or
  `InsertOrIncrement`.
- **Rationale**: the compiler enforces the read-only rule. A test hashes every row before and
  after a burst of searches and requires them to be identical (SC-003).
- **Amended during implementation (T014)**: searches read through a second handle,
  `catalog.OpenReadOnly`, opened with SQLite's `query_only` pragma, rather than through the
  lookup handle. The catalog's lookup handle has one connection, and a text search over 10,000
  books held it for about 90 ms. At 10 searches a second, lookups queued behind searches, and
  catalog hits took 1.3–1.7 s under the race detector (FR-014, SC-009). With its own handle in
  WAL mode, a search never waits for a lookup and never delays one: the slowest catalog hit in
  the load test is now under 5 ms. SQLite also refuses any write through that handle, so
  FR-007 holds at the database as well as in the type system. Plain-ASCII text also skips the
  Unicode folding, which halved the search time to about 45 ms.

## R6. Refusing cross-site requests (FR-009, SC-004)

- **Decision**: mimir's whole router is wrapped in one guard, in `services/mimir/internal/guard`.
  The guard applies to every path: the page, its files, `/search` and `/lookup/{code}`.
  - **Host check**: the `Host` header must be `localhost`, `127.0.0.1` or `[::1]`, followed by
    `:` and mimir's actual listening port. This defeats DNS rebinding: a rebound name carries the
    attacker's host name.
  - **Site check**: refuse when the browser sends `Sec-Fetch-Site` as `cross-site` or
    `same-site`. When it sends no `Sec-Fetch-Site` but sends an `Origin`, refuse unless that
    origin is mimir's own (`http://<allowed host>:<port>`).
    - Every current browser sends `Sec-Fetch-Site` on every request, including images and
      links, so `<img src=…/lookup/…>` from another site is refused.
    - Clients that aren't browsers (mimir-cli, curl, the Go client) send neither header, and are
      unaffected.
  - **Refusal**: a plain-text 403 that clients must not parse, described in words in the
    `openapi.yaml` info section, like 404 and 405 today. Each refusal is one log line:
    `msg=rejected`, `reason=host|cross_site`, method, path (never the query string), status 403.
  - **No CORS headers** are ever sent, so no other origin can read an answer.
- **Rationale**: these checks need no configuration or token and match FR-009 point for point.
  Go 1.25's `http.CrossOriginProtection` only covers unsafe methods; here the dangerous requests
  are GETs (lookups change counts), so mimir checks every method.
- **Alternatives**:
  - A per-session token: needs state and breaks mimir-cli.
  - Checking only `Origin`: browsers don't send it on plain GET navigations or images.

## R7. Response headers for the page

- **Decision**:
  - The page and its files are sent with:
    - `Content-Security-Policy: default-src 'none'; script-src 'self'; style-src 'self';
      img-src 'self' https:; connect-src 'self'; base-uri 'none'; form-action 'none';
      frame-ancestors 'none'`
    - `Referrer-Policy: no-referrer`
    - `X-Content-Type-Options: nosniff`
  - API answers get `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`.
  - Caching: hashed files under `/assets/` are cached forever; `index.html` gets `no-cache`.
  - Each cover `<img>` also carries `referrerpolicy="no-referrer"`, and the page renders only
    `https:` cover links (FR-013).
- **Rationale**:
  - The CSP is a second layer under React's escaping (FR-010): even if markup slipped through,
    no inline script could run, and nothing could load from elsewhere except `https:` images.
  - `no-referrer`, set twice, keeps the query from reaching Google or Open Library (SC-008).
  - `frame-ancestors 'none'` stops other sites from framing the page.

## R8. Page behaviour

- **Decision**:
  - One search box. A search is sent 300 ms after the last keystroke, or immediately on Enter
    (FR-004). Each new search cancels the previous one with `AbortController`, so stale answers
    never overwrite newer ones.
  - A request that fails, answers 503, or takes more than 5 s shows "Can't reach the catalog
    right now — try again in a moment" (FR-011, SC-007). It never shows "no book matches".
  - On load, the page asks with an empty query to get the catalog size (FR-005). An empty
    catalog gets the "scan books to fill it" message.
  - Results are a list of shadcn `card`s showing cover (or a lucide placeholder), title,
    subtitle, authors, publisher, date, ISBN-13 and count. Unknown details are left out.
  - Above 100 matches the page shows "Showing the 100 most recently looked up of N — narrow your
    search".
  - All text is rendered as React text nodes. `dangerouslySetInnerHTML` is banned by a lint rule
    (FR-010).
- **Rationale**: no client-side router, no state library, no data-fetching library. This is a
  single screen with one request.

## R9. Logging (FR-012, Constitution V)

- **Decision**:
  - Every `/search` request produces one line: `msg=search`, `mode=text|isbn|empty`,
    `outcome=ok|invalid_query|temporary_failure`, `matches`, `status`, `duration_ms`, and
    `reason_detail` on failure.
  - Guard refusals log as in R6. Successful page and file requests aren't logged; they carry no
    information and would bury the lookups.
  - No line ever contains `q` or a raw URL: mimir logs `r.URL.Path`, never `r.URL.String()` or
    `RequestURI`.
- **Rationale**: the outcome and count are enough to see whether search works and how fast. The
  query may be personal.

## R10. Gates, tooling and CI (Constitution 1.5.0 "Quality gates")

- **Decision**:
  - **Flake**: `nodejs_24` (24.22.3 in the pinned stable nixpkgs, checked) joins `gateTools`, so
    both the default and CI shells have Node and npm.
  - **`scripts/check` gates**:
    - `web-format` (`prettier --check`);
    - `web-lint` (`eslint`);
    - `web-typecheck` (`tsc --noEmit`);
    - `web-test` (`vitest run`);
    - `web-build`: regenerate the API types from `openapi.yaml` and run the Vite build, then
      fail on any difference under `web/src/api/` or `internal/webui/dist/`.
  - The web gates run `npm ci` first when `node_modules` is missing or older than the lockfile.
    They report "not applicable" when `services/mimir/web/package.json` doesn't exist, like the
    Go gates without `go.mod`.
  - **CI**: `.github/workflows/ci.yml` gains one step per new gate, in the same style. npm
    packages come from the public registry with no token. Actions stay SHA-pinned, the token
    stays read-only, and no secret is added.
- **Rationale**: the constitution requires the frontend's formatter, linter, type check, tests
  and build in `scripts/check` in the change that adds the frontend.
- **Not added**: `npm audit` needs the network on every run and reports dependencies the page
  never ships. Dependency updates stay a reviewed change to the lockfile.

## R11. Testing

- **Go**:
  - matcher tables, including the 20 SC-002 queries over a fixed catalog;
  - store read-only test (SC-003);
  - guard tests (SC-004): good and bad hosts, rebound names, `Sec-Fetch-Site` values, Origin
    fallback, mimir-cli-style requests, and a cross-site `/lookup` that leaves counts unchanged;
  - handler and OpenAPI contract tests for `/search`;
  - a log test that searches for a marker word and checks it appears in no log line;
  - SC-009: real catalog, 10,000 rows, 10 searches a second during concurrent lookups, no lookup
    failing or slower than spec 001 allows;
  - a benchmark for SC-001.
- **Frontend** (Vitest, jsdom):
  - the 300 ms wait and Enter;
  - a stale answer is ignored;
  - the 200-character cut and its notice;
  - `<script>` and `<b>` titles shown as text (SC-005);
  - covers with `referrerpolicy="no-referrer"` and only `https` (SC-008);
  - the unreachable message on network error, 503 and timeout (SC-007);
  - empty-catalog and over-100 messages.
- **Live**: `quickstart.md` drives mimir with curl (headers, the guard, search answers, logs).
  The owner opens the page in a browser for the visual check.
