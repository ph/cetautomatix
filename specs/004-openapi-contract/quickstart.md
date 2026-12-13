# Quickstart: validating the OpenAPI description

From the repository root, in the dev shell (`direnv allow` or `nix develop`).

## 1. Every gate passes

`nix develop .#ci -c scripts/check` → all gates, including `go-test` (which runs
`openapi_test.go`) and the new `openapi-client`, report `passed`.

## 2. Generate a Go client in one command (US1, SC-001)

`go generate ./services/mimir/client` → no output, exit 0, `git status` clean. The client is
`services/mimir/client`; `client.NewClientWithResponses("http://127.0.0.1:8080")` then
`LookupBookWithResponse(ctx, code)` gives `JSON200` (a `Book`) or `JSON400`/`JSON404`/… (an
`Error`).

Live check, with mimir running (`go run ./services/mimir`): a 10-line throwaway program using
the client looks up `9780141036144` → typed title; `123` → `invalid_code`; `9790999999997`
→ `not_found`.

## 3. Mismatches are caught (US2, SC-004)

On throwaway branches, each must make `scripts/check go-test` (or `openapi-client`) fail and name
the problem:

| Change | Expected failure |
|---|---|
| rename `title` to `name` in `bookJSON` (handler.go) | response doesn't match schema: missing `title` / extra `name` |
| add a property `rating` to `Book` in openapi.yaml only | required `rating` missing from the answer |
| remove `not_supported` from the `error` enum | the 422 answer's value is not allowed |
| change the 422 status to 400 in `outcome()` | 422 declared but never produced; 400 body value not allowed |
| add `{"x": 1}` to the YAML so it's invalid OpenAPI | `doc.Validate` error |
| edit openapi.yaml without regenerating | `openapi-client` shows the client diff |

## 4. Second language (SC-002)

`nix shell --inputs-from . nixpkgs#openapi-generator-cli -c openapi-generator-cli generate -i
services/mimir/openapi.yaml -g typescript-fetch -o "$(mktemp -d)"` → exit 0, no `ERROR` lines.

## 5. Cost (SC-005)

Compare a PR run's results table with trunk's: the new step and the longer `go-test` add
≤ 60 s together.

## Results (2026-12-13)

- §1: all 8 gates passed locally, and CI passed on #95–#99.
- §2: the live run through the generated client with the real key matched every expectation
  (tasks.md T011).
- §3: all six drills caught locally (tasks.md T018). Drill (b) was pushed as #101, and CI
  failed it.
- §4: openapi-generator-cli 7.22.0, `typescript-fetch`: exit 0, no errors.
- §5: `go-test` 11 s and `openapi-client` under 1 s on #98, far below 60 s.
