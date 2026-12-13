# Data Model: OpenAPI Description of the Lookup API

No data is stored. These are the schemas the description declares. Every object has every
property in `required`, and `additionalProperties: false` (spec FR-004). No property is
`nullable`.

## Book (`components.schemas.Book`), the 200 answer

| Property | Type | Rule |
|---|---|---|
| `isbn13` | string | 13 digits in practice; no pattern, the server is the authority |
| `isbn10` | string | may be `""` (979 books) |
| `title` | string | may be `""` |
| `subtitle` | string | may be `""` |
| `authors` | array of string | may be `[]`, never null |
| `publisher` | string | may be `""` |
| `published_date` | string | free text as Google Books gives it (`2008`, `2008-05`, `2008-05-01`); no `format` |
| `page_count` | integer | `0` when unknown; minimum 0 |
| `language` | string | may be `""` |
| `cover_url` | string | `""` or an `https` link; no `format: uri` because `""` must pass |
| `lookup_count` | integer | minimum 1 |
| `first_seen` | string, `format: date-time` | UTC, RFC 3339, e.g. `2026-12-13T15:04:05Z` |
| `source` | string enum | `catalog`, `google_books` |

## Error (`components.schemas.Error`), the 400/404/422/500/503 answer

| Property | Type | Rule |
|---|---|---|
| `error` | string enum | `invalid_code`, `not_supported`, `not_found`, `temporarily_unavailable`, `internal_error` |

## Status → body (operation `lookupBook`, `GET /lookup/{code}`)

| Status | Content type | Schema | `error` values |
|---|---|---|---|
| 200 | `application/json` | Book | — |
| 400 | `application/json` | Error | `invalid_code` |
| 404 | `application/json` | Error | `not_found` |
| 422 | `application/json` | Error | `not_supported` |
| 500 | `application/json` | Error | `internal_error` |
| 503 | `application/json` | Error | `temporarily_unavailable` |

Described in words only (research R5): 405 `text/plain` for any other method; 404 `text/plain`
for any other path.
