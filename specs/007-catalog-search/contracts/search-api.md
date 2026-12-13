# Contract: `GET /search` and the changes to `services/mimir/openapi.yaml`

`openapi.yaml` stays the source of truth (spec 004). After editing it, regenerate the Go client
(`go generate ./services/mimir/client`) and the page's types (`npm run gen:api` in
`services/mimir/web`); the `openapi-client` and `web-build` gates check both.

## New operation

`GET /search`, operationId `searchCatalog`. Read-only: it never changes a record or a count.

| Parameter | In | Rules |
|---|---|---|
| `q` | query, optional | At most 200 characters of valid UTF-8. Empty or only spaces means "no search": answer the catalog size, no books |

| Status | Body | When |
|---|---|---|
| 200 | `SearchResult` | always when the catalog could be read |
| 400 | `Error`, `invalid_query` | `q` longer than 200 characters or not valid UTF-8 |
| 503 | `Error`, `temporarily_unavailable` | the catalog can't be read |

`SearchResult` (`additionalProperties: false`, all required):

| Field | Type | Meaning |
|---|---|---|
| `catalog_size` | integer ≥ 0 | books in the catalog |
| `matches` | integer ≥ 0 | books matching `q` (0 when `q` is empty) |
| `books` | array of `CatalogBook`, at most 100 | first matches, most recently looked up first, then by ISBN-13 |

`CatalogBook` (`additionalProperties: false`, all required): `isbn13`, `title`, `subtitle`,
`authors` (array of strings), `publisher`, `published_date`, `cover_url` (`""` or `https` link),
`lookup_count` (integer ≥ 1). Empty strings mean unknown, as in `Book`.

Example: `GET /search?q=goscinny` →

```json
{"catalog_size": 412, "matches": 1, "books": [{"isbn13": "9782014002003",
 "title": "Le meilleur d’Asterix et Obelix - Idéfix", "subtitle": "",
 "authors": ["René Goscinny", "Albert Uderzo"], "publisher": "Editions Albert René",
 "published_date": "2015", "cover_url": "https://covers.openlibrary.org/b/id/14569827-M.jpg",
 "lookup_count": 3}]}
```

## Other changes

| Place | Change |
|---|---|
| `info.description` | Also serves a read-only search page at `/` and `/search`. Paths other than `/`, `/assets/…`, `/search` and `/lookup/{code}` get the plain-text 404. Every request is refused with a plain-text 403, which clients must not parse, when its `Host` isn't `localhost`, `127.0.0.1` or `[::1]` with mimir's port, or when a browser marks it as sent by another site (spec 007 FR-009). Tools that aren't browsers are unaffected. |
| `Error.error` enum | gains `invalid_query`: "the search text is longer than 200 characters or not valid text" |
| `lookupBook` | unchanged |

The page (`/`, `/assets/…`) is not described as operations: it is HTML and files, not API.
`openapi_test.go` stops assuming a single path. It checks both operations against the handler,
and its coverage test also covers `/search`'s statuses and the new error code.
