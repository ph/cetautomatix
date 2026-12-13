# Feature Specification: Continuous Integration on GitHub

**Feature Branch**: `002-github-ci`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13: ran `/speckit-plan` in answer to the approval request)

**Input**: User description: "Add github ci to this project"

## User Scenarios & Testing *(mandatory)*

The project's constitution lists quality gates that every pull request must pass before it
merges into `trunk`. Today they are only run by hand. This feature makes GitHub run them
automatically, show the result on every pull request, and refuse to merge into `trunk` until they
pass.

The gates covered are the ones that apply to what the repository contains: the Go gates (build,
vet, tests, lint, vulnerability scan) and the Nix gates (formatting, lint). The OpenTofu gates
are added by the first feature that creates `infra/` (see Assumptions).

### User Story 1 - Every pull request is checked against the quality gates (Priority: P1)

A contributor (the owner or an agent) opens a pull request, or pushes new commits to one. Without
doing anything else, they see on the pull request whether the change passes every quality gate.
When a gate fails, the result names that gate and links to its output, so the contributor can fix
the problem without guessing. GitHub refuses to merge the pull request into `trunk` until every
gate has passed.

**Why this priority**: this is the point of the feature. The gates exist on paper; this makes
them happen every time, for everyone, without relying on memory.

**Independent Test**: open a pull request that changes only a comment and see every gate pass;
open one with a deliberate lint error and see the lint gate fail and the merge button blocked.

**Acceptance Scenarios**:

1. **Given** a pull request into `trunk` whose code passes every gate, **When** it is opened,
   **Then** the pull request shows each gate as passed and can be merged.
2. **Given** a pull request containing a Go lint error, **When** it is opened, **Then** the lint
   gate is shown as failed, with a link to output naming the file and line, and merging into
   `trunk` is blocked.
3. **Given** a pull request containing a failing Go test, **When** it is opened, **Then** the test
   gate fails and its output names the failing test.
4. **Given** a pull request whose Nix files are not formatted, **When** it is opened, **Then** the
   Nix formatting gate fails.
5. **Given** a failed pull request, **When** the contributor pushes a fix, **Then** the gates run
   again on the new commit and the pull request shows the new result.

---

### User Story 2 - Stacked pull requests are checked too (Priority: P2)

The project works in stacks: each pull request in a stack is based on the branch below it, not on
`trunk`. Every pull request in a stack is checked, whatever its base branch. When a stack is
rebased and every branch is pushed at once, only the newest commit of each pull request is worth
checking, so older runs still going for the same pull request stop instead of using up time.

**Why this priority**: without it, all but the bottom pull request of a stack would go unchecked,
and that is most of the project's pull requests. It comes after P1 because it widens P1 rather
than standing alone.

**Independent Test**: push a two-layer stack and see both pull requests checked; push the top
layer twice in quick succession and see the run for the first push stop.

**Acceptance Scenarios**:

1. **Given** a pull request whose base branch is another feature branch, **When** it is opened or
   updated, **Then** it is checked exactly like a pull request into `trunk`.
2. **Given** a run in progress for a pull request, **When** a newer commit is pushed to the same
   pull request, **Then** the older run stops and the newer one is the result shown.
3. **Given** the lower layer of a stack has merged, **When** the upper pull request's base changes
   to `trunk`, **Then** the upper pull request is checked again against its new base.

---

### User Story 3 - `trunk` stays healthy after merges and over time (Priority: P3)

After every merge, `trunk` itself is checked, so a problem that only appears when changes combine
is caught at once. Once a week, `trunk` is also scanned for newly published vulnerabilities,
because a vulnerability can be disclosed without any change to the code. A failure on `trunk` is
visible on the repository and reaches the owner through GitHub's usual notifications.

**Why this priority**: pull request checks (P1) catch most problems. This catches the rest:
changes that pass separately but break together, and vulnerabilities that appear over time.

**Independent Test**: merge a pull request and see `trunk` checked; start the weekly scan by hand
and see it run against `trunk`.

**Acceptance Scenarios**:

1. **Given** a pull request has merged, **When** `trunk` is updated, **Then** all gates run on the
   new `trunk` commit, and that run finishes even if another merge follows quickly.
2. **Given** a vulnerability is newly published for code that `trunk` reaches, **When** the weekly
   scan runs, **Then** the scan fails and names the vulnerability.
3. **Given** the owner wants a scan now, **When** they start it by hand, **Then** it runs the same
   way as the weekly one.

### Edge Cases

- **Gates whose files don't exist yet**: `trunk` has no Go code today. A gate whose files are
  absent finishes as passed with the visible message "not applicable: no Go code found". It is
  never shown as a skipped job, because GitHub counts a skipped job as a pass without saying why.
  It starts running as soon as the files appear, without changing the CI setup.
- **A change that only touches documentation or specs**: every gate still runs, so every pull
  request reports the same set of results and the merge requirement is never left waiting.
- **Pull requests with merge conflicts**: GitHub runs no pull request checks on them; they show no
  result until they are rebased. This is GitHub's behavior and stays as is.
- **Pull requests from forks**: the repository is private and all work happens on branches in
  it, so pull requests from forks are not run.
- **Draft pull requests**: checked like any other, since `gh stack submit` opens drafts.
- **Tool setup failure** (for example a download outage): setup is reported as its own step,
  separate from the gates, so a setup failure is not mistaken for a code failure. The run can be
  re-run by hand.
- **Tests that need outside services**: no gate may depend on a live outside service such as
  Google Books, or on any key. The automated tests already use fakes for that.
- **A gate that hangs**: every run has a time limit and fails when it runs out.

## Requirements *(mandatory)*

### Functional Requirements

**When CI runs**

