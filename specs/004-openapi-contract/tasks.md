---
description: "Tasks for the OpenAPI description of the mimir lookup API"
---

# Tasks: Machine-Readable Description of the Lookup API

**Input**: Design documents from `specs/004-openapi-contract/`

**Prerequisites**: plan.md, spec.md, research.md (R1–R9), data-model.md,
contracts/openapi-description.md, quickstart.md

**Tests**: required by the spec. FR-007 makes the checks themselves a deliverable, so test tasks
are included.

**Organization**: grouped by user story. US1 (P1) generates a client; US2 (P2) keeps the
description honest.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on an unfinished task)
- **[Story]**: US1 or US2, from spec.md
- All paths are from the repository root. Run commands in the dev shell (`nix develop`, or
  direnv).

## Stack layers

Each layer is one pull request in a `gh stack`, opened ready for review. Each one passes every
gate on its own.

| Layer | Branch | Tasks |
|---|---|---|
| 1 | `openapi/1-description` | T001–T005 |
| 2 | `openapi/2-client` | T006–T013 |
| 3 | `openapi/3-drift` | T014–T020 |
| 4 | `openapi/4-records` | T021–T025 |

---

## Phase 1: Setup

**Purpose**: the tool and the dependency the later phases need.

- [X] T001 Add `oapi-codegen` (stable nixpkgs, 2.5.1) to `gateTools` in `flake.nix`, with a
  comment: "Generates services/mimir/client from openapi.yaml (spec 004)". Run `nix fmt` and
  `statix check .`, then check that `nix develop .#ci -c oapi-codegen -version` prints 2.5.1.
- [X] T002 [P] Add the test dependency: `go get github.com/getkin/kin-openapi@v0.154.0`, then
  `go mod tidy` once T004 imports it. Check that `govulncheck ./...` reports no findings for the
  new modules. Justification (Principle IV): the standard library cannot parse OpenAPI or
  validate JSON against a schema (research R4).

---

## Phase 2: Foundational

**Purpose**: the description itself. Both stories need it.

**⚠️ No user story work starts until T003 and T004 pass.**

- [X] T003 Write `services/mimir/openapi.yaml` by hand, following
  `contracts/openapi-description.md` and `data-model.md` exactly.
  - **Document**: `openapi: 3.0.3`; `info.title: mimir`; `info.version: 1.0.0`;
    `servers: [{url: http://127.0.0.1:8080}]`. No `security` section.
  - **`info.description`** must state all of these (FR-006, research R5):
    - no authentication;
    - listens on 127.0.0.1 only, port from `MIMIR_PORT`, default 8080;
    - every successful lookup counts one;
    - any method other than GET gets a 405 with a `text/plain` body that clients must not
      parse;
    - any path other than `/lookup/{code}` gets a 404 with a `text/plain` body that clients
      must not parse.
  - **Operation**: path `/lookup/{code}`, operation `get`, `operationId: lookupBook`. Its
    `description` repeats the two plain-text notes.
  - **Parameter `code`**: `in: path`, `required: true`, `schema: {type: string}` with **no**
    `pattern`, `minLength` or `maxLength`. Its description is: "What the scanner typed, or an
    ISBN: digits, optionally with hyphens or spaces, at most 32 bytes, URL-encoded. The service
    alone validates it; a malformed code gets 400 invalid_code." (research R6)
  - **`components.schemas.Book`**: `type: object`, `additionalProperties: false`, and all 13
    properties listed in `required`. Properties:
    - `isbn13`, `isbn10`, `title`, `subtitle`, `publisher`, `language`: `type: string`, with
      no pattern. The description of `isbn10` says "`""` for 979 books".
    - `authors`: `type: array, items: {type: string}`, "may be empty, never null".
    - `published_date`: `type: string`, **no `format`**, "free text as Google Books gives it,
      e.g. 2008".
    - `page_count`: `type: integer, minimum: 0`, "0 when unknown".
    - `cover_url`: `type: string`, **no `format: uri`**, "`""` or an https link".
    - `lookup_count`: `type: integer, minimum: 1`.
    - `first_seen`: `type: string, format: date-time`, "UTC, RFC 3339".
    - `source`: `type: string, enum: [catalog, google_books]`, "`catalog`: answered from the
      catalog; `google_books`: just fetched".
    - No `nullable` anywhere.
  - **`components.schemas.Error`**: `type: object`, `additionalProperties: false`,
    `required: [error]`. `error` is `type: string, enum: [invalid_code, not_supported,
    not_found, temporarily_unavailable, internal_error]`, and its description gives each
    value's meaning in one line, taken from `specs/001-isbn-lookup/contracts/http-lookup.md`.
  - **Responses**: 200 → Book; 400, 404, 422, 500 and 503 → Error. Every response is
    `application/json`, with one realistic `example` each (FR-005). The 200 example is the
    Nineteen Eighty-Four book from the 001 contract. Each error example uses that status's
    code. The 404 response's description says it is the JSON `not_found` answer.
