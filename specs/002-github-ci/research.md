# Research: Continuous Integration on GitHub

Decisions behind [plan.md](plan.md). Versions and commit SHAs were looked up on 2026-12-13 and
are re-checked when the workflows are written.

## R1. Tools in CI come from a dedicated `ci` dev shell

- **Decision**: add `devShells.ci` to `flake.nix`, holding only the gate tools: `go_1_27`,
  `golangci-lint`, `pkgsUnstable.govulncheck` and `statix`, plus `git`. `nix fmt` uses the
  flake's existing `formatter` output, so it needs nothing in the shell. The default shell keeps
  every tool and gains nothing new; the two lists share the gate tools through one `let` binding
  so they cannot drift apart.
- **Rationale**: FR-012 (tools pinned by `flake.lock`) and FR-014 (no interactive-only tools).
  The default shell pulls in `claude-code` (unfree), `google-cloud-sdk` (large), `opentofu`,
  `tflint`, `gh` and `spec-kit`, none of which a gate uses. Downloading them on every cold run
  would threaten SC-002 and SC-007.
- **Alternatives**: the default shell in CI (too heavy, needs the unfree allowance); tools from
  setup actions such as `actions/setup-go` and `golangci-lint-action` (violates FR-012: versions
  would differ from the dev shell).

## R2. One command runs the gates, locally and in CI

- **Decision**: a POSIX shell script, `scripts/check`, takes a gate name or `all`. Each gate
  prints a header, runs its tool, and exits 0 on pass, non-zero on failure. A Go gate with no
  `go.mod` prints `not applicable: no Go code found (no go.mod)` and exits 0. Locally:
  `nix develop .#ci -c scripts/check` (all gates). CI calls the same script, one gate per step.
  `all` keeps going after a failure and exits non-zero if any gate failed, so a local run shows
  every problem at once. See [contracts/check-command.md](contracts/check-command.md).
- **Rationale**: FR-013 and SC-005 hold by design: CI cannot run a different command from the one
  documented. A shell script needs no new dependency (constitution IV).
- **Alternatives**: a Makefile (adds `make` to the shell for no gain); flake `checks`
  (`nix flake check`) running in the build sandbox, where `go test` and `govulncheck` have no
  network for modules and the vulnerability database; a Go program (more code than the job).

## R3. One job, one step per gate, plus a results table

- **Decision**: the pull request workflow has a single job named `ci`. Its steps: check out,
  install Nix, restore caches, build the `ci` shell (the "setup" step), then one step per gate,
  named after the gate (`go-build`, `go-vet`, `go-test`, `golangci-lint`, `govulncheck`,
  `nix-fmt`, `statix`). Every gate step runs even when an earlier one failed, unless the run was
  cancelled. A final step writes a table of each gate's result (passed, failed, not applicable)
  to the run's summary page. The `ci` job's own status is the summary check of FR-009.
- **Rationale**: GitHub bills each job rounded up to a whole minute, and every job would install
  Nix and restore the store again. Seven jobs would cost about seven times the setup and break
  SC-007 (10 billed minutes). Steps still meet FR-008: each gate appears by name in the check's
  log with its own output, setup is a separate step, and the summary table shows which gate
  failed one click from the pull request (SC-004). Because the job fails whenever a gate step
  fails, and a cancelled run is a failure in the merge rule, the job status is exactly FR-009's
  summary.
- **Alternatives**: one job per gate plus an aggregating job (cleaner pull request page, but
  roughly 7× the billed minutes on a private repository); a matrix (same cost problem).

## R4. Installing Nix and caching the store

- **Decision**: `cachix/install-nix-action` (v32.1.0, `382a9ed9481c7c1f94f68b72ef105b3417c73877`)
  to install Nix, and `nix-community/cache-nix-action` (v7.0.2,
  `7df957e333c1e5da7721f60227dbba6d06080569`) to save and restore `/nix/store` in the GitHub
  Actions cache, keyed on the hash of `flake.nix` and `flake.lock`. A Go build and module cache
  uses `actions/cache` (v6.1.0, `55cc8345863c7cc4c66a329aec7e433d2d1c52a9`), keyed on `go.sum`.
  Caches are saved only by runs on `trunk` (`save: false` on pull requests); pull requests only
  restore.
