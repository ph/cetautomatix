# Research: Open Library as mimir's Fallback Source

Checked against the real Open Library on 2026-12-13. Only ISBNs were sent.

## R1. Which Open Library endpoint

- **Decision**: use the Books API, `GET https://openlibrary.org/api/books?bibkeys=ISBN:<isbn13>&format=json&jscmd=details`. It returns
  `{"ISBN:<isbn13>": {"details": <edition record>, ...}}`, or `{}` when Open Library has no
  edition for the ISBN.
- **Why**:
  - One request gives most of what spec 001 FR-007 needs: `title`, `subtitle`, `authors` (with
    names, `[{key, name}]`), `publishers`, `publish_date`, `number_of_pages`, `languages`
    (`[{key: "/languages/fre"}]`), `covers` (image IDs), `isbn_13`, `isbn_10`, `works` and `type`.
  - The edition endpoints (`/isbn/<isbn>.json` → 302 → `/books/<id>.json`) give the same record
    but take two requests, and their authors are keys without names.
  - Measured: about 0.4–0.5 s per request. 9782014002003 answers with title
    `Le meilleur d’Asterix et Obelix - Idéfix`, publisher `Editions Albert René`, date `2015`,
    cover 14569827, `isbn_13` `[9782014002003]`, and no authors, languages or page count.
- **Alternatives**:
  - `jscmd=data` is also one request and falls back to the work's authors (it names René Goscinny
    and Albert Uderzo for 9782014002003), but it never includes languages. It is used as the
    second request in R2.
  - Edition, then work, then each author is 2 + 1 + N requests. That is too many at 1 request per
    second (R4).

## R2. Authors when the edition lists none

- **Decision**: when `details.authors` is empty, make one more request for the same ISBN with
  `jscmd=data` and take its `authors[].name`. That answer already holds the work's authors with
  their names.
  - Keep the order, drop duplicates (exact name match), and keep at most 10.
  - If this second request fails or runs out of time, answer with no authors (spec edge case).
  - Its time limit is the time left after the first request, minus a margin. This is the "author
    names are given up first" rule of FR-010.
- **Why**:
  - At most 2 requests per lookup, instead of 1 + 1 + N.
  - It honours FR-013: both requests are for the scanned ISBN's edition, and the answer is that
    edition's work and authors.
  - It replaces the spec's "fetch at most 10 authors": the names come in one answer, and mimir
    keeps the first 10.

## R3. Moved and deleted editions, mismatched ISBNs

- **Decision**:
  - `details.type.key == "/type/redirect"` with a `location` such as `/books/OL…M`: query once more
    with `bibkeys=OLID:OL…M&jscmd=details`. A second redirect counts as no entry (follow once).
  - `/type/delete` counts as no entry.
  - **ISBN check**: if `isbn_13` or `isbn_10` lists any ISBN, one of them must be the scanned
    ISBN-13 or its ISBN-10 (case-insensitive X). Otherwise the answer is no entry. An edition that
    lists neither is accepted.
  - The stored ISBNs are always the scanned code's.
- **Note**: Open Library's `/isbn/` endpoint imports records from other catalogues on demand, so
  odd records exist. For example, 9780000000002 is a junk record that lists ISBN-10 `0000000000`,
  which is that code's real ISBN-10. Such a record passes the check, as the spec accepts: mimir
  stores what Open Library has.

## R4. Usage limits

- **Facts**: Open Library's developer documentation limits unidentified clients to 1 request per
  second. Clients whose User-Agent gives a contact email or phone number, in the form
  `AppName (contact@example.org)`, get 3.
- **Decision** (FR-013 as amended by the owner, 2026-12-13):
  - `MIMIR_OPENLIBRARY_CONTACT`, optional and read at startup, is kept in `.envrc.local` and
    never committed.
    - Unset or empty: `User-Agent: mimir (cetautomatix)`, with a gate of 1 s.
    - Set: `User-Agent: mimir (cetautomatix; <contact>)`, with a gate of 334 ms (3 per second).
  - The contact is trimmed and must be 1–254 characters with no control characters and none of
    `( ) ;`, so it can't break the header. A bad value stops mimir at startup with an error that
    names the variable, not the value.
  - The contact is never logged. The startup log says only `open_library_contact=set|unset`.
  - A process-wide gate keeps that interval between the starts of Open Library requests. A request
    waits for its turn within its context's deadline; if the deadline would pass first, the
    lookup is "temporarily unavailable" (FR-008).
  - HTTP 429 and 5xx count as unavailable.
- **Why**: one person scanning stays far below the limit, since most books come from Google
  Books. The gate stops a burst of different Open Library-only books from earning a block.
  Implemented with a mutex and the time of the last request, so no `x/time/rate` dependency.

## R5. One shared lookup for simultaneous requests (FR-009, SC-007)

- **Decision**:
  - The `openlibrary` client keeps an in-flight map from ISBN-13 to a call. The first caller does
    the fetch, and later callers wait for its result. This is a small hand-written singleflight
    of about 30 lines, so no `golang.org/x/sync` dependency.
  - The shared fetch runs on `context.WithoutCancel(ctx)` with its own deadline. A caller that
    gives up, for example because its client disconnected, doesn't cancel the fetch for the
    others. Each caller still stops waiting when its own context ends.
  - Each caller then stores or increments the book itself, through the catalog's existing
    `InsertOrIncrement`. That gives one record with the full count, and each answer says
    `open_library` (FR-006).
