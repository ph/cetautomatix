# Quickstart: validating the catalog search page

From the repository root in the dev shell. The live checks use a fresh catalog filled by real
lookups, so they need `GOOGLE_BOOKS_API_KEY` in `.envrc.local` and network access.

## 1. Gates

`nix develop .#ci -c scripts/check` → every gate passes, including the new `web-format`,
`web-lint`, `web-typecheck`, `web-test` and `web-build` (the committed page and API types match
their sources).

## 2. Fill a catalog

`MIMIR_DB=$(mktemp -d)/c.db MIMIR_PORT=8099 go run ./services/mimir`, then
`go run ./cmd/mimir-cli -port 8099 9782014002003 9780441013593 9780141036144`.

## 3. Search API

| Row | Action | Expect |
|---|---|---|
| a | `curl -s '127.0.0.1:8099/search?q='` | `catalog_size` 3, `matches` 0, `books` [] |
| b | `…/search?q=idefix` | 1 match, the Astérix album |
| c | `…/search?q=GOSCINNY%20uderzo` | the same book |
| d | `…/search?q=978-2-01-400200-3`, then `…?q=2014002002` | exactly that book |
| e | `…/search?q=herbert` | Dune |
| f | `…/search?q=zzzz` | `matches` 0 |
| g | `…/search?q=` + 201 × `a` | 400 `invalid_query` |
| h | the lookup counts (`sqlite3` or a lookup) before and after rows a–g | unchanged |
| i | mimir's log | one `search` line per request with `mode`, `matches`, `duration_ms`; `idefix`, `goscinny`, `herbert` and `zzzz` appear nowhere |

## 4. Guard

| Row | Action | Expect |
|---|---|---|
| j | `curl -s -o /dev/null -w '%{http_code}' -H 'Host: evil.example:8099' 127.0.0.1:8099/search?q=` | 403, log `reason=host` |
| k | `curl … -H 'Sec-Fetch-Site: cross-site' 127.0.0.1:8099/lookup/9780441013593` | 403, and Dune's count unchanged |
| l | `curl … -H 'Origin: https://evil.example' 127.0.0.1:8099/search?q=` | 403 |
| m | `curl … -H 'Sec-Fetch-Site: same-origin' -H 'Host: localhost:8099' 127.0.0.1:8099/search?q=` | 200 |
| n | `go run ./cmd/mimir-cli -port 8099 9780441013593` | works, count goes up |

## 5. Page

| Row | Action | Expect |
|---|---|---|
| o | `curl -sI 127.0.0.1:8099/` | 200 `text/html`, the CSP, `Referrer-Policy: no-referrer`, `nosniff`, `Cache-Control: no-cache` |
| p | Owner: open `http://127.0.0.1:8099/` in a browser, type `asterix` | the album appears with its cover within a second; `mimir` stopped → next search shows "Can't reach the catalog" |
| q | Owner: browser devtools, Network tab, the cover request | no `Referer` header |

## Results (2026-12-13)

Run from `catalogsearch/4-records` against the real Google Books (key from `.envrc.local`, never
printed), on a fresh catalog filled with the three books of section 2 (all `new`, count 1).

| Row | Result |
|---|---|
| gates | All 13 pass on `catalogsearch/3-page` and `catalogsearch/4-records`; all 8 Go gates pass on `catalogsearch/1-guard` and `catalogsearch/2-search-api`, apart from the existing intermittent `TestConcurrentFallbackRealCatalog` failure (spec 005, below). govulncheck: no vulnerabilities reached. `go.mod`: `golang.org/x/text` v0.14.0 indirect → v0.45.0 direct, which also moves `golang.org/x/sync` v0.24.0 → v0.25.0 (indirect) |
| a | `catalog_size` 3, `matches` 0, `books` [] |
| b | 1 match: 9782014002003, the Astérix album |
| c | the same book |
| d | `978-2-01-400200-3` and `2014002002` each give exactly that book |
| e | 1 match: 9780441013593, Dune |
| f | `matches` 0 |
| g | 400 `{"error":"invalid_query"}` |
| h | Lookup counts 1 1 1 before and after rows a–g (read through `/search`, which is read-only) |
| i | 14 `search` lines for 14 requests, each with `mode`, `outcome`, `matches`, `status`, `duration_ms` (all 0 ms on 3 books); `idefix`, `goscinny`, `herbert` and `zzzz` appear in no line |
| j | 403; log `"msg":"rejected","reason":"host","method":"GET","path":"/search","status":403`, without the host |
| k | 403; Dune's count stays 1 |
| l | 403 |
| m | 200 |
| n | mimir-cli `✓ 9780441013593  Dune — Frank Herbert  ·  #2  ·  in catalog`; count 2 |
| o | 200 `text/html; charset=utf-8`, the CSP exactly as in contracts/page.md, `Referrer-Policy: no-referrer`, `X-Content-Type-Options: nosniff`, `Cache-Control: no-cache`; the script under `/assets/` has `Cache-Control: public, max-age=31536000, immutable` |
| p, q | Owner's check in a browser |

Startup log `"open_library_contact":"set"`; neither the contact address nor the key appears in any
line.

SC-001 benchmark over 10,000 books (Go 1.27.5, 12 cores): one-word text query 44 ms, two-word
query 45 ms, ISBN query 0.05 ms, against a 1 s limit. SC-009 load test: with 10 searches a second
over 10,000 books, every lookup succeeded and the slowest catalog hit took under 5 ms, under the
race detector as well.

Found while implementing (research R5, amended): on the lookup handle's single connection,
searches made catalog hits wait 1.3–1.7 s under the load test. Searches now read through their
own `query_only` handle.

Existing problem, not from this feature: spec 005's `TestConcurrentFallbackRealCatalog` sometimes
sees 2 Open Library requests instead of 1. On trunk it failed 1 run in 100 on its own and 4 full
`go test -race ./...` runs in 5. A lookup that misses the catalog just before the fetched book is
stored, and reaches Open Library just after the shared request ended, starts a second request.
