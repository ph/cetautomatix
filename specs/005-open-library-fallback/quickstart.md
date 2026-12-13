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

## Results (2026-12-13)

Run against the real Google Books (key from `.envrc.local`, never printed) and the real Open Library,
from `openlibrary/3-records`, each section on a fresh catalog.

| Row | Result |
|---|---|
| gates | All 8 pass on `openlibrary/1-client` and on `openlibrary/2-fallback`; `go.mod`/`go.sum` unchanged; govulncheck: no vulnerabilities reached |
| a | 200, `open_library`, count 1, every field as expected (authors from the work, page count 0, language ""), 1.46 s; five more fresh runs took 1.42–2.01 s. About 1 s of each is the wait for the second (authors) request's turn |
| b | `catalog`, count 2, 2 ms; log has no `open_library` |
| c | `2014002002` → `catalog`, count 3 |
| d | `9780441013593` → `google_books`, 0.26 s; log has no `open_library` |
| e | `9791099999993` → 404 `not_found`, 0.65 s; log `open_library=not_found` |
| f | mimir-cli row ends `·  #1  ·  new`, exit 0 |
| g | Open Library refused (unreachable proxy for openlibrary.org only): 503 in 0.35 s, log `open_library=unavailable`. Open Library silent (a proxy that never answers): 503 in 3.95 s and 3.69 s, under 8 s; the second lookup failing again shows nothing was stored |
| h | With Open Library refused, `9780441013593` → `google_books` then `catalog` count 2 |
| i | Startup log `"open_library_contact":"set"`; the address is in no log line. Neither the address nor the Google Books key appears in any of the run's logs |
| j | Refuses to start, exit 1: `environment variable MIMIR_OPENLIBRARY_CONTACT is not a valid contact: …`, without the value |

Correction found while testing: the 404 example was `9782000000001`, whose check digit is wrong
(the valid form, `9782000000006`, is a junk Open Library record). `9791099999993` replaces it;
neither source has it. The ISBN-10 of 9782014002003 is `2014002002`.
