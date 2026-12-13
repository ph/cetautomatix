# Implementation Plan: Search the Book Catalog in a Browser

**Branch**: `worktree-007-catalog-search` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/007-catalog-search/spec.md` (approved 2026-12-13)

## Summary

mimir gains a read-only search page, served on its own loopback address, plus the JSON request
that feeds it.

- **`GET /search?q=`** matches every word of the query against title, subtitle, authors,
  publisher and both ISBNs, ignoring case and accents. A whole valid ISBN finds that one book.
  The answer is the catalog size, the number of matches, and the first 100 books, most recently
  looked up first.
- **The page** is a React and TypeScript app built with Vite, with the React Compiler and
  shadcn/ui as the constitution requires. Its sources live in `services/mimir/web/`. The build
  is committed into `services/mimir/internal/webui/dist/` and embedded in mimir, so
  `go run ./services/mimir` still needs no Node.
- **A guard in front of every route**, the existing lookups included, refuses requests that
  name a foreign host (DNS rebinding) or that a browser marks as cross-site. mimir-cli is
  unaffected.
- **Privacy**: the page sends covers with no referrer, and mimir never logs the query.

## Technical Context

- **Language/Version**: Go 1.27 toolchain (module `go 1.26.0`); TypeScript on Node.js 24.22.3
  from the pinned stable nixpkgs.
- **Primary Dependencies**:
  - **Go**: standard library, `modernc.org/sqlite` (existing), `golang.org/x/text` (already
    indirect; becomes direct for accent folding).
  - **Web**: React, React Compiler, Vite, Tailwind + shadcn/ui (`input`, `card`, `alert`,
    `skeleton`), lucide-react.
  - **Web dev tools**: openapi-typescript, ESLint (with the React Compiler rules), Prettier,
    Vitest, Testing Library, jsdom. Each is justified in research R2.
- **Storage**: the existing SQLite catalog, read-only through new `Size`, `Each` and `Get`
  methods. No schema change.
- **Testing**:
  - **Go**: `go test -race`: matcher tables, read-only check, guard, handler, OpenAPI contract,
    logs, a load test and a benchmark.
  - **Web**: Vitest component tests.
  - **Live**: quickstart checks with curl, plus the owner's look in a browser.
- **Target Platform**: the owner's computer; recent desktop browsers.
- **Project Type**: an existing web service (mimir) gaining an embedded single-page frontend.
- **Performance Goals**: first results within 1 s for 95% of searches on 10,000 books (SC-001).
  Lookups keep spec 001's limits under 10 searches a second (SC-009).
- **Constraints**:
  - read-only (FR-007);
  - loopback only, plus the guard (FR-008, FR-009);
  - query never logged (FR-012);
  - no referrer on covers (FR-013);
  - at most 100 books per answer (FR-006);
  - `q` at most 200 characters.
- **Scale/Scope**: one new Go package (`guard`), one new handler file, three catalog methods, one
  embed package, a one-screen React app of about five components, five new gates.

## Constitution Check

*GATE: checked before Phase 0 research, and checked again after the Phase 1 design.*

| Principle | Status | Notes |
|---|---|---|
| I. Monorepo, one Go module | Pass | Frontend inside `services/mimir/` (`web/` sources, `internal/webui/` embed). The stub `web/go.mod` only hides `node_modules` from `./...` (research R1). It holds no Go code and is not a second real module |
| II. OpenTofu | Pass | No cloud resources |
| III. Spec-first | Pass | Spec approved after independent review; conformance table planned in the last PR |
| IV. Simplicity, stdlib first | Pass | Go: stdlib plus `x/text`, already in the graph. Web libraries are each justified (R2). No router, state or data-fetching library. Matching in Go instead of FTS (R4) |
| V. Observability without leaks | Pass | One log line per search and per refusal, with reasons. The query and URLs are never logged (R9) |
| Frontend (1.5.0) | Pass | React, React Compiler, shadcn/ui, TypeScript. Toolchain from the flake |
| Quality gates (1.5.0) | Pass | Five web gates are added to `scripts/check` and CI in the same change that adds the frontend (R10) |
| Stacks on trunk (1.5.0) | Pass | One stack rooted on `trunk` (below) |

Re-checked after design: unchanged. The one point that needs care is the committed build output
(R1). It is generated code checked by a gate, the same as the committed Go client.

## Project Structure

### Documentation (this feature)

```text
specs/007-catalog-search/
├── spec.md, plan.md, research.md, data-model.md, quickstart.md
├── contracts/search-api.md   # GET /search and the openapi.yaml changes
├── contracts/page.md         # what the page shows, its behaviour and headers
├── checklists/requirements.md
└── tasks.md                  # /speckit-tasks
```

### Source Code

```text
services/mimir/
├── main.go                      # wraps the router in guard.New(port); registers webui and /search
├── openapi.yaml                 # + /search, SearchResult, CatalogBook, invalid_query, 403 rule
├── client/client.gen.go         # regenerated
├── internal/guard/              # NEW: Host and Sec-Fetch-Site/Origin checks, refusal log (R6)
├── internal/catalog/catalog.go  # + Size, Each, Get (read-only, R5)
├── internal/search/             # NEW: normalise, match, Handler for GET /search, log (R3, R4, R9)
├── internal/lookup/openapi_test.go  # two operations; coverage includes /search
├── internal/webui/              # NEW: embed of dist/, file server with headers (R7)
│   └── dist/                    # committed Vite build (generated)
└── web/                         # NEW: frontend sources (stub go.mod hides node_modules)
    ├── go.mod                   # "module ignore"
    ├── package.json, package-lock.json, vite.config.ts, tsconfig*.json
    ├── eslint.config.js, .prettierrc, components.json, index.html
    └── src/
        ├── main.tsx, App.tsx, index.css
        ├── api/schema.d.ts      # generated by openapi-typescript (committed)
        ├── api/search.ts        # fetch with abort and 5 s timeout
        ├── components/ui/       # shadcn: input, card, alert, skeleton
        ├── components/BookCard.tsx, Cover.tsx
        └── *.test.tsx
