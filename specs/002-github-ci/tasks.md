---
description: "Task list for continuous integration on GitHub"
---

# Tasks: Continuous Integration on GitHub

**Input**: Design documents from `/specs/002-github-ci/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: the spec asks for proof, not unit tests: one deliberately broken case per gate
(SC-003, quickstart §3) and the GitHub checks in quickstart §2. Those are the acceptance tasks
below. There is no Go code in this feature.

**Organization**: grouped by user story. Stack layers (plan.md): layer 2 `ci/1-check` = Phase 1;
layer 3 `ci/2-workflows` = Phases 2–5; T018 runs after layer 3 merges into `trunk`.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependencies)
- **[Story]**: US1, US2, US3 from spec.md

---

## Phase 1: Setup — the gate command (layer `ci/1-check`)

**Purpose**: one command that runs every gate locally, with tools from the flake. Useful on its
own, before any workflow exists.

- [X] T001 Add `devShells.ci` to `flake.nix`: a `let` binding `gateTools = [ go_1_27 golangci-lint pkgsUnstable.govulncheck statix git ]` used by both `devShells.ci` (only these) and `devShells.default` (these plus every existing tool, with their current comments). `devShells.ci` MUST NOT include `claude-code`, `google-cloud-sdk`, `opentofu`, `tflint`, `ghWithExtensions` or `spec-kit` (FR-014). Run `nix flake check`, `nix fmt` (no changes) and `statix check .`.
- [X] T002 Write `scripts/check` (POSIX `sh`, executable) exactly as in `contracts/check-command.md`: gates `go-build`, `go-vet`, `go-test` (`go test -race -count=1 ./...`), `golangci-lint`, `govulncheck`, `nix-fmt` (`nix fmt` then `git diff --exit-code`, printing the diff), `statix` (`statix check .`); no argument or `all` = every gate in that order, continuing after failures; unknown gate → list gates, exit 2; not at the repo root → exit 2; Go gates without `go.mod` print verbatim `not applicable: no Go code found (no go.mod)` and pass; lines `==> <gate>` and `<gate>: passed|failed|not applicable (<reason>)`; exit 0 / 1 / 2; when `GITHUB_STEP_SUMMARY` is set, append `| <gate> | passed / failed / not applicable |`; never print the environment.
- [X] T003 Check `scripts/check` locally: in this worktree (no Go code) `nix develop .#ci -c scripts/check` shows the five Go gates not applicable, `nix-fmt` and `statix` passed, exit 0; `scripts/check nope` exits 2; with a deliberately misformatted `flake.nix`, `nix-fmt` fails and the run exits 1 (then revert). From the mimir worktree, `nix develop <this worktree>#ci -c <this worktree>/scripts/check` runs every Go gate and passes.
- [X] T004 [P] Update `CLAUDE.md`: in "Dev environment", add `nix develop .#ci -c scripts/check [gate…]` as the way to run every quality gate (the same command CI runs) and note the slim `ci` shell; add a short "CI" paragraph naming `.github/workflows/ci.yml` (every pull request and `trunk` commit, job `ci` required to merge into `trunk`) and `vulncheck.yml` (weekly).

**Checkpoint**: layer `ci/1-check` complete — commit, then `gh stack add ci/2-workflows`.

---

## Phase 2: Foundational — the `ci` workflow skeleton (layer `ci/2-workflows`)

**Purpose**: the job, its security settings and tool setup, shared by every story.

- [X] T005 Create `.github/workflows/ci.yml`: `name: ci`; top-level `permissions: contents: read` and nothing else; no secrets anywhere; one job `ci` on `ubuntu-24.04` with `timeout-minutes: 30`. Steps, in this order and with these names (contracts/github-checks.md): `refuse fork pull requests` (when `github.event_name == 'pull_request'` and `github.event.pull_request.head.repo.full_name != github.repository`, print "pull requests from forks are not run" and `exit 1`; otherwise do nothing — never a job-level `if`, a skipped job counts as a pass); `checkout` (`actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`, `persist-credentials: false`); `install nix` (`cachix/install-nix-action@382a9ed9481c7c1f94f68b72ef105b3417c73877 # v32.1.0`, no token); `restore caches` (`nix-community/cache-nix-action@7df957e333c1e5da7721f60227dbba6d06080569 # v7.0.2` with `primary-key` from OS and `hashFiles('flake.nix','flake.lock')`, `save: ${{ github.ref == 'refs/heads/trunk' }}`; and `actions/cache@55cc8345863c7cc4c66a329aec7e433d2d1c52a9 # v6.1.0` for `~/go/pkg/mod` and `~/.cache/go-build` keyed on `hashFiles('**/go.sum')`, saving only on `trunk` via `actions/cache/restore` + `actions/cache/save` with `if: github.ref == 'refs/heads/trunk'`); `setup` (`nix develop .#ci -c true`, then write the summary header `| gate | result |` / `|---|---|` to `$GITHUB_STEP_SUMMARY`).
- [X] T006 Verify every `uses:` in `.github/workflows/ci.yml` is pinned to a 40-character SHA with a version comment, and re-check that each SHA is still the commit of that release tag (`gh api repos/<owner>/<repo>/commits/<tag> -q .sha`); update both if a newer patch release exists.

