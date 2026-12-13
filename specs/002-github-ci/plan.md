# Implementation Plan: Continuous Integration on GitHub

**Branch**: `002-github-ci` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/002-github-ci/spec.md`

## Summary

GitHub Actions runs the constitution's Go and Nix gates on every pull request (stacked ones
included) and on every `trunk` commit, and scans `trunk` weekly for new vulnerabilities. All
gate tools come from a new, slim `ci` dev shell in the flake, and every gate is run through one
script, `scripts/check`, which contributors also run locally. A single `ci` job runs one step per
gate and its status is the check that a `trunk` ruleset requires before merging.

## Technical Context

**Language/Version**: GitHub Actions workflow YAML; POSIX `sh` for `scripts/check`; Nix for the
`ci` dev shell. Gates use Go 1.27.5 (`go_1_27`), golangci-lint and statix from stable nixpkgs,
govulncheck from unstable (as the default shell does today).

**Primary Dependencies**: `actions/checkout`, `cachix/install-nix-action`,
`nix-community/cache-nix-action`, `actions/cache`, each pinned to a commit SHA (research R4, R6).
No new Go dependency.

**Storage**: GitHub Actions cache for the Nix store and Go caches, saved only by `trunk` runs.

**Testing**: the quickstart's broken case per gate (SC-003), run once at acceptance; `scripts/check`
run locally on `trunk` (Go not applicable) and on the mimir stack (every gate).

**Target Platform**: GitHub-hosted `ubuntu-24.04` runners, private repository.

**Project Type**: repository tooling (CI configuration and a script).

**Performance Goals**: results within 10 minutes with a warm cache, 20 cold (SC-002); at most 10
billed minutes per warm pull request run (SC-007).

**Constraints**: no secrets; read-only token; no `pull_request_target` or `workflow_run`; tools
only from `flake.lock`; job limit 30 minutes, scan 15.

**Scale/Scope**: one repository, one contributor plus agents, a few stacks of pull requests a
week.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle / rule | Status | How |
|------------------|--------|-----|
| I. Monorepo, one Go module | Pass | No Go code added. Go gates run `./...` from the root module. |
| II. Infrastructure as code | Pass | No cloud resources. The `trunk` ruleset is a GitHub repository setting, not Google Cloud; it is created with a recorded `gh api` call (contract) and read back. |
| III. Spec first | Pass | Spec reviewed independently and approved by the owner (2026-12-13). Conformance check to go in the pull request. |
| IV. Simplicity | Pass | No new Go dependency. Four pinned actions, each needed (R4, R6). OpenTofu gates and Dependabot left out until needed. One job instead of seven (R3). |
| V. Observability without leaks | Pass | No secrets exist to leak; the script never prints the environment. |
| Dev environment from the flake | Pass | Every gate tool comes from `devShells.ci` (R1); govulncheck from unstable for the reason already noted in the flake. |
| Platform: Cloud Run / ko / Pub/Sub | N/A | No service. |
| Stacked PRs, worktrees, commits | Pass | Work in worktree `002-github-ci`; layers below. |
| Quality gates | Pass | This feature runs them: Go (with `-race`, stricter), Nix (`nix fmt`, `statix`). OpenTofu gates deferred: no `infra/` (spec Assumptions). |

Re-check after Phase 1 design: unchanged, all pass. No Complexity Tracking entries.

## Project Structure

### Documentation (this feature)

```text
specs/002-github-ci/
├── spec.md
├── plan.md              # this file
├── research.md          # R1–R8
├── data-model.md        # gates, runs, summary check, caches
├── quickstart.md        # local run, GitHub checks, one broken case per gate
├── contracts/
│   ├── check-command.md # scripts/check: gates, output, exit codes
│   └── github-checks.md # workflows, job steps, merge rule, concurrency, permissions
├── checklists/requirements.md
└── tasks.md             # /speckit-tasks
```

### Source Code (repository root)

```text
flake.nix                     # + devShells.ci (gate tools only), shared tool list
scripts/check                 # the gate runner (POSIX sh, executable)
.github/workflows/ci.yml      # pull requests and trunk: job `ci`
.github/workflows/vulncheck.yml  # weekly and manual govulncheck on trunk
CLAUDE.md                     # how to run the gates; what CI does
```

**Structure Decision**: repository-level tooling only. The script lives in `scripts/` so it is
not mistaken for a service; the workflows live where GitHub requires them.

### Stack layers

1. `002-github-ci`: spec, plan, tasks (this branch).
2. `ci/1-check`: `devShells.ci`, `scripts/check`, `CLAUDE.md`. Usable locally on its own.
3. `ci/2-workflows`: `ci.yml` and `vulncheck.yml`. Its own pull request is the first one CI
   checks.
4. After layer 3 merges into `trunk`, with the owner's go-ahead: create the `trunk` ruleset
   (no code change; recorded in tasks and the pull request).

The mimir stack is independent. Whichever lands first, the other's pull requests are checked once
rebased onto `trunk`; with mimir in, the Go gates go from not applicable to running.

## Complexity Tracking

No violations to justify.