- **Rationale**: FR-015 rules out Cachix and FlakeHub, which need a token. GitHub already scopes
  caches so that a pull request's cache can't be read from `trunk`; saving only on `trunk` makes
  FR-020 hold outright and keeps the cache small. A warm cache avoids downloading the toolchain
  on every run (SC-002, SC-007).
- **Alternatives**: `DeterminateSystems/nix-installer-action` with FlakeHub Cache (needs a paid
  account and a token); no store cache (several minutes of downloads per run).

## R5. Triggers, cancellation and time limits

- **Decision**: the `ci` workflow runs on `pull_request` (types `opened`, `reopened`,
  `synchronize`, `edited`) and on `push` to `trunk`. No job or step is ever skipped by a
  condition, except gates when the run was cancelled.
  Concurrency group: the pull request number, or the commit SHA on `trunk`;
  `cancel-in-progress` is true only for pull requests. `timeout-minutes: 30` on the job. Runner
  pinned to `ubuntu-24.04`.
- **Rationale**: FR-001, FR-002, FR-003, FR-011. `edited` also fires on title and body edits,
  and every `edited` event runs the full job. Skipping the job when the base is unchanged would
  be unsafe: GitHub counts a skipped run as a pass, and the newest run of `ci` is the one the merge
  rule reads, so editing the title of a failing pull request would make it mergeable. The cost is
  small: edits made together with a push (as `gh stack submit` may do) fall in the same
  concurrency group, so the older run is cancelled. Grouping `trunk` runs by SHA means two quick
  merges never cancel each other (FR-002).
- **Alternatives**: `pull_request` with no type list (misses base changes); running on `edited`
  only when the base changed (unsafe, see above); a branch-wide
  concurrency group on `trunk` (would cancel a run that a later merge supersedes, hiding which
  merge broke it).

## R6. Security settings

- **Decision**: top-level `permissions: contents: read` in each workflow, nothing wider. No
  secrets referenced. No `pull_request_target` or `workflow_run`. Third-party actions limited to
  the three in R4 plus `actions/checkout` (v7.0.1, `3d3c42e5aac5ba805825da76410c181273ba90b1`),
  all pinned to a full SHA with the version in a comment. The first step fails the run, before
  checkout, when the pull request comes from a fork.
- **Rationale**: FR-015 to FR-019. A job skipped by a job-level `if` would count as a pass in the
  merge rule, so a fork pull request is failed with a message instead of skipped.
  `install-nix-action` is given no `github_access_token`, so the token's read-only scope is all
  it has.
- **Alternatives**: Dependabot to keep the pins current (useful, but not required by the spec;
  left for later under constitution IV).

## R7. Weekly vulnerability scan

- **Decision**: a second workflow, `vulncheck`, on `schedule` (Mondays 06:00 UTC) and
  `workflow_dispatch`, checked out at `trunk`, running only `scripts/check govulncheck` with a
  15-minute limit. It restores the caches but never saves.
- **Rationale**: FR-004, SC-006. A separate workflow keeps the scheduled result out of pull
  request checks and lets the owner start it from the Actions tab.
- **Alternatives**: a scheduled trigger on the `ci` workflow (runs every gate weekly, wasting
  minutes, and mixes scheduled results with push results).

## R8. Merge rule on `trunk`

- **Decision**: a repository ruleset on `trunk` requiring the status check `ci` to pass, created
  with `gh api` after the workflows have merged, and only with the owner's go-ahead (FR-010).
  "Require branches to be up to date" stays off, since stacks are rebased by `gh stack`.
- **Rationale**: a ruleset is GitHub's current mechanism and can be read back with `gh api`.
  Evidence that the account's plan allows it on a private repository: reading `trunk`'s
  protection returns "Branch not protected" and listing rulesets returns an empty list, where
  a plan without the feature answers with an upgrade message. Confirmed when the ruleset is
  created; if GitHub refuses, the owner decides between upgrading and dropping FR-010.
- **Alternatives**: classic branch protection (works too, but rulesets are what GitHub develops
  now); requiring branches to be up to date (forces a rebase on every merge in a stack).