- [X] T004 Write a validity test in `services/mimir/internal/lookup/openapi_test.go`:
  - A helper `loadSpec(t)` that loads `../../openapi.yaml` with
    `openapi3.NewLoader().LoadFromFile` and fails the test on error.
  - `TestOpenAPIValid`, which calls `doc.Validate(ctx)` and requires no error.
  - `TestOpenAPIStrictSchemas`: for `Book` and `Error`, `required` holds exactly the property
    names (as sets), and `additionalProperties` is false. For `code`, the schema has no
    `Pattern`, `MinLength` or `MaxLength`.

  Run `go test ./services/mimir/internal/lookup -run TestOpenAPI -v`. It must pass.

**Checkpoint**: the description exists and is valid.

- [X] T005 [P] Cut `specs/001-isbn-lookup/contracts/http-lookup.md` down (FR-009, research R9).
  - Keep: the title, "Served on 127.0.0.1 only, no authentication", and a first line: "The
    authoritative, machine-readable contract is `services/mimir/openapi.yaml`; statuses,
    fields and error codes are defined there."
  - Keep the notes meant for people:
    - each successful call adds one to the book's lookup count;
    - what `catalog` and `google_books` mean;
    - `isbn10` is `""` for 979 books;
    - on 503, retry later;
    - other methods and paths get plain-text 405/404.
  - Remove: the JSON example and the status table.

---

## Phase 3: User Story 1 — Generate a working client (Priority: P1) 🎯 MVP

**Goal**: one command produces a typed Go client that looks up a book and handles every error
code (spec US1, SC-001).

**Independent Test**: `go generate ./services/mimir/client` exits 0 and leaves `git status` clean.
`TestGeneratedClient` passes against the real handler.

- [X] T006 [US1] Create `services/mimir/client/oapi-codegen.yaml` with:
  - `package: client`;
  - `generate: {client: true, models: true}`;
  - `output: client.gen.go`;
  - `output-options: {skip-prune: false}`.

  Create `services/mimir/client/generate.go` holding:
  - a package doc comment: "Package client is a Go client for mimir's lookup API, generated
    from services/mimir/openapi.yaml. Regenerate with `go generate ./services/mimir/client`.";
  - `package client`;
  - `//go:generate oapi-codegen -config oapi-codegen.yaml ../openapi.yaml`.
- [X] T007 [US1] Run `go generate ./services/mimir/client` to create
  `services/mimir/client/client.gen.go`. Then run `go get github.com/oapi-codegen/runtime@v1.10.0`
  and `go mod tidy`, and check that `go build ./...` passes.
  - The generated code must expose `NewClientWithResponses`, `LookupBookWithResponse`, a `Book`
    type whose fields are not pointers (they are all required), `BookSource` constants, and
    `ErrorError` constants.
  - Commit `client.gen.go`.
- [X] T008 [US1] Run `golangci-lint run ./services/mimir/client/...`. If the generated file trips a
  linter, exclude `client.gen.go` by path in `.golangci.yml` (`exclusions.generated: lax`, or a
  path rule). Don't edit the generated code.
  - 2026-12-13: `golangci-lint run ./services/mimir/client/...` reports 0 issues; no exclusion needed.
