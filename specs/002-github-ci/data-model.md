# Data Model: Continuous Integration on GitHub

CI stores no data of its own. These are the things it works with, as GitHub and
`scripts/check` represent them.

## Gate

| Field | Values |
|-------|--------|
| name | `go-build`, `go-vet`, `go-test`, `golangci-lint`, `govulncheck`, `nix-fmt`, `statix` |
| applies when | Go gates: `go.mod` exists at the repo root. Nix gates: always. |
| result | `passed`, `failed`, `not applicable` (with reason) |

`not applicable` is reported to GitHub as a passed step with the reason in its output, never as a
skipped step (FR-007).

## Run

One execution of the `ci` workflow for one commit.

| Field | Values |
|-------|--------|
| trigger | pull request (opened, reopened, new commits, base changed) or push to `trunk` |
| concurrency group | pull request number, or commit SHA on `trunk` |
| status | in progress → passed / failed / cancelled / timed out (30 min) |

```text
pull request run:  in progress ──newer commit pushed──→ cancelled (superseded)
                        │
                        ├─ every gate passed or not applicable ─→ passed
                        └─ any gate failed, or timed out ───────→ failed
trunk run:         in progress ─→ passed / failed   (never cancelled by a newer commit)
```

## Summary check

The `ci` job's status. `trunk`'s ruleset requires it (FR-010). Passed only when the run passed;
failed, cancelled and timed-out runs all block the merge.

## Caches

| Cache | Key | Saved by | Restored by |
|-------|-----|----------|-------------|
| Nix store | OS + hash of `flake.nix`, `flake.lock` | `trunk` runs | every run |
| Go build and modules | OS + hash of `go.sum` | `trunk` runs | every run |

Pull request runs never save, so nothing a pull request writes reaches `trunk` (FR-020).
