# Contract: the search page

## What the owner sees

| State | Shown |
|---|---|
| Opening, catalog has N books | Search box (focused), "N books in the catalog — search by title, author, publisher or ISBN" |
| Opening, catalog empty | Search box, "The catalog is empty — scan books with mimir-cli to fill it" |
| Waiting for an answer | Skeleton cards; the previous results stay until the new ones arrive |
| M matches, M ≤ 100 | "M books match", then M cards |
| M > 100 | "Showing the 100 most recently looked up of M — narrow your search", then 100 cards |
| No match | "No book matches “<query>”" |
| Query cut | "Only the first 200 characters are searched" under the box |
| Can't reach the catalog | Alert: "Can't reach the catalog right now — try again in a moment" (never "no book matches") |

Each card shows cover (64 px wide, or a book-icon placeholder), title (or "(untitled)"),
subtitle, authors joined by ", ", then publisher · date · ISBN-13 · "looked up N times".
Missing details are left out, not shown blank.

## Behaviour

- A search runs 300 ms after the last keystroke, or immediately on Enter. A new search cancels
  the one in flight; only the latest answer is shown.
- A request that fails, answers 503, or takes longer than 5 s shows the "can't reach" alert.
- Covers: only `https:` links are rendered, each `<img>` has `referrerpolicy="no-referrer"`,
  `loading="lazy"`, and an `alt` of the title; a failed load swaps in the placeholder.
- All catalog text is rendered as text; no HTML from the catalog is ever interpreted.
- Layout works down to a 400 px wide window.

## Response headers (set by mimir)

| Header | Page and files | API answers |
|---|---|---|
| `Content-Security-Policy` | `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' https:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'` | — |
| `Referrer-Policy` | `no-referrer` | `no-referrer` |
| `X-Content-Type-Options` | `nosniff` | `nosniff` |
| `Cache-Control` | `/assets/*`: `public, max-age=31536000, immutable`; `/`: `no-cache` | unchanged |
