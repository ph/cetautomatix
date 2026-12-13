# Research: OpenAPI Description of the Lookup API

## R1. OpenAPI version

- **Decision**: OpenAPI 3.0.3.
- **Rationale**: the Go generator chosen in R2 (oapi-codegen 2.5) supports 3.0 fully and 3.1 only
  partly. The API needs nothing 3.1 adds: no field is ever null, and examples fit 3.0's `example`.
  Every mainstream generator for other languages reads 3.0.3.
- **Alternatives**: 3.1.x, rejected because Go support is incomplete and it would gain nothing here.

## R2. Go client generator

- **Decision**: `oapi-codegen` from stable nixpkgs (2.5.1), added to the gate tools in `flake.nix`.
  It generates only the client and the types (`generate: {client: true, models: true}`), into
  `services/mimir/client/client.gen.go`. The generation runs through `go generate` and is
  configured by `services/mimir/client/oapi-codegen.yaml`.
- **Rationale**: it is the most widely used Go OpenAPI generator. It produces idiomatic,
  dependency-light code that a typed `ClientWithResponses` can use (`JSON200`, `JSON400`, …). It
  is also packaged in nixpkgs, so no tool needs installing outside the flake (constitution).
- **Alternatives**:
  - openapi-generator (Java): heavy, and its Go output is less idiomatic. It is still used once
    for the second-language check (R8).
  - ogen: stricter, but supports fewer schema shapes and has more runtime code.
  - A `go tool` directive in `go.mod`: rejected because the constitution says tools come from
    the Nix shell.

## R3. Where the files live

- **Decision**:
  - The description goes in `services/mimir/openapi.yaml`, next to the service it describes.
  - The generated client goes in `services/mimir/client/`, a public package (not `internal/`).
- **Rationale**: Principle I lets a tool reach a service "through the service's public
  interface". A public client package is that interface, so feature 003 (`mimir-cli`) may
  import it. It also keeps the generated code compiled, linted and vulnerability-scanned by the
  existing gates.
- **Alternatives**:
  - Generating only into a temporary directory during the gate: this proves generation works,
    but leaves no client to use or to test against the real handler.
  - Root `internal/`: the constitution reserves it for code shared by two services.

## R4. Validating the description and comparing it with the service

- **Decision**: one Go test, `services/mimir/internal/lookup/openapi_test.go`, which uses
  `github.com/getkin/kin-openapi` (v0.154). It runs in the existing `go-test` gate and:
  1. Loads `services/mimir/openapi.yaml` and runs `doc.Validate`, so the description must be
     valid OpenAPI 3.0.
  2. Builds the real routes with `lookup.Register` and a `Service` whose catalog and Google Books
     are the existing test stand-ins. It drives one request per outcome: a catalog hit, a fetched
     book, `invalid_code`, `not_supported`, `not_found`, `temporarily_unavailable` and
     `internal_error`. Each answer is checked with `openapi3filter.ValidateResponse`, which
     covers the status, the content type and the body against the schema.
  3. Checks coverage in the other direction, from the description to the service. Every status
     declared on the operation, every value of the `error` enum, and every value of `source`
     must be produced by at least one case. Every object schema must have `required` equal to
     its property names, and `additionalProperties: false`.
  4. Uses the generated client (R3) against an `httptest` server running the same routes. It
     looks up a book and reads typed fields, and reads each error code from the typed error
     answer. This turns US1 scenarios 3 and 4 into a test.
- **Rationale**: step 2 catches a field changed in the service: a missing required field, an
  extra field, a wrong type. Step 3 catches a field, status or error code added only to the
  description (spec US2 scenario 3, SC-004). Everything runs offline in milliseconds (SC-005),
  with no Google Books key (FR-007).
- **Why a dependency (Principle IV)**: the standard library cannot parse OpenAPI or validate JSON
  against a schema. kin-openapi is the reference Go implementation, and oapi-codegen itself is
  built on it. It is used only by tests, but it still goes in `go.mod`.
- **Alternatives**:
  - A separate CLI validator such as `vacuum`, `spectral` or `redocly`: it would add a tool and
    a gate, and still couldn't compare the description with the service.
  - Generating the server from the description: this would rewrite a handler that already works
    and violate FR-011's "no behaviour change".
  - Contract tests against a running binary: slower, and they would need the network fake
    anyway.

## R5. The plain-text 405 and 404 answers

- **Decision**: in OpenAPI, responses belong to an operation. A 405 is the answer to an
  operation that doesn't exist (POST, HEAD …), and the plain-text 404 is the answer to a path
  that doesn't exist, so neither can be a response of `GET /lookup/{code}`. Both are therefore
  described in words, in `info.description` and the path's `description`: their status, their
  `text/plain` content type, and the fact that the body must not be parsed. The test checks
  their status and content type directly. The 404 on `/lookup/{code}` itself, the JSON
  `not_found`, is a declared response.
- **Rationale**: this is the only way to meet FR-002 that standard tools read correctly.
  Declaring fake POST/HEAD operations would make generators emit client methods for calls that
  always fail.
- **Note for the owner**: this is how FR-002's "including the plain-text 405 and 404" is met.

## R6. The code parameter

- **Decision**: `code` is a `string` path parameter with no `pattern`, `minLength` or
  `maxLength`. Its description says, in words, that it is digits with optional hyphens or
  spaces, at most 32 bytes, URL-encoded.
- **Rationale**: this is required by the spec's edge case "code validation stays on the server",
  so generated clients never reject a code themselves.

## R7. The new gate

- **Decision**: a new gate, `openapi-client`, in `scripts/check` (and so in CI's step list).
  It runs `go generate ./services/mimir/client` and fails if the tree changed, using the same
  before/after `cksum` method as `nix-fmt`. It is a Go gate, so it reports "not applicable"
  without `go.mod`.
- **Rationale**: FR-007 requires that generating the client is checked. A client that is stale,
  or a description the generator rejects, then fails CI. Validity and comparison (R4) stay in
  `go-test`, so no other gate is needed.
- **Cost**: oapi-codegen on one small file takes well under a second, and the new test runs in
  milliseconds. That is far within SC-005's 60 s. The Nix closure grows by oapi-codegen only
  (about 30 MiB).

## R8. Second-language check (SC-002)

- **Decision**: a one-time manual run, recorded in the PR:
  `nix shell --inputs-from . nixpkgs#openapi-generator-cli -c openapi-generator-cli generate -i
  services/mimir/openapi.yaml -g typescript-fetch -o "$TMP"`. The pass condition is exit 0 with
  no errors.
- **Rationale**: the spec asks for a check, not a gate. `--inputs-from .` takes nixpkgs pinned by
  `flake.lock`, so it follows the constitution's rule that tools come from Nix, without adding
  Java to the dev shell.

## R9. The prose contract

- **Decision**: `specs/001-isbn-lookup/contracts/http-lookup.md` becomes a short page with:
  - a pointer to `services/mimir/openapi.yaml` as the source of truth;
  - the notes meant for people that a schema can't express: each successful call counts one
    lookup; `source` meanings; 979 books have no ISBN-10; retry on 503.
  The status table and the JSON example move into the description.
