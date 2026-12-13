# Feature Specification: Machine-Readable Description of the Lookup API

**Feature Branch**: `worktree-004-openapi`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13)

**Input**: User description: "I want to add openapi to describe how the api work so I can build
client for it"

## User Scenarios & Testing *(mandatory)*

The user is the owner, writing programs that call the book lookup service (mimir, feature 001):
the terminal scanning tool (feature 003) now, and possibly others later, in Go or another
language. Today the API is described only in prose
(`specs/001-isbn-lookup/contracts/http-lookup.md`), so every client author has to read it and
hand-write the request, the answer types and the error handling. This feature adds a
description of the API in the OpenAPI format, which standard tools read to generate client code,
check answers, and show documentation.

### User Story 1 - Generate a working client from the description (Priority: P1)

The owner runs one documented command from the dev shell and gets Go client code that can look
up a book and handle every documented answer, without reading the prose contract.

**Why this priority**: building clients is the reason the owner asked for this feature.

**Independent Test**: run the documented command. It produces a Go client with no errors and no
hand edits. Used against a running service, the client looks up a known book and gets typed
details back, and gets a typed error code back for an invalid barcode.

**Acceptance Scenarios**:

1. **Given** the description, **When** it is checked with an OpenAPI validator, **Then** it is
   reported as valid, with no errors.
2. **Given** the description, **When** the documented command generates a Go client, **Then** the
   generator reports no errors, and the client has one operation for looking up a code, a type
   for the book with every field the service returns, and a type for the error answer.
3. **Given** a generated client and a running service, **When** it looks up a known book, **Then**
   it receives the book's details as typed fields, with no manual parsing.
4. **Given** a generated client, **When** it looks up an invalid code, a non-book barcode, or an
   unknown ISBN, **Then** the request reaches the service and the client can tell these cases
   apart by the documented error code.

---

### User Story 2 - The description never drifts from what the service does (Priority: P2)

Every change is checked against the description automatically. If the service's answers stop
matching the description, or the description stops matching the service, or generating a client
from it fails, the change cannot merge until one of them is fixed.

**Why this priority**: a description that silently goes stale is worse than none, because
generated clients would break at run time. This protects User Story 1 over time.

**Independent Test**: on a throwaway change, rename a field in the service's answer without
touching the description. The checks fail and name the mismatch. Then, separately, add a field
only to the description. The checks fail again. Revert both, and they pass.

**Acceptance Scenarios**:

1. **Given** the current service and description, **When** the checks run, **Then** every
   documented outcome (a book answered from the catalog, a book just fetched, and each error)
   is produced by the service code and matches the description exactly.
2. **Given** a change that adds, removes, renames or retypes a field in an answer without updating
   the description, **When** the checks run, **Then** they fail and name the field.
3. **Given** a change that adds, removes or renames a field, a status or an error code in the
   description without the service changing to match, **When** the checks run, **Then** they
   fail.
4. **Given** the description is no longer valid OpenAPI, or the Go client can no longer be
   generated from it, **When** the checks run, **Then** they fail.

---

### Edge Cases

- **Code validation stays on the server**: the description explains in words what a code may
  look like (digits with optional hyphens or spaces, at most 32 bytes), but sets no machine
  constraint on it. Generated clients therefore send any code, and the service alone answers
  `invalid_code`, so client and service can never disagree about what is valid.
- **Fields that may be empty**: every field the service always sends, even empty (`""`, `[]`,
  `0`), is documented as always present and never null, so generated types don't treat them as
  optional.
- **Plain-text answers**: a 405 (any method other than GET, on any path) and a 404 for any path
  other than `/lookup/{code}` come with a short plain-text body that clients must not parse. On
  `/lookup/{code}`, a 404 is always the JSON `not_found` answer.
- **Future error codes**: the description lists today's error codes. Adding one later is a change
  to both the service and the description, caught by User Story 2's checks.
- **Server address**: the description names the default local address; clients can be pointed at
  the port the service was started on.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The repository MUST contain one OpenAPI description of the lookup service's HTTP API,
  at a documented location.