**Checkpoint**: skeleton in place; no gate steps or triggers yet.

---

## Phase 3: User Story 1 — every pull request is checked (Priority: P1) 🎯 MVP

**Goal**: each gate runs as its own named step on every pull request, the `ci` job is the summary
check, and merging into `trunk` is blocked until it passes.

**Independent Test**: a comment-only pull request passes every gate; a pull request with a lint
error fails `golangci-lint` and cannot be merged into `trunk`.

- [X] T007 [US1] In `.github/workflows/ci.yml`, add the trigger `pull_request` with `types: [opened, reopened, synchronize, edited]` (every type runs the full job; research R5) and one step per gate after `setup`, named `go-build`, `go-vet`, `go-test`, `golangci-lint`, `govulncheck`, `nix-fmt`, `statix`, each running `nix develop .#ci -c scripts/check <gate>` with `if: ${{ !cancelled() }}`, so every gate reports even after an earlier one failed.
- [X] T008 [US1] Lint the workflow locally before pushing: parse `.github/workflows/ci.yml` with `python3 -c 'import yaml…'` or `nix run nixpkgs#actionlint -- .github/workflows/*.yml` (actionlint run ad hoc, not added to the flake), fix every finding.
- [X] T009 [US1] With the owner's go-ahead to push: submit the stack (`gh stack submit --auto`) and check quickstart §2 row (a) on this layer's own pull request: `ci` passes, the five Go gates say not applicable, `nix-fmt` and `statix` pass, the summary table is on the run page.
  - 2026-12-13: PR #53, run 49133240166 passed in about 1 min (cold cache): Go gates not applicable, `nix-fmt` and `statix` passed, summary table on the run page.
- [X] T010 [US1] SC-003: run quickstart §3 — one throwaway pull request per gate, based on a branch that has the mimir Go code (or on `trunk` once mimir has merged), each breaking one gate as listed; record that the named gate failed and `ci` failed; close the pull requests and delete their branches.
  - 2026-12-13: throwaway PRs #61–#67, each failed its own gate: syntax error → `go-build` (and every Go gate); `Printf("%d", "x")` → `go-vet` (also `go-test`, `golangci-lint`); `t.Fatal` → `go-test`; unchecked `os.Remove` → `golangci-lint`; `x/text` v0.3.7 calling `ParseAcceptLanguage` → `govulncheck` (GO-2022-1059); misformatted `flake.nix` → `nix-fmt`; manual inherit → `statix`. Closed, branches deleted.

**Checkpoint**: US1 delivers value as soon as layer 3 merges; T018 adds the merge block.

---

## Phase 4: User Story 2 — stacked pull requests (Priority: P2)

**Goal**: pull requests based on other branches are checked, and a newer push stops the older run.

**Independent Test**: push a two-layer stack, both pull requests are checked; push the top layer
twice quickly, the first run is cancelled.

- [X] T011 [US2] In `.github/workflows/ci.yml`, add `concurrency: { group: "ci-${{ github.event.pull_request.number || github.sha }}", cancel-in-progress: ${{ github.event_name == 'pull_request' }} }`, and confirm the `pull_request` trigger has no `branches:` filter, so any base branch is checked (FR-001).
- [ ] T012 [US2] Check quickstart §2 rows (b), (c) and (d) on the CI stack itself (layer 2 is based on layer 1, so its pull request is a stacked one); record the run links.
  - 2026-12-13: (b) and (c) passed on PR #53 (runs 49133427509 cancelled, 49133444011 passed). (d) not observed: both stacks so far were merged as a single commit, so no upper PR was ever retargeted to `trunk`. The `edited` trigger that covers it is in place; check it on the first stack merged layer by layer.

**Checkpoint**: every layer of every stack is checked.

---

## Phase 5: User Story 3 — `trunk` after merges and over time (Priority: P3)

**Goal**: every `trunk` commit gets a full run that is never cancelled, and `trunk` is scanned
weekly.

**Independent Test**: merge a pull request and see `trunk` checked; start `vulncheck` by hand.

