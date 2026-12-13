# Quickstart: Book Lookup by Barcode (mimir)

Validation guide. All commands run from the repo root inside the dev shell (`direnv allow` or
`nix develop`).

## 1. Checks

```sh
go build ./... && go vet ./... && go test -race ./... && golangci-lint run && govulncheck ./...
```

All pass, govulncheck reports no vulnerabilities.

## 2. Run

Get a Google Books key: Google Cloud console → APIs & Services → enable "Books API" →
Credentials → Create API key (restrict it to the Books API). Keep it out of the repo.

Put the key in `.envrc.local` at the repo root, which `.envrc` loads and git ignores. The
`export` is required: direnv passes on only exported variables. In a worktree, link the file
from the main checkout: `ln -s ../../../.envrc.local .envrc.local`.

```sh
echo 'export GOOGLE_BOOKS_API_KEY=…' >> .envrc.local && direnv allow
go run ./services/mimir          # listens on 127.0.0.1:8080, catalog in ./mimir.db
```

Without the key the service refuses to start, naming the missing variable.

## 3. End-to-end scenarios

| # | Request | Expected |
|---|---------|----------|
| a | `curl -s localhost:8080/lookup/9780141036144` | 200, `source: google_books`, `lookup_count: 1`, `https` cover |
| b | same again | 200, `source: catalog`, `lookup_count: 2` |
| c | `curl -s localhost:8080/lookup/0141036141` (ISBN-10 of the same book) | 200, `lookup_count: 3`, no new row |
| d | `curl -s localhost:8080/lookup/978-0-14-103614-4` | 200, `lookup_count: 4` |
| e | `curl -s localhost:8080/lookup/978014103614451299` (scanner sent a price add-on) | 200, same book |
| f | `curl -s localhost:8080/lookup/12345` | 400 `invalid_code` |
| g | `curl -s localhost:8080/lookup/883929247318` (a 12-digit UPC, e.g. a Blu-ray) | 422 `not_supported` |
| h | `curl -s localhost:8080/lookup/9790999999997` (valid check digit, unknown) | 404 `not_found` |
| i | stop the network (or start a second instance with `HTTPS_PROXY=http://127.0.0.1:9 MIMIR_PORT=8081`), look up a new ISBN | 503 `temporarily_unavailable`; look up the book from (a): still 200 |
| j | `curl -s -X POST localhost:8080/lookup/9780141036144` | 405 |
| k | from another machine on the LAN: `curl <your-ip>:8080/lookup/…` | connection refused |

Check the count directly: `sqlite3 mimir.db 'select isbn13, lookup_count from books'` (if
`sqlite3` is available; otherwise the next lookup's `lookup_count` shows it).

## 4. Concurrency (SC-003)

Covered by an automated test: 100 concurrent lookups of one new ISBN against a fake Google Books
leave one row with `lookup_count = 100`.
