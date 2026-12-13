# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## State of the repo

The repo is in an early stage. So far it only holds the Nix dev environment (`flake.nix`, `flake.lock`, `.envrc`). It has no application or infrastructure code, build, or tests yet. The tools in the dev shell suggest Google Cloud infrastructure managed with OpenTofu (Terraform), using BigQuery through `bq`. Update this file as code arrives.

## Dev environment

- Running `direnv allow` loads the dev shell automatically (`.envrc` contains `use flake`). Without direnv, run `nix develop`.
- The shell provides: `go`, `gopls`, `golangci-lint`, `govulncheck`, `ko`, `tofu` (OpenTofu, not `terraform`), `tflint`, `gcloud`/`bq`, `gh` with the `gh-stack` extension, `specify` (spec-kit), `claude-code`, and the Nix tools `nixfmt`, `statix` and `deadnix`.
- Go commands, from the repo root. There is no `go.mod` yet, so these apply once the first Go service exists:
  - `go build ./...`, `go vet ./...` and `go test ./...`.
  - `golangci-lint run` for linting.
  - `govulncheck ./...` to scan for known vulnerabilities that the code actually reaches.
- Nix formatting and lint:
  - `nix fmt` runs `nixfmt-tree` over the whole repo.
  - `statix check .` and `deadnix .` lint the Nix files.
- Do not put project or billing IDs, or keys such as `GOOGLE_BOOKS_API_KEY`, in `.envrc`, which is committed. Put them in `.envrc.local`, which `.envrc` loads when it exists and git ignores.

## Flake notes

- `nixpkgs` follows stable `nixos-26.05`. `nixpkgs-unstable` is used only for tools that need newer versions (currently `gh`, `gh-stack` and `spec-kit`). `gopls` and `govulncheck` also come from unstable: they read Go source, so they must be built with the same Go minor version as the stable `go_1_27` toolchain, and their stable builds use Go 1.26. Keep everything else on stable.
- `gh` looks for extensions only under `$XDG_DATA_HOME/gh/extensions`, never on `PATH`. The flake therefore wraps `gh` so that `XDG_DATA_HOME` points to a store `linkFarm` holding the pinned extensions. To add a gh extension, add it to `ghExtensions`. Installing it with `gh extension install` won't work because that directory is read-only.
- `claude-code` comes from the `sadjow/claude-code-nix` overlay. It is unfree and allowed explicitly through `allowUnfreePredicate`. In the package list it is written as `pkgs.claude-code` so it doesn't collide with the flake input of the same name.

## Workflow

- `.specify/memory/constitution.md` holds the project rules: monorepo layout, OpenTofu, spec-first, commit style, quality gates. Read it before planning work.
- Features go through spec-kit: `/speckit-specify` → `/speckit-plan` → `/speckit-tasks` → `/speckit-implement`. A spec needs the owner's approval before any code is written.
- Use stacked PRs through `gh stack`. The project skill in `.claude/skills/gh-stack/` covers how to use it.
- Do each unit of work in its own git worktree under `.claude/worktrees/` (Claude Code's `EnterWorktree`, or `git worktree add`), never by switching branches in the main checkout. Run independent work in parallel worktrees. Run `direnv allow` once in each new worktree, or use `nix develop -c …`. The git stash is shared by all worktrees, so set work aside with a WIP commit instead.
- The main branch is `trunk`. Stacks are based on it, and pull requests merge into it.
