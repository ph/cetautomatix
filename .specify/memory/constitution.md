# cetautomatix Constitution

## Core Principles

### I. Monorepo, One Go Module

- The repository is a monorepo with exactly one Go module, whose `go.mod` is at the repo root.
- Each deployable service MUST live in `services/<name>/`, and its private packages MUST be under
  `services/<name>/internal/`.
- Code shared by two or more services MUST live in the root `internal/`. Code MUST NOT move
  there until a second service actually needs it.
- Services MUST NOT import another service's `internal/` packages.
- A command-line tool, one a person runs rather than one that is deployed, MUST live in
  `cmd/<name>/`, and its private packages MUST be under `cmd/<name>/internal/`. Tools and
  services MUST NOT import each other's `internal/` packages; a tool talks to a service through
  the service's public interface.

Rationale: a single module keeps dependency versions consistent. A fixed layout makes every
service easy to find, and code is shared only when it is really needed.

### II. Infrastructure as Code (OpenTofu)

- Every Google Cloud resource the project depends on MUST be declared with OpenTofu in the
  top-level `infra/` directory. Resources created by hand in the console are not allowed, except
  bootstrap prerequisites such as the state bucket, which MUST be documented.
- Secret values MUST NOT appear in OpenTofu config or state. OpenTofu declares the Secret
  Manager containers, and the values are added out of band.
- Project IDs, billing accounts and other environment identifiers MUST be passed as variables
  or flags. They MUST NOT be committed in `.envrc` or other dotfiles.
- IAM grants MUST be scoped to the narrowest resource that works, preferring a single resource
  over the whole project.

Rationale: changes to infrastructure can then be reviewed and reproduced, and secrets and
account identifiers stay out of git.

### III. Spec-First, Approved Before Code (NON-NEGOTIABLE)

- Every feature MUST go through Spec Kit: `/speckit-specify` produces the spec, then
  `/speckit-plan` and `/speckit-tasks` follow, and only then `/speckit-implement`.
- An independent reviewer MUST review each spec before it goes to the project owner. That
  reviewer is an agent or person other than the author. The project owner MUST approve the spec
  explicitly before any implementation code is written.
- Once a feature is built, it MUST be checked against its spec one acceptance criterion at a
  time, and the result MUST be recorded in the pull request.

Rationale: the owner keeps control at the spec level, and each feature comes with proof that it
does what was agreed.

### IV. Simplicity and Standard Library First

- Prefer the Go standard library. Every new third-party Go dependency MUST be justified in the
  plan, by naming what the standard library cannot reasonably do.
- Prefer managed Google Cloud services such as Cloud Run, Pub/Sub and Secret Manager over
  self-run components. Every new service, or new kind of cloud resource, MUST be justified in
  the plan.
- Build only what the current spec requires. Speculative abstractions and configuration knobs
  are not allowed.

Rationale: a small team can only keep a small surface running and secure.

### V. Observability Without Leaks

- Services MUST write structured JSON logs to stdout, using `log/slog`, so that Cloud Logging
  can ingest them.
- Logs MUST NOT contain secrets or credentials, nor raw request or message bodies that may carry
  user data. They MAY contain identifiers such as delivery IDs, event types and status codes.
- Every request that is rejected or fails MUST produce a log line that explains why.
- Command-line tools write for the person at the terminal, not for Cloud Logging, so the JSON log
  rule does not apply to them. They MUST still never print secrets or credentials, and every
  failure MUST be reported with a reason.

Rationale: production problems must be traceable from the logs, and the logs must never become
a place where data leaks.

## Technology and Environment Constraints

- **Dev environment:** every tool MUST come from the Nix dev shell in `flake.nix`, loaded with
  direnv (`use flake`). Contributors and agents MUST NOT assume tools installed globally. A new
  tool MUST be added to the flake. Tools come from stable nixpkgs, and `nixpkgs-unstable` is
  used only when stable is too old; the flake MUST say why next to each such tool.
- **Platform:** Google Cloud. Services run on Cloud Run, container images are built with `ko`,
  and asynchronous work goes through Pub/Sub, unless a plan justifies something else under
  Principle IV.
- **Languages:** Go for services, OpenTofu (HCL) for infrastructure, Nix for the dev
  environment, and TypeScript with React for web frontends.
- **Frontend:** a web user interface MUST be built with React, with the React Compiler enabled
  for its optimizations, and MUST use shadcn/ui for its components. Its toolchain comes from the
  Nix dev shell like every other tool. Any further frontend library MUST be justified in the
  plan, as Principle IV requires for Go dependencies.

## Development Workflow and Quality Gates

- **Stacked PRs:** work MUST be split into small, reviewable pull requests stacked with
  `gh stack`. `trunk` is the integration branch. A Spec Kit task list SHOULD map onto the layers
  of the stack.
- **Stacks on trunk:** every stack MUST be based on `trunk`. Work that depends on an open stack
  MUST extend that stack with new layers, never start a stack based on one of its branches. A
  stack based elsewhere merges into that branch instead of `trunk`, and its "Closes #" lines
  never close their issues.
- **Worktrees:** each unit of work (a stack, or an independent change) MUST be done in its own
  git worktree on its own branch, not by switching branches in the main checkout. Independent
  units SHOULD proceed in parallel, each in its own worktree. A worktree is removed once its
  branch has merged or been abandoned.
- **Commits:** work MUST be split into small commits, each containing one meaningful change.
  Commit messages MUST be clear, concise and written for a human reader. The subject is a short
  imperative summary of the change. When the reason for the change isn't obvious from the diff,
  a short body explains it.
- **Quality gates:** `scripts/check`, run in the CI shell (`nix develop .#ci -c scripts/check`),
  is the single definition of the gates; CI runs exactly it, and a PR MUST NOT merge unless it
  passes. It MUST cover:
  - Go: `go build ./...`, `go vet ./...`, `go test -race ./...`, `golangci-lint run`, and
    `govulncheck ./...` with no findings.
  - Generated code: every generated file matches its source, for example the mimir client and
    `services/mimir/openapi.yaml`.
  - Nix: `nix fmt` with no changes, and `statix check`.
  - OpenTofu, from the first change that adds code to `infra/`: `tofu fmt -check -recursive`,
    `tofu validate` and `tflint`.
  - Frontend, from the first change that adds a web frontend: its formatter, linter, type check,
    tests and build.

  A change that brings a new kind of code MUST add its gates to `scripts/check` in the same PR.
- **Conformance:** the PR description MUST include the acceptance-criteria check required by
  Principle III.

## Governance

- This constitution takes precedence over other practices and guidance in the repository.
  `CLAUDE.md` holds the day-to-day development guidance and MUST NOT contradict this document.
- Every plan MUST pass the Constitution Check in `/speckit-plan`. Any deviation MUST be listed in
  the plan's Complexity Tracking, with a justification, and MUST be approved by the project owner.
- Amendments are made with `/speckit-constitution`, need the project owner's approval, and MUST
  update the version:
  - MAJOR for removing or redefining a principle in a way that breaks earlier work.
  - MINOR for a new principle or section, or guidance that is materially expanded.
  - PATCH for clarifications and wording.
- Reviewers MUST check that a PR complies with this constitution, and MUST reject unjustified
  complexity.

**Version**: 1.5.0 | **Ratified**: 2026-12-12 | **Last Amended**: 2026-12-13
