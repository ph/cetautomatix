# Quickstart: Continuous Integration on GitHub

Validation guide. Commands run from the repo root.

## 1. Run the gates locally

```sh
nix develop .#ci -c scripts/check          # every gate
nix develop .#ci -c scripts/check go-test  # one gate
```

On `trunk` before mimir lands, the Go gates print `not applicable: no Go code found (no go.mod)`
and the Nix gates run. With mimir, every gate runs.

## 2. Checks on GitHub

| # | Do | Expected |
|---|----|----------|
| a | Open a pull request into `trunk` changing only a comment | `ci` passes; every gate step passed or not applicable; summary table on the run page |
| b | Push a second commit before (a) finishes | the first run is cancelled, the second is the one shown |
| c | Open a stacked pull request (base = another branch) | `ci` runs on it too |
| d | Merge the lower layer of a stack | the upper pull request, now based on `trunk`, is checked again |
| e | Merge a pull request, then another right after | both `trunk` commits get a full `ci` run; neither is cancelled |
| f | Start `vulncheck` from the Actions tab | runs `govulncheck` on `trunk` within 15 minutes |
| g | Re-run (a) after a `trunk` run has saved the caches | result within 10 minutes; under 10 billed minutes in the run's usage |

## 3. One broken case per gate (SC-003)

Each in its own throwaway pull request with Go code present. The named gate fails; the summary
check fails; the merge button is blocked.

| Gate | Break it with |
|------|---------------|
| `go-build` | a syntax error in a `.go` file |
| `go-vet` | `fmt.Printf("%d", "x")` |
| `go-test` | a test that calls `t.Fatal("broken")` |
| `golangci-lint` | an unchecked error return (`os.Remove("x")`) |
| `govulncheck` | require a known-vulnerable module version that the code calls (e.g. an old `golang.org/x/net/html` with `html.Parse`) |
| `nix-fmt` | add extra spaces inside an attribute set in `flake.nix` |
| `statix` | write `x = x;` style code statix flags (e.g. `{ a = a; }` instead of `inherit a;`) |

## 4. Security and merge rule

- Workflow files declare `permissions: contents: read` and reference no secrets.
- Every `uses:` line is pinned to a 40-character SHA.
- `gh api repos/ph/cetautomatix/rulesets` lists the `trunk` rule requiring `ci`.
- A pull request from a fork fails at `refuse fork pull requests` before checkout.
