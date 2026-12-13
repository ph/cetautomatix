# Data Model: Book Lookup by Barcode (mimir)

## Code (in memory, from the parser)

The result of parsing what the caller sent (research R2).

| Field | Type | Notes |
|-------|------|-------|
| Kind | `book` \| `other` | `other` is a valid barcode that isn't a book |
| ISBN13 | string, 13 digits | set when Kind is `book` |
| ISBN10 | string, 10 chars | set when the book has a 978 prefix; empty for 979 |

Parse fails with "invalid" for anything that isn't one of the shapes in R2.

## Book (table `books`)

| Column | Type | Rules |
|--------|------|-------|
| `isbn13` | TEXT PRIMARY KEY | 13 digits, valid check digit |
| `isbn10` | TEXT | empty when none (979 prefix) |
| `title` | TEXT NOT NULL | may be empty if the source has none |
| `subtitle` | TEXT | |
| `authors` | TEXT | JSON array of strings, `[]` when none |
| `publisher` | TEXT | |
| `published_date` | TEXT | as given by the source: `YYYY`, `YYYY-MM` or `YYYY-MM-DD` |
| `page_count` | INTEGER | 0 when unknown |
| `language` | TEXT | as given by the source (e.g. `en`) |
| `cover_url` | TEXT | `https` only; empty when none |
| `lookup_count` | INTEGER NOT NULL | ≥ 1; starts at 1, +1 per successful lookup |
| `first_seen` | TEXT NOT NULL | UTC, RFC 3339 |
| `last_looked_up` | TEXT NOT NULL | UTC, RFC 3339 |

The table is created at startup if missing. Rows are never updated except for `lookup_count` and
`last_looked_up`, and never deleted by the service (spec Assumptions).

## Lookup (not stored)

One request, logged as one line (research R7). Outcomes and how they map to answers:

| Outcome | HTTP status | Error code | Stores / counts |
|---------|-------------|------------|-----------------|
| `catalog_hit` | 200 | — | +1 on existing row |
| `fetched` | 200 | — | inserts row at 1 (or +1 if a concurrent lookup inserted first) |
| `invalid` | 400 | `invalid_code` | nothing |
| `not_supported` | 422 | `not_supported` | nothing |
| `not_found` | 404 | `not_found` | nothing |
| `temporary_failure` | 503 | `temporarily_unavailable` | nothing |
| `internal_error` | 500 | `internal_error` | nothing |

## Lookup flow

```text
parse(code) ─ invalid ───────────────────────────────→ 400 invalid_code
     │ other ────────────────────────────────────────→ 422 not_supported
     │ book
     ▼
increment existing row ── found ─────────────────────→ 200 (source: catalog)
     │ db error ─────────────────────────────────────→ 503
     │ not found
     ▼
Google Books ── no matching item ────────────────────→ 404 not_found
     │ 429 / 5xx / timeout ──────────────────────────→ 503
     │ 403 with a quota or rate-limit reason ────────→ 503
     │ 400 / 401 / other 403 ────────────────────────→ 500 internal_error
     │ match
     ▼
insert or increment ── ok ───────────────────────────→ 200 (source: google_books)
     │ db error ─────────────────────────────────────→ 503
```
