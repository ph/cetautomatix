# Contract: `GET /lookup/{code}`

The authoritative, machine-readable contract is `services/mimir/openapi.yaml`. Statuses,
fields, types and error codes are defined there (spec 004), and tests check the handler against
it. A Go client generated from it is in `services/mimir/client`.

The service is served on `http://127.0.0.1:<MIMIR_PORT>` only (spec FR-014), with no
authentication (FR-012).

Notes for people:

- `{code}` is what the scanner typed, or an ISBN. The service alone decides whether it is valid.
- Each successful call adds one to the book's lookup count. Failures store and count nothing.
- `source` is `catalog` when the answer came from the catalog, and `google_books` when the book
  was just fetched.
- Fields the source doesn't provide are `""`, `[]` or `0`. They are never missing or null.
  `isbn10` is `""` for 979 books, and `cover_url` is `""` or an `https` link.
- Callers switch on the JSON `error` code, not on free text (FR-011). On
  `temporarily_unavailable` (503), retry later.
- Any method other than `GET` gets 405, and any other path gets 404. Both come with a short
  plain-text body that is not meant to be parsed.
