# Quickstart: validating the Open Library fallback

From the repository root in the dev shell. The live checks need `GOOGLE_BOOKS_API_KEY` in
`.envrc.local` and network access. They send Open Library only ISBNs.

## 1. Gates

`nix develop .#ci -c scripts/check` → every gate passes, including `openapi-client` (the client
matches the updated `openapi.yaml`).

## 2. Live

Start mimir with an empty catalog on a spare port:
`MIMIR_DB=$(mktemp -d)/c.db MIMIR_PORT=8099 go run ./services/mimir`.

| Row | Action | Expect |
|---|---|---|
| a | `curl -s 127.0.0.1:8099/lookup/9782014002003` | 200, title `Le meilleur d’Asterix et Obelix - Idéfix`, publisher `Editions Albert René`, date `2015`, authors René Goscinny and Albert Uderzo, cover `https://covers.openlibrary.org/b/id/14569827-M.jpg`, `source` `open_library`, `lookup_count` 1, within 6 s (SC-001, SC-002) |
| b | the same again | `source` `catalog`, `lookup_count` 2; mimir's log shows no `open_library` attribute |
| c | `…/lookup/2014002002` (its ISBN-10) | `catalog`, count 3 |
| d | `…/lookup/9780441013593` (a Google Books book, new) | `google_books`, and the log shows no `open_library` |
| e | `…/lookup/9791099999993` (valid, in neither source) | 404 `not_found`, log `open_library=not_found` |
| f | `go run ./cmd/mimir-cli -port 8099 9782014002003` after a fresh catalog | row ends `· new` (spec 003 dependency) |

## 3. Failure

| Row | Action | Expect |
|---|---|---|
| g | block openlibrary.org (for example an unreachable proxy for mimir only), then look up a new Google Books-missing ISBN | 503 `temporarily_unavailable` within 8 s, nothing stored, log `open_library=unavailable` (SC-003, SC-006) |
| h | same, a stored book and a Google Books book | both succeed (SC-005) |

## 4. Contact address

| Row | Action | Expect |
|---|---|---|
| i | start with `MIMIR_OPENLIBRARY_CONTACT` set in `.envrc.local` | startup log says `open_library_contact=set`; the address appears in no log line |
| j | start with `MIMIR_OPENLIBRARY_CONTACT='a) b'` | mimir refuses to start; the error names the variable, not the value |