- [X] T013 [US3] In `.github/workflows/ci.yml`, add the trigger `push: { branches: [trunk] }`. With T011's concurrency group, each `trunk` commit is its own group and is never cancelled (FR-002); the cache steps save only on `trunk` (T005).
- [X] T014 [P] [US3] Create `.github/workflows/vulncheck.yml`: `name: vulncheck`; `on: schedule: - cron: '0 6 * * 1'` and `workflow_dispatch`; `permissions: contents: read`; one job `govulncheck` on `ubuntu-24.04`, `timeout-minutes: 15`; steps `checkout` (pinned, `ref: trunk`, `persist-credentials: false`), `install nix` (pinned), `restore caches` (same keys as `ci.yml`, `save: false` / restore only), `setup` (`nix develop .#ci -c true`), `govulncheck` (`nix develop .#ci -c scripts/check govulncheck`; reports not applicable without Go code, FR-004). Pins exactly as in T005.
- [ ] T015 [US3] After layer 3 merges (or on the owner's go-ahead to test earlier): check quickstart §2 rows (e) and (f) — two quick merges each get a full `trunk` run; `vulncheck` started by hand finishes within 15 minutes.
  - 2026-12-13: every `trunk` commit got a full run (49134076418 after the CI stack, 49136414043 after mimir, all seven gates passing); `vulncheck` started by hand passed in 42 s (run 49134174194). Two separate quick merges not observed yet, for the same reason as T012 (d).

**Checkpoint**: all three stories done.

---

## Phase 6: Polish & enforcement

- [X] T016 Run T008's workflow lint again over both files and `nix develop .#ci -c scripts/check` over the whole tree; all pass.
- [X] T017 SC-002 and SC-007: after a `trunk` run has saved the caches, re-run a pull request's `ci` 5 times; record the median time to result (≤ 10 min) and the billed minutes per run (≤ 10) from the run's usage page; record one cold-cache run (≤ 20 min). If a target is missed, report it to the owner with the numbers before changing anything.
  - 2026-12-13: warm caches, PR #68 run 49136705710, five attempts: 53, 53, 51, 58, 40 s (median 53 s, target 10 min). Slowest cold run so far 2 min 7 s (PR #57, Go cache cold; target 20 min). One job under a minute per run, so 1 billed minute (target 10); the timing API reported 0 billable ms (included minutes).
- [X] T018 With the owner's explicit go-ahead, after layer 3 has merged into `trunk`: create the ruleset from `contracts/github-checks.md` — `gh api -X POST repos/ph/cetautomatix/rulesets` with name `trunk: require ci`, target branch `trunk`, enforcement `active`, rule `required_status_checks` with context `ci` and `strict_required_status_checks_policy: false`, no bypass actors. If GitHub refuses because of the plan, stop and ask the owner (research R8). Read it back with `gh api repos/ph/cetautomatix/rulesets` and confirm a failing pull request into `trunk` shows merging blocked (SC-005).
  - 2026-12-13: ruleset 29419230 `trunk: require ci`, active, requires `ci`, not strict, no bypass. Throwaway PRs #66 and #67 into `trunk` showed merging BLOCKED while `ci` failed.
- [X] T019 Conformance: check every acceptance scenario, edge case, FR-001–FR-020 and SC-001–SC-007 against the result, one by one, and put the table in the pull request descriptions (constitution III).
  - 2026-12-13: conformance table in PR #68; per-layer tables in #52 and #53.

---

## Dependencies & Execution Order

- **Phase 1** (T001–T004) has no dependencies; T002 needs T001's shell to test; T004 is
  independent.
- **Phase 2** (T005–T006) needs Phase 1 (`scripts/check`, `devShells.ci`).
- **US1** (T007–T010) needs Phase 2. T009 and T010 need the owner's go-ahead to push.
- **US2** (T011–T012) and **US3** (T013–T015) need T007; they edit the same file, so in sequence.
  T014 is a separate file and can be written alongside T011–T013.
- **Polish**: T017 needs a saved `trunk` cache, so after layer 3 merges; T018 after layer 3
  merges and the owner's go-ahead; T019 last.

## Parallel Example

```text
Phase 1:   T004 (CLAUDE.md) alongside T001–T003
Phases 4–5: T014 (vulncheck.yml) alongside T011, T013 (ci.yml)
```

## Implementation Strategy

1. Layer `ci/1-check`: T001–T004. The gates can be run locally by anyone from here on.
2. Layer `ci/2-workflows`: T005–T008, T011, T013, T014, T016 — the full workflow, linted locally.
3. Push and open draft pull requests (owner's go-ahead): T009, T012, T010.
4. After layer 3 merges: T015, T017, then T018 (owner's go-ahead), then T019.

MVP: US1 (T001–T009). US2 and US3 are small additions to the same file and ship in the same layer.