- **FR-001**: CI MUST run when a pull request is opened, reopened, receives new commits, or has
  its base branch changed, whatever the base branch, including draft pull requests.
- **FR-002**: CI MUST run on every new commit on `trunk`, and every such run MUST finish.
- **FR-003**: When a newer commit is pushed to the same pull request, an older run for that pull
  request still in progress MUST stop.
- **FR-004**: CI MUST scan `trunk` for known vulnerabilities once a week, and MUST let the owner
  start that scan by hand. With no Go code, the scan reports not applicable.

**What CI checks**

- **FR-005**: When the repository contains Go code, CI MUST run the constitution's Go gates:
  build, vet, tests, lint, and the vulnerability scan with no findings. Tests MUST run with the
  race detector, which is stricter than the constitution's `go test ./...` and is needed by the
  concurrency tests.
- **FR-006**: CI MUST run the constitution's Nix gates: `nix fmt` leaves the tree unchanged, and
  `statix check` passes. `deadnix` is not a gate.
- **FR-007**: A gate whose files are absent MUST finish as passed with a visible "not applicable"
  message naming what was not found. It MUST NOT appear as a skipped job.

**How results are reported and enforced**

- **FR-008**: Each gate MUST be reported separately on the pull request, under a name that says
  which gate it is, with a link to its output. Tool setup MUST be reported separately from the
  gates.
- **FR-009**: One summary check with a stable name MUST pass only when every gate has passed or
  reported not applicable. A cancelled, skipped or failed gate MUST make it fail.
- **FR-010**: GitHub MUST block merging a pull request into `trunk` until the summary check
  passes (owner decision, 2026-12-13). This is a repository setting, changed only with the
  owner's go-ahead.
- **FR-011**: Every run MUST have a time limit, set in the plan and no more than 30 minutes, after
  which it fails.

**Same result locally and in CI**

- **FR-012**: Every gate tool MUST come from the repository's Nix flake at the revision pinned in
  `flake.lock`. No gate may use a tool from the runner image or from a setup action.
- **FR-013**: CI MUST run the gates through the same single documented command a contributor
  runs locally, and the project documentation MUST describe it.
- **FR-014**: CI MUST NOT need the dev shell's interactive-only tools (for example the Claude
  Code CLI or the Google Cloud CLI).

**Security** (the repository is private, but these limit what a compromised tool or action can
do, and keep CI safe if the repository is made public again)

- **FR-015**: CI MUST NOT need any secret.
- **FR-016**: The access granted to CI runs MUST default to read-only, with any wider permission
  granted explicitly in the workflow that needs it.
- **FR-017**: CI MUST NOT run code from a pull request in a context that has write access or
  secrets (for example GitHub's `pull_request_target` trigger, or `workflow_run` acting on pull
  request code).
- **FR-018**: Third-party actions MUST be kept to a minimum and pinned to a full commit SHA.
- **FR-019**: CI MUST NOT run for pull requests from forks.
- **FR-020**: Nothing a pull request run writes, such as a cache, may be used by a `trunk` run.

### Key Entities

- **Quality gate**: one check from the constitution, such as "Go tests" or "Nix formatting". It
  has a name, the files it applies to, and a result: passed, failed, or not applicable.
- **Run**: one execution of all gates for one commit, belonging to a pull request or to `trunk`.
  A pull request's run is superseded by a newer run for the same pull request.
- **Summary check**: the single result that `trunk`'s merge rule looks at, derived from every
  gate's result.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of pull requests opened after this feature merges show gate results, whatever
  their base branch, except pull requests with merge conflicts.
- **SC-002**: With the tool cache warm, a contributor sees every gate's result within 10 minutes
  of pushing (median of 5 runs). With a cold cache, within 20 minutes.
- **SC-003**: Each gate has one documented broken case that makes it fail, checked once at
  acceptance, and a clean pull request passes every gate.
- **SC-004**: A contributor can tell which gate failed, and where, from the pull request page in
  one click.
- **SC-005**: A pull request whose summary check fails cannot be merged into `trunk`.
- **SC-006**: A vulnerability that `trunk`'s code reaches is reported within 7 days of its
  publication in the Go vulnerability database, without any code change.
- **SC-007**: With the tool cache warm, one pull request run uses at most 10 billed runner
  minutes, so the account's monthly Actions allowance is not used up by routine work.

## Assumptions

- **Scope**: this feature checks code. It does not deploy anything, build or publish container
  images, or run the live Google Books test (which needs the owner's key). Deployment comes with
  the first service that runs in the cloud.
- **OpenTofu gates**: there is no `infra/` yet, so they are left out (constitution IV: build only
  what is needed). The first feature that creates `infra/` adds them, with the rule that
  validation needs no cloud credentials.
- **Spec-first conformance** (constitution Principle III) is a judgment made by a reviewer and
  recorded in the pull request; CI does not try to automate it.
- **GitHub Actions** is enabled. The repository is private (since 2026-12-13), so runs use the
  account's monthly allowance of Actions minutes; minutes beyond it are billed. Cancelling
  superseded runs (FR-003) and the tool cache keep usage down (SC-007).
- **Plan supports branch protection**: on a private repository GitHub offers branch protection
  only on paid plans. `trunk` answers "not protected" rather than "upgrade required", which
  suggests the plan allows it; the plan step confirms this before relying on FR-010.
- **Branch protection**: `trunk` has none today. FR-010 adds it, limited to requiring the summary
  check.
- **Notifications**: failures reach the owner through GitHub's standard notifications; no other
  alert channel is in scope.
- **Mimir**: the Go code arrives with the mimir stack, which is not yet on `trunk`. CI must work
  both before it lands (Go gates not applicable) and after (Go gates run).
