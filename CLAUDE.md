# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Layout

This is a monorepo with one Go module, `github.com/ph/cetautomatix`, whose `go.mod` is at the root. Each service lives in `services/<name>/`, and its private packages go in `services/<name>/internal/`. Command-line tools that a person runs live in `cmd/<name>/`, with private packages in `cmd/<name>/internal/`. The root `internal/` is only for code that two or more services share. Infrastructure, when there is any, is OpenTofu in `infra/`. Features are specified under `specs/<NNN-feature>/`; see the Workflow section.

Services:
- `services/mimir`: looks up books by scanned barcode or ISBN, with a local SQLite catalog and Google Books as the source, falling back to Open Library when Google Books has no entry (spec `specs/005-open-library-fallback/`). It runs locally: `GOOGLE_BOOKS_API_KEY=… go run ./services/mimir` listens on `127.0.0.1:8080`. Spec: `specs/001-isbn-lookup/`. Its API is described in `services/mimir/openapi.yaml` (OpenAPI 3.0.3, the source of truth, spec `specs/004-openapi-contract/`); the Go client in `services/mimir/client` is generated from it with `go generate ./services/mimir/client`, and `services/mimir/internal/lookup/openapi_test.go` checks that the description is valid and matches the handler. It also serves a read-only search page at `http://127.0.0.1:8080/`, backed by `GET /search` (spec `specs/007-catalog-search/`), and refuses requests that name a host other than localhost, 127.0.0.1 or [::1] with its port, or that a browser marks as cross-site (`services/mimir/internal/guard`). Searches read through their own read-only catalog handle, so they never delay lookups.
- The search page's sources are in `services/mimir/web/` (React with the React Compiler, shadcn/ui, Tailwind, Vite, TypeScript). `npm run dev` there serves it with a proxy to a mimir on port 8080, and `npm test` runs its tests. The built page is committed in `services/mimir/internal/webui/dist/` and embedded, so running mimir needs no Node: after changing the page or `openapi.yaml`, run `npm run gen:api && npm run build` in `services/mimir/web` and commit the result (the `web-build` gate checks it). The empty `go.mod` there keeps `go ./...` out of `node_modules`.

Tools:
- `cmd/mimir-cli`: sends scanned or typed codes to mimir through `services/mimir/client` and shows each book. `go run ./cmd/mimir-cli` starts a session (scan or type codes, `q` to quit); pass codes as arguments or pipe them in for plain one-line-per-code output and a script-friendly exit status; `-port` if mimir isn't on 8080. In a session it shows the latest book's cover beside the results on terminals that report Kitty, iTerm2 or sixel pictures (`-covers auto|on|off`, spec `specs/006-cli-covers/`). Spec: `specs/003-scan-cli/`.

## Dev environment

- Running `direnv allow` loads the dev shell automatically (`.envrc` contains `use flake`). Without direnv, run `nix develop`.
- The shell provides: `go`, `gopls`, `node` and `npm` (Node.js 24, for the search page), `golangci-lint`, `govulncheck`, `ko`, `tofu` (OpenTofu, not `terraform`), `tflint`, `gcloud`/`bq`, `gh` with the `gh-stack` extension, `specify` (spec-kit), `claude-code`, and the Nix tools `nixfmt`, `statix` and `deadnix`.
- Go commands, from the repo root:
  - `go build ./...`, `go vet ./...` and `go test ./...`.
  - To run a single test: `go test ./services/mimir/... -run TestParse -v` (or `go test ./cmd/mimir-cli/... -run TestLookup -v`).
  - `golangci-lint run` for linting.
  - `govulncheck ./...` to scan for known vulnerabilities that the code actually reaches.
- Nix formatting and lint:
  - `nix fmt` runs `nixfmt-tree` over the whole repo.
  - `statix check .` and `deadnix .` lint the Nix files.
- Do not put project or billing IDs, or keys such as `GOOGLE_BOOKS_API_KEY`, in `.envrc`, which is committed. Put them in `.envrc.local`, which `.envrc` loads when it exists and git ignores. `MIMIR_OPENLIBRARY_CONTACT` (optional, an email that raises Open Library's rate limit from 1 to 3 requests a second; mimir never logs it) also goes there.
- To run every quality gate, use `nix develop .#ci -c scripts/check`, or name gates: `scripts/check go-test golangci-lint`. Gates: `go-build`, `go-vet`, `go-test` (with `-race`), `openapi-client` (the generated client in `services/mimir/client` matches `openapi.yaml`), `web-format`, `web-lint`, `web-typecheck`, `web-test`, `web-build` (the committed page build and its API types match their sources), `golangci-lint`, `govulncheck`, `nix-fmt`, `statix`. Without a `go.mod` the Go gates report "not applicable", and without `services/mimir/web/package.json` the web gates do; the web gates run `npm ci` when `node_modules` is missing or older than the lock file. This is the exact command CI runs.

## Flake notes

- `nixpkgs` follows stable `nixos-26.05`. `nixpkgs-unstable` is used only for tools that need newer versions (currently `gh`, `gh-stack` and `spec-kit`). `gopls` and `govulncheck` also come from unstable: they read Go source, so they must be built with the same Go minor version as the stable `go_1_27` toolchain, and their stable builds use Go 1.26. Keep everything else on stable.
- `gh` looks for extensions only under `$XDG_DATA_HOME/gh/extensions`, never on `PATH`. The flake therefore wraps `gh` so that `XDG_DATA_HOME` points to a store `linkFarm` holding the pinned extensions. To add a gh extension, add it to `ghExtensions`. Installing it with `gh extension install` won't work because that directory is read-only.
- `claude-code` comes from the `sadjow/claude-code-nix` overlay. It is unfree and allowed explicitly through `allowUnfreePredicate`. In the package list it is written as `pkgs.claude-code` so it doesn't collide with the flake input of the same name.
- `devShells.ci` (`nix develop .#ci`) holds only the gate tools, listed once in `gateTools` and shared with the default shell, so their versions can't drift apart. CI uses it, so keep interactive tools (claude-code, gcloud, tofu, gh, spec-kit) out of it.

## CI

- `.github/workflows/ci.yml` runs the job `ci` on every pull request, whatever its base branch, and on every commit to `trunk`. It runs one step per gate through `scripts/check`, plus a results table on the run page. Merging into `trunk` requires `ci` to pass. A newer push cancels a pull request's older run; `trunk` runs are never cancelled.
- `.github/workflows/vulncheck.yml` runs `govulncheck` on `trunk` every Monday, and can also be started from the Actions tab.
- Actions are pinned to full commit SHAs, workflows get a read-only token, and CI uses no secrets. Keep it that way. The repository is private, so runs use the account's Actions minutes.

## Workflow

- `.specify/memory/constitution.md` holds the project rules: monorepo layout, OpenTofu, spec-first, commit style, quality gates. Read it before planning work.
- Features go through spec-kit: `/speckit-specify` → `/speckit-plan` → `/speckit-tasks` → `/speckit-implement`. A spec needs the owner's approval before any code is written.
- Use stacked PRs through `gh stack`. The project skill in `.claude/skills/gh-stack/` covers how to use it.
- Do each unit of work in its own git worktree under `.claude/worktrees/` (Claude Code's `EnterWorktree`, or `git worktree add`), never by switching branches in the main checkout. Run independent work in parallel worktrees. Run `direnv allow` once in each new worktree, or use `nix develop -c …`. The git stash is shared by all worktrees, so set work aside with a WIP commit instead.
- The main branch is `trunk`. Stacks are based on it, and pull requests merge into it.