- [X] T009 [US1] Add `TestGeneratedClient` to `services/mimir/internal/lookup/openapi_test.go`.
  - **Setup**: start `httptest.NewServer` over `newTestMux` (the existing helper in
    `handler_test.go`), with the fake catalog and fake fetcher. Create
    `client.NewClientWithResponses(srv.URL)`.
  - **Book subtest**: look up `9780141036144` with the fetcher returning a known book. Assert
    `StatusCode() == 200`, a non-nil `JSON200`, `JSON200.Title`, `JSON200.Authors`,
    `JSON200.LookupCount == 1` and `JSON200.Source == client.GoogleBooks`. Look it up again and
    assert `Source == client.Catalog` and `LookupCount == 2`.
  - **Error subtests**: for each error, assert the typed body's `Error` field. Assert each
    status-specific field (`JSON400` …) only if the generator emits it; otherwise decode
    `Body` into `client.Error`.
    - `123` → 400, `invalid_code`;
    - a UPC code (`036000291452`) → 422, `not_supported`;
    - the fetcher returning not-found → 404, `not_found`;
    - the fetcher returning unavailable → 503, `temporarily_unavailable`;
    - the fetcher returning rejected → 500, `internal_error`.

  Run with `-race`.
- [X] T010 [P] [US1] Update `CLAUDE.md`. In the Layout section's mimir bullet, add: "API
  described in `services/mimir/openapi.yaml` (OpenAPI 3.0.3, the source of truth); Go client in
  `services/mimir/client`, regenerated with `go generate ./services/mimir/client`." In the Dev
  environment bullets, mention that `openapi_test.go` validates the description and compares it
  with the handler.
- [X] T011 [US1] Live check (quickstart §2): run mimir with the real key (`go run
  ./services/mimir`, with the key from `.envrc.local`, never printed). Use a throwaway program in
  the scratchpad, inside the module (e.g. `go run` of a file under a temporary directory in the
  worktree, removed afterwards). Through the generated client:
  - `9780141036144` → typed title;
  - `123` → `invalid_code`;
  - `9790999999997` → `not_found`.
  - 2026-12-13, real key, port 8091, generated client: `9780141036144` → 200 "Nineteen Eighty Four", George Orwell, count 1 `google_books`, then count 2 `catalog`; `123` → 400 `invalid_code`; `9790999999997` → 404 `not_found`; `036000291452` → 422 `not_supported`. Log: 5 lookup lines, key 0 times.

  Record the results in the PR.

**Checkpoint**: US1 is complete. A client exists, is tested against the real handler, and is
documented.

---

## Phase 4: User Story 2 — The description never drifts (Priority: P2)

**Goal**: any mismatch between the service, the description and the generated client blocks the
merge (spec US2, FR-007, FR-008, SC-003, SC-004).

**Independent Test**: each drill in quickstart §3 makes `scripts/check go-test` or
`scripts/check openapi-client` fail and name the problem. Reverted, everything passes.

- [X] T012 [US2] Add `TestHandlerMatchesOpenAPI` to
  `services/mimir/internal/lookup/openapi_test.go`.
  - **Routing**: build `route := &routers.Route{Spec: doc, Path: "/lookup/{code}", PathItem: …,
    Method: "GET", Operation: …}` from `doc.Paths.Find("/lookup/{code}")`, with no router
    package.
  - **Cases**, a table over `newTestMux` with fakes:
    - catalog hit (200, source `catalog`);
    - fetched (200, `google_books`);
    - `invalid_code` (400);
    - `not_supported` (422);
    - `not_found` (404);
    - `temporarily_unavailable` (503);
    - `internal_error` (500).
  - **Each case**: record the response with `httptest.NewRecorder`. Call
    `openapi3filter.ValidateResponse` with `Options{IncludeResponseStatus: true,
    MultiError: true}` and the recorded status, header and body. Fail with the validator's
    message, which names the field.
- [X] T013 [US2] Add `TestOpenAPICoverage` to the same file, the reverse direction (research R4
  step 3).
  - Collect the set of statuses declared on the `lookupBook` responses, the `Error.error`
    enum, and the `Book.source` enum.
  - Assert that each one is produced by at least one case of `TestHandlerMatchesOpenAPI`.
    Share the case table: declare it at package level.
  - Assert that no case produces a status, error code or source the description lacks.
  - On failure, name the missing or extra value.
