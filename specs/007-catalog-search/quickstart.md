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
