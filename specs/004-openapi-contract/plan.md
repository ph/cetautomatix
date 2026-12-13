# Implementation Plan: Machine-Readable Description of the Lookup API

**Branch**: `worktree-004-openapi` | **Date**: 2026-12-13 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/004-openapi-contract/spec.md`

## Summary

Write `services/mimir/openapi.yaml`, an OpenAPI 3.0.3 description of `GET /lookup/{code}`, by
hand. Generate a typed Go client from it into the public package `services/mimir/client` with
`oapi-codegen`, run through `go generate`.

One Go test keeps the description honest. It validates the document with kin-openapi, runs the
real lookup handler (with test stand-ins for the catalog and Google Books) for every outcome,
and checks each answer against the description. It also checks that every status and enum value
in the description is actually produced, and exercises the generated client.

A new `openapi-client` gate fails when the committed client no longer matches what the generator
produces. The prose contract from feature 001 shrinks to a pointer. The service's behaviour does
not change.

## Technical Context

**Language/Version**: Go 1.27 toolchain (`go_1_27` from the flake); module `go 1.26.0`.

**Primary Dependencies**:
- `github.com/getkin/kin-openapi` v0.154: tests only, for validation and response checking.
- `github.com/oapi-codegen/runtime` v1.10: needed by the generated client.
- `oapi-codegen` 2.5.1, a tool from stable nixpkgs.

Research R2 and R4 explain each choice.

**Storage**: none.

**Testing**: `go test` (`services/mimir/internal/lookup/openapi_test.go`), plus the
`openapi-client` gate.

**Target Platform**: the owner's Linux machine (local service); CI on `ubuntu-24.04`.

**Project Type**: an API description and a generated client library for an existing web service.

**Performance Goals**: the new gates add ≤ 60 s to CI (SC-005); expected under 5 s.

**Constraints**:
- No network and no Google Books key in the checks.
- No change to the service's behaviour (FR-011).
- The code parameter has no client-side constraints (R6).

**Scale/Scope**: one path, one operation, two schemas, six declared responses.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Check | Status |
|---|---|---|
| I. Monorepo, one module | Everything stays in the root module. The description goes in `services/mimir/`, and the client is the service's public package `services/mimir/client` (R3), which is how tools reach a service. | Pass |
| II. OpenTofu | No cloud resources. | N/A |
| III. Spec-first | Spec approved 2026-12-13 after an independent review. The conformance table goes in the PR. | Pass |
| IV. Simplicity, stdlib first | Two Go dependencies, justified because the standard library can't parse OpenAPI or validate JSON schemas (R4), and the generated code needs its runtime (R2). One gate is added. No server generation, no served endpoint. | Pass (justified) |
| V. Observability | No logging change. | N/A |
| Dev environment | `oapi-codegen` added to `gateTools` from stable nixpkgs. The one-off TypeScript check uses `nix shell --inputs-from .` (R8). | Pass |
| Quality gates | All existing gates, plus `openapi-client`. The generated client is built, vetted, linted and scanned like other code. | Pass |
| Stacked PRs, worktree | Done in worktree `004-openapi`, as a stack of 3 layers (below). | Pass |

Re-check after Phase 1: unchanged, all pass.

## Project Structure

### Documentation (this feature)

```text
specs/004-openapi-contract/
├── spec.md
├── plan.md              # this file
├── research.md          # R1–R9
├── data-model.md        # schemas and status table
├── contracts/
│   └── openapi-description.md   # required shape of openapi.yaml, and the new gate
├── quickstart.md        # validation and mismatch scenarios
├── checklists/requirements.md
└── tasks.md             # from /speckit-tasks
```

### Source Code (repository root)

```text
services/mimir/
├── openapi.yaml                       # NEW: the description (source of truth)
├── client/                            # NEW: public, generated
│   ├── generate.go                    # //go:generate oapi-codegen -config oapi-codegen.yaml ../openapi.yaml
│   ├── oapi-codegen.yaml              # package client; generate client + models
│   └── client.gen.go                  # generated, committed
└── internal/lookup/
    └── openapi_test.go                # NEW: validity, answer conformance, reverse coverage, generated client
flake.nix                              # oapi-codegen in gateTools
scripts/check                          # new gate openapi-client
.github/workflows/ci.yml               # new step for the gate
.golangci.yml                          # exclude client.gen.go from linters if generated code trips them
specs/001-isbn-lookup/contracts/http-lookup.md   # cut down to a pointer + notes (R9)
CLAUDE.md                              # where the description lives, how to validate and generate
```

**Structure Decision**: everything is part of the existing `services/mimir` service. Nothing goes
in root `internal/` or `cmd/`.

### Stack layers

1. **`openapi/1-description`**: `openapi.yaml`, `openapi_test.go` (validity, answer conformance,
   reverse coverage), the kin-openapi dependency, and the prose contract cut down.
2. **`openapi/2-client`**: `oapi-codegen` in the flake, `services/mimir/client` generated, the
   generated-client part of the test, the `openapi-client` gate in `scripts/check` and CI, and
   CLAUDE.md.
3. **`openapi/3-records`**: quickstart results (the mismatch drills, the TypeScript check, CI
   timing) and the task marks.

## Complexity Tracking

No violations. The two dependencies are recorded under Principle IV above.
