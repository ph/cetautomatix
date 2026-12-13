# Research: Book Lookup by Barcode (mimir)

## R1. Catalog database

- **Decision**: SQLite, one file on the owner's machine, through `database/sql` with the pure-Go
  driver `modernc.org/sqlite` (v1.64.0 at planning time).
- **Rationale**: the MVP runs locally (spec Assumptions), so a database server is extra work with
  no benefit. The owner chose SQLite. The pure-Go driver needs no C toolchain, which keeps the Nix
  shell and `go build` simple. SQLite (3.35+) supports `INSERT … ON CONFLICT … DO UPDATE` and
  `RETURNING`, which make the count update a single atomic statement (R4).
- **Alternatives considered**: PostgreSQL in the dev shell (closer to a future Cloud SQL
  deployment, but one more process to run; rejected by the owner). `mattn/go-sqlite3` (needs cgo).

## R2. Barcode and ISBN parsing

- **Decision**: one parser, in its own package, that strips spaces and hyphens and then works by
  length:
  - 10 characters: ISBN-10 (digits, last may be `X`/`x`), mod-11 check digit → book, converted to
    ISBN-13 with prefix 978.
  - 12 digits: UPC-A, mod-10 check digit → valid, not a book (UPC-A never starts with 978/979).
  - 13 digits: EAN-13, mod-10 check digit → book if it starts with 978 or 979, otherwise not a
    book.
  - 14 or 17 digits: UPC-A plus a 2- or 5-digit add-on → judge the first 12 digits.
  - 15 or 18 digits: EAN-13 plus a 2- or 5-digit add-on → judge the first 13 digits.
  - anything else, any other character, or more than 32 characters → invalid.
- **Rationale**: these are all the shapes a retail scanner produces (spec FR-001, edge cases). An
  add-on carries no check digit of its own that matters here, so it is ignored. The 10-digit ISBN
  is only ever typed.
- **Alternatives considered**: a third-party barcode library (the parsing is ~80 lines, standard
  library suffices).

## R3. Google Books

- **Decision**: `GET https://www.googleapis.com/books/v1/volumes?q=isbn:<isbn13>`, with the key in
  the `X-Goog-Api-Key` header, a 2.5-second timeout, and a key required at startup.
  - Pick the first item whose `volumeInfo.industryIdentifiers` contains the requested ISBN-13, or
    its ISBN-10. No such item (including `totalItems: 0`) → not found (spec edge case).
  - Map `title`, `subtitle`, `authors`, `publisher`, `publishedDate` (kept as given),
    `pageCount`, `language`, and `imageLinks.thumbnail` (falling back to `smallThumbnail`),
    rewritten from `http:` to `https:`.
  - HTTP 429 and 5xx, timeouts, network errors, and 403 whose error reason is a quota or rate
    limit (`dailyLimitExceeded`, `rateLimitExceeded`, `quotaExceeded`, `userRateLimitExceeded`, or
    status `RESOURCE_EXHAUSTED`) → temporary failure. HTTP 400/401 and other 403 (bad or missing
    key, API not enabled) → internal error (spec FR-010).
- **Rationale**: a keyless request made while planning returned `429 Quota exceeded for quota
  metric 'Queries' … 'Queries per day'`: keyless callers share one daily quota, so a key is
  required (the spec assumption was corrected). The header keeps the key out of URLs, and Go's
  `*url.Error` includes the full URL in its message, so a key in the query string would end up in
  logs. 2.5 seconds keeps first-time lookups inside the 3-second target (SC-002).
- **Alternatives considered**: key in the `key=` query parameter (leaks into error strings);
  Open Library as a second source (not asked for).

## R4. Counting without races

- **Decision**: two statements, each atomic on its own:
  1. Known book: `UPDATE books SET lookup_count = lookup_count + 1, last_looked_up = ? WHERE
     isbn13 = ? RETURNING …`. One row back → answer from the catalog.
  2. Unknown book: fetch from Google Books, then `INSERT … ON CONFLICT(isbn13) DO UPDATE SET
     lookup_count = lookup_count + 1, last_looked_up = excluded.last_looked_up RETURNING …`.
     When two first lookups race, the second insert becomes an increment, so there is one row and
     the count is right (SC-003). The details of the first insert win.
- SQLite runs in WAL mode with `busy_timeout = 5000` ms, and the connection pool is limited to
  one connection, so Go serializes database access and concurrent lookups never fail with
  "database is locked". For one local user this costs nothing (added during implementation).
- **Rationale**: no application-level locking, and the database is the single source of truth.
  Concurrent first lookups may each call Google Books once, which the spec allows (SC-006).
- **Alternatives considered**: an in-process single-flight (saves duplicate Google calls but adds
  code the spec doesn't require); a transaction with `SELECT` then `INSERT` (racy without
  `BEGIN IMMEDIATE`, and longer).

## R5. HTTP interface

- **Decision**: `GET /lookup/{code}` with Go 1.22+ method patterns on `net/http.ServeMux`, JSON
  answers, and machine-readable error codes (contract in
  [contracts/http-lookup.md](contracts/http-lookup.md)). The server listens on `127.0.0.1` only
  (spec FR-014).
- **Rationale**: a scanner tool or `curl` can call it with nothing but a URL. The lookup changes
  the count, like a view counter; `GET` is still the simplest fit for a lookup and the side effect
  is documented.
- **Alternatives considered**: `POST /lookups` (more correct for a side effect, clumsier from a
  script); a third-party router (the standard mux covers it).

## R6. Running locally

- **Decision**: a plain binary, run with `go run ./services/mimir` or built with `go build`.
  Configuration from environment variables: `GOOGLE_BOOKS_API_KEY` (required), `MIMIR_DB`
  (default `mimir.db` in the working directory), `MIMIR_PORT` (default `8080`). No container, no
  cloud resources, no OpenTofu.
- **Rationale**: the owner decided the MVP runs locally. The constitution's default platform
  (Cloud Run, `ko`) is a justified exception, recorded in the plan's Complexity Tracking.
- **Alternatives considered**: a container with `ko` run locally (adds Docker for no MVP benefit).

## R7. Logging

- **Decision**: `log/slog` JSON to stdout, one line per lookup with `code` (the normalized ISBN-13,
  or the input cut to 32 characters with control characters removed when invalid), `source`
  (`catalog` or `google_books`), `outcome`, `status` and `duration_ms`; failures add a
  `reason_detail` with the error, which never contains the API key (R3).
- **Rationale**: constitution V and spec FR-013.
