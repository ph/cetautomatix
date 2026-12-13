# Contract: what mimir sends to Open Library (FR-013)

Only these requests, and only after Google Books said it has no entry:

| # | When | Request |
|---|---|---|
| 1 | always | `GET https://openlibrary.org/api/books?bibkeys=ISBN:<scanned isbn13>&format=json&jscmd=details` |
| 1b | the edition is a redirect to `/books/OL…M` (once) | `GET …/api/books?bibkeys=OLID:OL…M&format=json&jscmd=details` |
| 2 | the edition lists no authors | `GET …/api/books?bibkeys=<same key as the answer>&format=json&jscmd=data` |

Headers: `User-Agent: mimir (cetautomatix)`, or `mimir (cetautomatix; <contact>)` when
`MIMIR_OPENLIBRARY_CONTACT` is set; and `Accept: application/json`. No cookies, no credentials, no
other headers carrying identity. Starts are at least 1 s apart, or 334 ms with a contact,
process-wide.

## Configuration

| Variable | Default | Rule |
|---|---|---|
| `MIMIR_OPENLIBRARY_CONTACT` | unset | optional; an email or phone number for Open Library; 1–254 characters, no control characters or `( ) ;`; a bad value stops startup with an error naming the variable only; never logged. Put it in `.envrc.local`, never `.envrc`. |

| Answer | Meaning |
|---|---|
| 200 with the key | an edition (checked per research R3, R7) |
| 200 `{}` | no entry |
| 429, 5xx, network error, timeout | unavailable |
| other 4xx | unavailable (unexpected) |