- **FR-002**: The description MUST cover the lookup operation completely:
  - the code parameter, with the accepted shape stated in words only (no pattern or length limit
    that a client would enforce);
  - every status the service can return (200, 400, 404, 405, 422, 500, 503) with its content
    type and body, including the plain-text 405 and the plain-text 404 for other paths;
  - the book answer, with each field's type: `isbn13`, `isbn10`, `title`, `subtitle`,
    `publisher`, `language` and `cover_url` as text, which may be empty (no URL or pattern
    constraint, since they can be `""`); `published_date` as free text such as `2008`, not a
    date; `authors` as a list of text, which may be empty; `page_count` and `lookup_count` as
    whole numbers; `first_seen` as a UTC timestamp; `source` as one of `catalog` or
    `google_books`. No field is ever null.
- **FR-003**: The error answer MUST be described as a single type whose error code is limited to
  `invalid_code`, `not_supported`, `not_found`, `temporarily_unavailable` and `internal_error`,
  each with a one-line meaning.
- **FR-004**: In every JSON answer, every field MUST be listed as always present, and no
  undocumented field may be allowed, so that a field present in only one of service and
  description is a mismatch.
- **FR-005**: The description MUST include one realistic example for the book answer and for each
  error answer.
- **FR-006**: The description MUST state that the service needs no authentication, listens only
  on the local machine at `http://127.0.0.1:8080` by default, and that the port is chosen with
  `MIMIR_PORT`.
- **FR-007**: Automated checks MUST:
  - validate the description as OpenAPI;
  - run the real service code (with Google Books replaced by a stand-in) for every documented
    outcome and compare each answer's status, content type and body with the description;
  - generate the Go client from the description.
  They MUST fail on any mismatch or error, and MUST NOT need network access or the Google Books
  key.
- **FR-008**: The checks of FR-007 MUST be added to the existing quality gates run by
  `scripts/check` and CI, so a failure blocks merging into `trunk`.
- **FR-009**: The prose contract (`specs/001-isbn-lookup/contracts/http-lookup.md`) MUST be cut
  down to a pointer to the OpenAPI description plus the notes meant for people, so the
  description is the single source of truth for statuses, fields and error codes.
- **FR-010**: The project's developer guidance MUST say where the description lives, how to
  validate it, and give the one command that generates a Go client from it.
- **FR-011**: The lookup service's behaviour (paths, statuses, fields, error codes, counting) MUST
  NOT change.

### Key Entities

- **API description**: the single OpenAPI document; describes the operation, parameter, answer
  types, error codes and examples.
- **Book answer**: the 200 body: ISBN-13, ISBN-10, title, subtitle, authors, publisher, published
  date, page count, language, cover link, lookup count, first seen, and source (`catalog` or
  `google_books`).
- **Error answer**: the body of 400, 404 (on `/lookup/{code}`), 422, 500 and 503: one error code
  from a fixed list.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: One documented command from the dev shell produces a Go client that, with no hand
  edits to the description or the generated code, looks up a book and receives each documented
  error code from the running service.
- **SC-002**: A client for one other language (for example TypeScript or Python) can be generated
  from the description with zero generator errors; checked once by hand during this feature, not
  as a gate.
- **SC-003**: 100% of the outcomes in the API (each status, and both values of `source`) are
  covered by the automatic checks.
- **SC-004**: Each of these deliberate mismatches is caught on a pull request before merge: a field
  renamed in the service; a field added only to the description; an error code removed from the
  description; a status changed in the service.
- **SC-005**: The new gates add at most 60 seconds to the CI run, as shown in CI's results table.

## Assumptions

- Only the existing lookup API is described; no lookup behaviour or endpoint is added. Serving the
  description from the running service is out of scope (the repository file is enough to build
  clients).
- The description is written by hand and kept honest by the checks (User Story 2). Which OpenAPI
  version (3.0 or 3.1), which validator and which Go generator to use are planning decisions,
  chosen for good Go generator support; the tools come from the Nix dev shell.
- Generating and publishing client libraries is out of scope; the owner builds clients
  themselves. The generated Go client is produced only to prove the description works. Feature
  003 (`mimir-cli`) may later use it, but this spec does not require it.
- The description is versioned with the repository; no separate API version scheme is
  introduced.
- No hosted documentation site; standard tools can render the description locally.
