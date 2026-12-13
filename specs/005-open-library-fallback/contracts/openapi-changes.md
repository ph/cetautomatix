# Contract: changes to `services/mimir/openapi.yaml`

The OpenAPI file stays the source of truth; regenerate the client with
`go generate ./services/mimir/client`. All changes are compatible: one enum value is added, and
the descriptions change.

| Place | Today | After |
|---|---|---|
| `info.description` | "...it has never seen from Google Books" | "...from Google Books, or from Open Library when Google Books has no entry" |
| `/lookup/{code}` description | "otherwise fetches it from Google Books" | "otherwise fetches it from Google Books or, when Google Books has no entry, from Open Library" |
| 404 description | "Google Books has no entry listing this ISBN." | "Neither Google Books nor Open Library has an entry listing this ISBN." |
| 503 description | "Google Books or the catalog is unreachable, slow or rate-limited" | "A book source (Google Books, or Open Library when it was needed) or the catalog is unreachable, slow, rate-limited or gave an unusable answer" |
| `Book.published_date` | "Free text as Google Books gives it" | "Free text as the source gives it" |
| `Book.cover_url` | Google's link | "an https link from Google Books or Open Library" |
| `Book.source` enum | `[catalog, google_books]` | `[catalog, google_books, open_library]`, with "open_library: just fetched from Open Library" |
| `Error.error` descriptions | not_found / temporarily_unavailable name Google only | name both sources as above |

`internal_error` is unchanged: Open Library has no credentials to reject.

The generated client gains `client.OpenLibrary BookSource = "open_library"`.
`openapi_test.go`'s check that every declared `source` occurs in some answer gains an
`open_library` case.
