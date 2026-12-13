# Contract: what GitHub shows and enforces

## Workflows

| Workflow file | Name | Triggers | Job (check name) | Time limit |
|---------------|------|----------|------------------|------------|
| `.github/workflows/ci.yml` | `ci` | pull request opened, reopened, new commits, edited (which covers a base branch change); push to `trunk` | `ci` | 30 min |
| `.github/workflows/vulncheck.yml` | `vulncheck` | Mondays 06:00 UTC; started by hand | `govulncheck` | 15 min |

## The `ci` job

Steps, in order, each shown by name in the check's log:

1. `refuse fork pull requests`: fails with "pull requests from forks are not run" when the head
   repository is not this one; otherwise passes. Runs before any code is checked out.
2. `checkout`, `install nix`, `restore caches`, `setup` (builds the `ci` dev shell): tool
   setup, separate from the gates (FR-008).
3. One step per gate, named as in [check-command.md](check-command.md): `go-build`, `go-vet`,
   `go-test`, `golangci-lint`, `govulncheck`, `nix-fmt`, `statix`. Each runs
   `scripts/check <gate>` and runs even if an earlier gate failed, unless the run was cancelled.
4. The run's summary page shows a table with one row per gate.

The job's status is the summary check (FR-009): it passes only if every gate passed or was not
applicable.

## Merge rule

- Ruleset `trunk: require ci` on branch `trunk`, rule "require status checks to pass" with check
  `ci`. Branches need not be up to date. No bypass list.
- Pull requests with another base branch (stack layers) are checked but not blocked by the rule;
  they meet it when their base becomes `trunk`.

## Concurrency

- Pull requests: one run per pull request; a new commit cancels the older run.
- `trunk`: one run per commit, never cancelled by a later commit.

## Permissions

- Every workflow: `contents: read`, nothing else. No secrets.