- [X] T014 [US2] Add `TestPlainTextAnswers` to the same file (research R5).
  - `POST /lookup/9780141036144` → 405, `Content-Type` starting with `text/plain`, and an
    `Allow` header present.
  - `HEAD` → 405.
  - `GET /nope` → 404 with `text/plain`.
  - Assert that `info.description` contains "405" and "text/plain", so the words stay in the
    description.
- [X] T015 [US2] Add the `openapi-client` gate to `scripts/check`.
  - Append `openapi-client` to `GATES`, after `go-test`.
  - Add a function `openapi_client` that works like `nix_fmt`:
    - `before=$(git status --porcelain services/mimir/client | cksum; git diff services/mimir/client | cksum)`;
    - `go generate ./services/mimir/client || return 1`;
    - compare after;
    - on a change, print `git diff services/mimir/client` and "the generated client is out of
      date; run 'go generate ./services/mimir/client' and commit", then return 1.
  - Add the case `openapi-client) openapi_client ;;` to `gate_cmd`.
  - Treat it as a Go gate (not applicable without `go.mod`) by adding it to the `go-* |
    golangci-lint | govulncheck` pattern in `run_gate`.
  - Run shellcheck. Update the gate list in
    `specs/002-github-ci/contracts/check-command.md` and in CLAUDE.md's gate list.
- [X] T016 [US2] Add a step to `.github/workflows/ci.yml`: `name: openapi-client`, with the same
  `if: ${{ !cancelled() && steps.setup.outcome == 'success' }}` as the other gates, running
  `nix develop .#ci -c scripts/check openapi-client`. Place it after the `go-test` step. Check
  it with actionlint.
- [X] T017 [US2] Run `nix develop .#ci -c scripts/check` from a clean tree: every gate,
  `openapi-client` included, reports `passed`.
  - 2026-12-13: all 8 gates passed from a clean tree on `openapi/3-drift`.
- [X] T018 [US2] Mismatch drills (quickstart §3; SC-004). Do each on a throwaway local branch
  from this layer, run the named gate, record the failure message, and delete the branch:
  - (a) rename `title` to `name` in `bookJSON` → `go-test` fails, naming `title`/`name`;
  - (b) add a property `rating` to `Book` in openapi.yaml only (and to `required`) → `go-test`
    fails;
  - (c) remove `not_supported` from the enum → `go-test` fails;
  - (d) change 422 to 400 for `ErrNotSupported` in `outcome()` → `go-test` fails (coverage,
    and an unexpected value);
  - (e) make the YAML invalid OpenAPI (`type: strin`) → `go-test` fails in
    `TestOpenAPIValid`;
  - (f) edit an example in openapi.yaml without regenerating → `openapi-client` fails with the
    diff.
  - 2026-12-13, all six caught (applied in the worktree, gate run, reverted):
    (a) `go-test` failed: `property "title" is missing`, `property "name" is unsupported`.
    (b) `go-test` failed: `property "rating" is missing` in the answer, and the 200 example
    no longer valid.
    (c) `go-test` failed: `not_supported` not one of the allowed values, and the service
    produces an undeclared error code.
    (d) `go-test` failed: `status "422" is in openapi.yaml but the service never produces it`.
    (e) `go-test` failed in `TestOpenAPIValid`: `unsupported 'type' value "strin"`.
    (f) Editing a response description passed `openapi-client`, correctly: oapi-codegen doesn't
    emit response descriptions. Editing a field description (`isbn13`) failed it with the
    client diff and the "out of date" message.
- [X] T019 [US2] Push one of the drills, (a) or (b), as a throwaway pull request based on
  `openapi/3-drift` to show that CI blocks it. Close it and delete its branch afterwards.
  - 2026-12-13: throwaway PR #101 (drill b, based on `openapi/3-drift`), CI run 49144557057 failed: `go-test` (`property "rating" is missing`) and `openapi-client` failed, the other 6 gates passed. Closed, branch deleted.
- [X] T020 [US2] Mark these tasks done in `specs/004-openapi-contract/tasks.md` as each passes.

