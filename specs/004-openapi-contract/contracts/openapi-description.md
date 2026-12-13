# Contract: `services/mimir/openapi.yaml`

The deliverable. Its required shape (checked by `openapi_test.go`, research R4):

- `openapi: 3.0.3`; `info.title: mimir`, `info.version` matching the repository (e.g. `1.0.0`),
  `info.description` stating: no authentication; listens on 127.0.0.1 only; port from
  `MIMIR_PORT`, default 8080; every successful lookup counts; the plain-text 405 and 404 of R5.
- `servers: [{url: "http://127.0.0.1:8080"}]`.
- One path, `/lookup/{code}`, one operation, `get`, `operationId: lookupBook` (the generated
  method is `LookupBook`).
- Parameter `code`: `in: path`, required, `schema: {type: string}` with no constraints; the
  description states the accepted shape in words (R6).
- Responses exactly as in [data-model.md](../data-model.md), each with one `example`
  (FR-005); schemas by `$ref` to `Book` and `Error`.
- No `security`, no other paths or operations.

# Contract: gate `openapi-client`

Added to `scripts/check` (and to `GATES`, so CI gets a step):

| Situation | Output | Result |
|---|---|---|
| no `go.mod` | `openapi-client: not applicable (no go.mod)` | 0 |
| regenerated client identical to the committed one | `openapi-client: passed` | 0 |
| generator error, or the client changed | the diff or the error, then `openapi-client: failed` | 1 |

Run locally: `nix develop .#ci -c scripts/check openapi-client`. Fix: `go generate
./services/mimir/client` and commit.
