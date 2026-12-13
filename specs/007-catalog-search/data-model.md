# Data Model: Catalog Search Page (007)

No stored data changes. The catalog table (`services/mimir/internal/catalog/schema.sql`) is read,
never written, by this feature.

## Catalog book (read view of a stored record)

| Field | Type | From the record | Shown when |
|---|---|---|---|
| isbn13 | string, 13 digits | `isbn13` | always |
| title | string | `title` | non-empty, otherwise "(untitled)" |
| subtitle | string | `subtitle` | non-empty |
| authors | list of strings | `authors` (JSON array) | non-empty |
| publisher | string | `publisher` | non-empty |
| published_date | string, free text | `published_date` | non-empty |
| cover_url | string | `cover_url` | starts with `https://`; otherwise the placeholder |
| lookup_count | integer ≥ 1 | `lookup_count` | always |

Page count, language, ISBN-10 and the first and last lookup times are not part of the answer
(the details view was dropped). ISBN-10 is still searched (FR-001).

## Search

| Field | Rule |
|---|---|
| q (input) | At most 200 characters of valid UTF-8; longer or invalid → 400 `invalid_query` |
| mode (derived) | `empty` when q has only spaces; `isbn` when q without spaces and hyphens parses as a book code (spec 001 FR-002a); otherwise `text` |
| catalog_size (output) | Number of records in the catalog |
| matches (output) | Number of records matching q; 0 for `empty` |
| books (output) | The first `min(matches, 100)` matching records as catalog books, ordered by `last_looked_up` descending, then `isbn13` ascending |

## Normalised text (for matching)

`normalise(s)`, applied to both query and record:

1. Unicode NFD, then drop combining marks (category Mn).
2. Lower-case.
3. Map `’` (U+2019), `‘` (U+2018), `ʼ` (U+02BC) and `` ` `` to `'`.
4. Turn every run of white space into one space and trim.

A record's search text is
`normalise(title + " " + subtitle + " " + authors joined by " " + " " + publisher + " " + isbn13 + " " + isbn10)`.
A text query matches when its normalised form, split on spaces, has every word as a substring
of the record's search text.

## Guard decision (every request)

| Condition | Result |
|---|---|
| `Host` is not `localhost`, `127.0.0.1` or `[::1]` with mimir's port | 403, `reason=host` |
| `Sec-Fetch-Site` is `cross-site` or `same-site` | 403, `reason=cross_site` |
| no `Sec-Fetch-Site`, `Origin` present and not `http://<allowed host>:<port>` | 403, `reason=cross_site` |
| otherwise | passed to the router |