flake.nix                        # nodejs_24 in gateTools
scripts/check                    # web-format, web-lint, web-typecheck, web-test, web-build
.github/workflows/ci.yml         # one step per new gate
.gitattributes                   # dist/ and schema.d.ts marked generated
CLAUDE.md                        # the page, the web folder, the new gates
```

**Structure Decision**: everything belongs to the mimir service (Constitution I). The Go side
grows two small packages, `guard` and `search`, rather than more code in `lookup`. Each has one
concern, and `search` depends only on a read-only catalog interface (R5).

### Stack layers (rooted on `trunk`)

| Layer | Branch | Content |
|---|---|---|
| 0 | `worktree-007-catalog-search` | spec, plan, tasks |
| 1 | `catalogsearch/1-guard` | `internal/guard`, wired into `main.go` for every route; `openapi.yaml` info text on the 403; tests. Fixes the existing cross-site lookup hole on its own |
| 2 | `catalogsearch/2-search-api` | catalog read methods, `internal/search`, `GET /search`, `openapi.yaml`, regenerated client, contract tests, load test and benchmark |
| 3 | `catalogsearch/3-page` | `web/`, `internal/webui`, flake Node, five gates in `scripts/check` and CI, `.gitattributes`, CLAUDE.md |
| 4 | `catalogsearch/4-records` | live quickstart results, conformance table, records |

## Complexity Tracking

| Choice | Why needed | Simpler alternative rejected because |
|---|---|---|
| Committed build output in `internal/webui/dist/` | `go run` and the Go gates keep working without Node | Building at run or generate time would make Node a requirement for running mimir |
| Stub `services/mimir/web/go.mod` | Go's `./...` walks `node_modules` and breaks on stray `.go` files (checked) | Moving the frontend outside `services/mimir/` would break Constitution I |
