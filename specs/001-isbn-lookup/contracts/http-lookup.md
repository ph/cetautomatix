# Contract: `GET /lookup/{code}`

Served on `http://127.0.0.1:<MIMIR_PORT>` only (spec FR-014). No authentication (FR-012).

`{code}` is what the scanner typed, or an ISBN: digits, optionally with hyphens or spaces
(URL-encoded), up to 32 characters. Each successful call adds one to the book's lookup count.

## 200 OK

```json
{
  "isbn13": "9780141036144",
  "isbn10": "0141036141",
  "title": "Nineteen Eighty-Four",
  "subtitle": "",
  "authors": ["George Orwell"],
  "publisher": "Penguin UK",
  "published_date": "2008",
  "page_count": 384,
  "language": "en",
  "cover_url": "https://books.google.com/books/content?id=…&printsec=frontcover&img=1&zoom=1",
  "lookup_count": 3,
  "first_seen": "2026-12-13T15:04:05Z",
  "source": "catalog"
}
```

- `source` is `catalog` when answered from the catalog, `google_books` when just fetched.
- Fields the source doesn't provide are `""`, `[]` or `0`. `isbn10` is `""` for 979 books.
- `cover_url` is `""` when there is no cover; otherwise it is `https`.
- `Content-Type: application/json`.

## Errors

Body: `{"error": "<code>"}` with `Content-Type: application/json`. Callers switch on `error`, not
on free text (FR-011).

| Status | `error` | When |
|--------|---------|------|
| 400 | `invalid_code` | not a valid barcode or ISBN, or longer than 32 characters |
| 422 | `not_supported` | valid barcode that isn't a book |
| 404 | `not_found` | Google Books has no entry listing this ISBN |
| 503 | `temporarily_unavailable` | Google Books or the catalog unreachable, slow or rate-limited; retry later |
| 500 | `internal_error` | the service's own fault, e.g. Google Books rejected its key |

Any method other than `GET` gets 405; any other path gets 404 with no JSON body.
