# Contract: what mimir sends to Open Library (FR-013)

Only these requests, and only after Google Books said it has no entry:

| # | When | Request |
|---|---|---|
| 1 | always | `GET https://openlibrary.org/api/books?bibkeys=ISBN:<scanned isbn13>&format=json&jscmd=details` |
| 1b | the edition is a redirect to `/books/OL…M` (once) | `GET …/api/books?bibkeys=OLID:OL…M&format=json&jscmd=details` |
| 2 | the edition lists no authors | `GET …/api/books?bibkeys=<same key as the answer>&format=json&jscmd=data` |

Headers: `User-Agent: mimir (cetautomatix)`, `Accept: application/json`. No cookies, no
credentials, no other headers carrying identity. Starts are at least 1 s apart, process-wide.

| Answer | Meaning |
|---|---|
| 200 with the key | an edition (checked per research R3, R7) |
| 200 `{}` | no entry |
| 429, 5xx, network error, timeout | unavailable |
| other 4xx | unavailable (unexpected) |