- **Amended (2026-12-13)**: a successful fetch's book stays shared for one minute after the
  fetch ends; a failure is forgotten at once. Without this, a lookup that missed the catalog
  just before the first caller stored the book reached the flight just after it ended and
  fetched again. `TestConcurrentFallbackRealCatalog` caught it: on trunk it failed 4 full
  `go test -race ./...` runs in 5 (found during spec 007).
- **Alternative**: share the whole lookup in the `lookup` service. Rejected: Google Books lookups
  aren't shared today, and FR-009 only asks this of Open Library.

## R6. Time budget (FR-010, SC-002, SC-003)

- **Decision**:
  - `lookup.Service` puts a 7.5 s deadline on every lookup.
  - Google Books keeps its 2.5 s limit. Open Library's first request gets 3.5 s, including any
    wait at the gate. The authors request gets what's left of a 4.5 s Open Library budget.
  - Worst case: 2.5 + 4.5 + catalog writes (milliseconds), under 7.5 s, so under 8 s.
  - Typical case: Google Books "no entry" in about 0.3 s, plus Open Library in about 0.5 s, plus
    about 1.5 s more when the author request is needed. That is well within SC-002's 6 s.
- **Why 7.5 s overall**: it is a backstop. A slow catalog write can't push an answer past 8 s; it
  fails as "temporarily unavailable" instead.

## R7. Mapping fields (FR-004)

| Book field | From `details` |
|---|---|
| title, subtitle | `title`, `subtitle` (empty title: unusable, FR-005) |
| authors | `authors[].name`, or R2 |
| publisher | `publishers[0]` |
| published_date | `publish_date`, as given |
| page_count | `number_of_pages`, else 0 |
| language | `languages[0].key` `/languages/xxx`, a MARC (ISO 639-2/B) code, mapped to ISO 639-1 by a table in the package (about 50 common languages); anything else is "" |
| cover_url | `covers[0]` when > 0: `https://covers.openlibrary.org/b/id/<id>-M.jpg`, else "". Open Library uses -1 for "no cover", and `covers.openlibrary.org` links to a real image, never a placeholder. |
| isbn13, isbn10 | the scanned code's |

Malformed JSON, a wrong shape, a body over 1 MiB, or an empty title all mean unusable, so the
answer is "temporarily unavailable".

## R8. Where it plugs in

- `lookup.Service` gains `Fallback Fetcher`, the same interface as `Fetcher`. It is called only
  when `Fetcher` returns `googlebooks.ErrNotFound` (FR-001, FR-002).
- New errors are `openlibrary.ErrNotFound` and `openlibrary.ErrUnavailable`. The handler maps them
  to `not_found` and `temporarily_unavailable`.
- `Source` gains `SourceOpenLibrary = "open_library"`. `Result` gains `Fallback`
  (`""`, `found`, `not_found` or `unavailable`), which the handler logs as `open_library=<outcome>`
  (FR-012). The log outcome is `fetched` for any source other than the catalog.
- `openapi.yaml`:
  - the `source` enum gains `open_library`;
  - the descriptions that name only Google Books name both sources;
  - the client is regenerated, which adds `client.OpenLibrary`;
  - `openapi_test.go`'s coverage check gets a case answered from a fake Open Library (FR-011).
- **Dependency** (spec 003): `cmd/mimir-cli/internal/scan` shows "new" when
  `Source != client.Catalog`. mimir-cli is already on `trunk`, so this feature makes the change.

## R9. Testing

- **`openlibrary`**: an `httptest` server serving the real answers recorded on 2026-12-13,
  trimmed, in `testdata/`: `details` for 9782014002003 and 9782070612758, and `data` for
  9782014002003. Cases:
  - the found book, with the exact title and curly apostrophe;
  - authors from `data` when the edition has none;
  - an authors request that fails or is slow: no authors;
  - `{}` gives not found;
  - a redirect followed once, a second redirect, a deleted record;
  - an ISBN mismatch, no ISBNs listed, an ISBN-10 X;
  - 429, 500, a timeout, malformed JSON, no title;
  - language mapping and an unknown language; cover -1 and a missing cover;
  - 12 authors with duplicates;
  - 100 simultaneous calls give 1 request; a cancelled caller doesn't cancel the others;
  - gate spacing between requests;
  - the request has the User-Agent, no cookies or credentials, and only the expected paths and
    queries.
- **`lookup`**: fakes for both fetchers.
  - Open Library is called only after Google Books' not found.
  - It is never called for a catalog hit, a Google Books hit, Google Books unavailable or
    rejected, an invalid code or a non-book (SC-008).
  - Its errors map to the right outcome, and nothing is stored on failure.
  - 100 concurrent lookups give one record with count 100 and one fetch (SC-007).
  - The 7.5 s deadline holds with both fetchers stalled (SC-003, under `testing/synctest`).
- **Handler**: the `open_library` source in the answer and the log line's `open_library`
  attribute. The OpenAPI coverage check includes `open_library`.
- **Live** (quickstart): 9782014002003 against the real services, timed (SC-001, SC-002).
