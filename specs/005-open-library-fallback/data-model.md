# Data Model: Open Library Fallback

The catalog schema is unchanged: no origin column (spec FR-006). A book from Open Library is
stored like any other.

## `lookup.Source`

`catalog` | `google_books` | `open_library` (new). It is answered as the `source` field.

## `lookup.Result` (new field)

| Field | Values | Meaning |
|---|---|---|
| `Fallback` | `""`, `found`, `not_found`, `unavailable` | whether Open Library was tried, and its outcome; logged as `open_library` (FR-012) |

## `openlibrary.Client`

| Field | Default | Note |
|---|---|---|
| `BaseURL` | `https://openlibrary.org` | tests point it at `httptest` |
| `HTTP` | client with no cookie jar | |
| `Timeout` | 3.5 s | first request, including the wait at the gate |
| `Budget` | 4.5 s | whole Open Library step; the authors request gets what's left |
| `Contact` | "" | from `MIMIR_OPENLIBRARY_CONTACT`; validated at startup, never logged |
| User-Agent | `mimir (cetautomatix)`, or `mimir (cetautomatix; <Contact>)` | FR-013 as amended |
| gate | 1 s between request starts, or 334 ms with a contact | shared by every call on the client |
| in-flight | ISBN-13 → call | shared fetch (FR-009) |

## Outcome of `openlibrary.Client.Lookup(ctx, code)`

```text
details {} / delete / redirect twice / ISBN mismatch      → ErrNotFound
429, 5xx, network error, timeout, gate wait past deadline → ErrUnavailable
malformed or oversized body, empty title                  → ErrUnavailable
otherwise                                                  → catalog.Book (scanned ISBNs, R7 mapping)
```

## Lookup flow (`lookup.Service`)

```text
parse ─invalid/not a book→ error, no source contacted
catalog hit → catalog
Google Books found → google_books
Google Books unavailable / rejected → error (Open Library not tried)
Google Books not found ─Fallback nil→ not_found
                       ─Fallback found→ InsertOrIncrement → open_library, Fallback=found
                       ─Fallback not found→ not_found, Fallback=not_found
                       ─Fallback unavailable→ temporarily_unavailable, Fallback=unavailable
whole lookup under a 7.5 s deadline
```