**Checkpoint**: US2 is complete. The description, the handler and the client are kept in step by
required gates.

---

## Phase 5: Polish and records

- [X] T021 [P] Second-language check (SC-002, research R8): `nix shell --inputs-from .
  nixpkgs#openapi-generator-cli -c openapi-generator-cli generate -i services/mimir/openapi.yaml
  -g typescript-fetch -o "$(mktemp -d)"`. It must exit 0 with no `ERROR` lines. Record the
  version and the result in the PR.
  - 2026-12-13: openapi-generator-cli 7.22.0 (nixpkgs from `flake.lock`), `typescript-fetch`: exit 0, 0 `ERROR` lines; generated `apis/DefaultApi.ts`, `models/Book.ts`, `models/ModelError.ts`.
- [X] T022 [P] CI cost (SC-005): from the run page of a layer-3 PR, compare the `openapi-client`
  step plus the `go-test` duration with trunk run 49136414043's `go-test`. The difference must be
  ≤ 60 s. Record it in tasks.md.
  - 2026-12-13: run 49144531940 on #98: `go-test` 11 s and `openapi-client` under 1 s, the whole job 1 min 19 s. Trunk run 49136414043: `go-test` 34 s, job 1 min 58 s, but that run had a cold Go cache, so the two are not directly comparable. The new test and gate take a few seconds at most, well under 60 s.
- [X] T023 Check that the service's behaviour is unchanged (FR-011): `git diff trunk --
  services/mimir/internal services/mimir/main.go` shows only `openapi_test.go` added. The
  existing handler tests pass unchanged.
  - 2026-12-13: `git diff --stat trunk -- services/mimir/internal services/mimir/main.go` shows only `openapi_test.go` (+315); every existing mimir test passes unchanged.
- [X] T024 Conformance (constitution III): fill the table in the layer-4 PR, covering:
  - US1 scenarios 1–4 and US2 scenarios 1–4;
  - every edge case;
  - FR-001 to FR-011;
  - SC-001 to SC-005.
  - Conformance table in PR #99.

  Give each item its evidence: a test name, a drill letter, a run number, or the live check.
- [X] T025 Record results in `specs/004-openapi-contract/tasks.md` and `quickstart.md`
  (drills, live check, TypeScript check, timing) on `openapi/4-records`.
  - Recorded here, in quickstart.md and in the PR descriptions (#96–#99).

---

## Dependencies & Execution Order

- **Setup (T001, T002)**: no dependencies. T001 and T002 are parallel.
- **Foundational (T003–T005)**: T003 needs nothing. T004 needs T002 and T003. T005 is
  independent ([P]).
- **US1 (T006–T011)**: needs T001, T003 and T004. T006 → T007 → T008 → T009. T010 is parallel
  with T009. T011 comes after T009.
- **US2 (T012–T020)**: needs T004 (the test file and `loadSpec`) and, for T015–T019, US1's client
  (the gate regenerates it). T012 → T013 (shared case table) → T014. Then T015 → T016 → T017 →
  T018 → T019.
- **Polish (T021–T025)**: after US2. T021 and T022 are parallel. T024 and T025 come last.

### Story independence

US1 can ship alone: the description plus a tested client. US2 builds on US1, since the
`openapi-client` gate needs a client to regenerate. Its handler-conformance tests (T012–T014) do
not need the client, and could move to layer 2 if layer 3 slips.

## Parallel Examples

```text
Setup:        T001 (flake.nix)        ‖ T002 (go.mod)
Foundational: T003 (openapi.yaml) → T004 (openapi_test.go)   ‖ T005 (001 contract)
US1:          T009 (openapi_test.go)  ‖ T010 (CLAUDE.md)
Polish:       T021 (TypeScript check) ‖ T022 (CI timing)
```

## Implementation Strategy

- **MVP**: layers 1–2 (Setup, Foundational and US1). You can build clients from a valid,
  tested description.
- **Then**: layer 3 (US2) makes the description permanently trustworthy.
- **Then**: layer 4 records the evidence and the conformance table.
- Each layer passes `scripts/check` on its own before the next is stacked.
