# Research: mimir-cli

## R1. Terminal UI library

- **Decision**: Bubble Tea v2 (`charm.land/bubbletea/v2` v2.3.0), with Bubbles v2
  (`charm.land/bubbles/v2` v2.2.2) for the text input and the spinner, and Lip Gloss v2
  (`charm.land/lipgloss/v2` v2.1.1) for styles.
- **Rationale**: the owner asked for Bubble Tea by name ("use bubble to make it pretty"). v2 is
  the current stable line. Its renderer downsamples colours to what the terminal supports and
  honours `NO_COLOR` (FR-011). Bubbles gives line editing (cursor, backspace, paste) and a
  spinner, so we don't reimplement them.
- **Why dependencies (Principle IV)**: the standard library has no terminal UI, raw-mode input or
  styling. The three modules come from one maintainer and are designed to be used together.
- **Alternatives**:
  - Bubble Tea v1 (`github.com/charmbracelet/bubbletea`): maintenance line only.
  - tview, or plain ANSI codes: not what the owner asked for, and more work for the same result.
  - `teatest` for UI tests: only pseudo-versions of an experimental module exist, so it's
    rejected. The model is tested directly through `Update` and `View` (R8).

## R2. Talking to mimir

- **Decision**: use the generated client `services/mimir/client` (feature 004):
  `client.NewClientWithResponses("http://127.0.0.1:<port>", client.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}))`,
  then `LookupBookWithResponse(ctx, code)`. Each lookup also gets a 10 s `context.WithTimeout`,
  so the timeout and Ctrl+C cancellation share one path (FR-009, FR-005).
- **Rationale**: constitution 1.4.0 says a tool reaches a service through its public interface.
  The client is that interface, kept in step with mimir by feature 004's gates, so the CLI
  breaks at compile time, not at run time, if the API changes.
- **Alternatives**: hand-written `net/http` calls. They duplicate the contract and can't be
  checked against it.

## R3. Mapping answers to results (FR-006, FR-007)

- **Decision**: one function, `scan.Lookup(ctx, c, code) Result`, returns either a `Book` or a
  `Failure{Reason, Detail}`. The reasons are:

| Situation | Reason | Message |
|---|---|---|
| `JSON200` | — | (book) |
| 400 `invalid_code`, or input over 32 bytes before sending | `invalid` | not a valid barcode |
| 422 `not_supported` | `not_book` | not a book |
| 404 `not_found` | `not_found` | book not found |
| 503 `temporarily_unavailable` | `unavailable` | book source temporarily unavailable, try again later |
| 500 `internal_error` | `service_error` | lookup service error, check mimir's log or its Google Books key |
| dial error (connection refused, no listener) | `unreachable` | mimir is not reachable on 127.0.0.1:<port> |
| `context.DeadlineExceeded` | `timeout` | mimir did not answer within 10 s |
| `context.Canceled` (second Ctrl+C) | `cancelled` | cancelled |
| any other status or a body that won't decode | `unexpected` | unexpected answer from mimir (HTTP <n>) |

  Error values are told apart with `errors.Is`/`errors.As` (`*net.OpError` with `Op ==
  "dial"`), never by matching text.
- **Length check**: 32 bytes after trimming, the same as mimir. The spec says "characters"; for
  input over 32 bytes but within 32 characters (non-ASCII), mimir answers `invalid_code`
  anyway, so the user sees the same result.

## R4. Choosing the mode (FR-002, FR-003, FR-011)

- **Decision**: arguments present → argument mode. No arguments: if stdin is a terminal, it is
  an **interactive session**; otherwise it is **piped mode**.
  - A session uses the Bubble Tea UI when stdout is also a terminal.
  - When stdout is redirected, the session uses a **plain session**: keyboard lines in, plain
    lines out, with the same quit rules and exit status as the UI.
  - Terminal detection uses the standard library: `(*os.File).Stat()` and `ModeCharDevice`.
- **Rationale**: this matches the spec's edge case "whether the input is a terminal alone
  decides the mode; only the styling follows the output". Redirected output never receives
  terminal control codes.
- **Alternatives**: `golang.org/x/term.IsTerminal`, equivalent but a direct dependency for one
  call.

## R5. Concurrency and order in a session (FR-004, SC-001)

- **Decision**: a small `session.Engine`, shared by the UI and the plain session.
  - `Submit(code)` gives the code the next index and starts its lookup in a goroutine. There is
    no concurrency cap: input comes at human or scanner speed, and mimir serialises catalog
    writes itself.
  - Results are kept by index and released in order: result *n* is shown only when 1…n are
    done. The UI shows entries still waiting as "waiting" rows, in place, so the order is
    visible at once.
  - `Quit()` stops accepting input and waits for the lookups still in flight.
  - `Cancel()` (a second Ctrl+C) cancels the shared parent context, so waiting lookups end as
    `cancelled` at once.
  - It counts scanned, found and failed codes.
- **Rationale**: one implementation of the tricky part, tested once with `-race`. Bubble Tea
  turns each finished lookup into a `tea.Msg` (`lookupDoneMsg{index, Result}`).
- **Argument and piped modes**: lookups run one after another, in order. There's no human
  waiting between codes, and doing them in order keeps output and counting deterministic
  (FR-002, piped edge case).

## R6. Quitting and signals (FR-005, FR-012)

- **Session, UI**:
  - `q`/`quit` (any case) + Enter, or Ctrl+D on an empty line, means "draining": input closes
    and the screen shows "finishing N lookups…".
  - The first Ctrl+C does the same. A second Ctrl+C cancels everything.
  - When nothing is waiting, the program exits, prints the summary to stdout after the UI is
    torn down, and returns 0.
- **Session, plain**: the same rules. SIGINT is caught with `signal.Notify`: the first one
  drains, the second cancels.
- **Argument and piped modes**: `signal.NotifyContext`. On SIGINT the current lookup is
  cancelled, the summary goes to stderr, and the exit code is 130.
- **Exit codes**: 0 means success, or a session ended by the user. 1 means at least one
  argument or piped code failed. 2 means misuse (an unknown flag, or a port outside 1–65535).
  130 means interrupted. 130 is the shell convention for SIGINT, so scripts already treat it as
  an interruption.

## R7. Display (FR-006, FR-014, edge cases)

- **Rows**, each beginning with a symbol so it reads without colour:
  - `✓ 9780141036144  Nineteen Eighty-Four — George Orwell  ·  #3  ·  in catalog`
  - `✗ 123  not a valid barcode`
  - `… 9780141036144  waiting for mimir` (with a spinner)
- **Styling**: books in green, failures in red, waiting rows dim. "new" vs "in catalog" comes
  from `source`.
- **Header**: a running count, `scanned 12 · found 10 · failed 2`.
- **Narrow terminals**: titles are cut with `…` to the terminal width (`tea.WindowSizeMsg`),
  never wrapped.
- **Many results**: the list shows the most recent rows that fit above the prompt.
- **Plain output** (argument, piped, plain session): the same row text, with no styles and no
  spinner. Summaries go to stderr in argument and piped modes, and to stdout after a session.

## R8. Testing

- **`scan`**: an `httptest` server answers with the **examples from `services/mimir/openapi.yaml`**,
  loaded with kin-openapi, which is already a module dependency. So the fixtures can't drift
  from the contract. Also tested: a closed port (unreachable), a handler that sleeps past a
  short timeout (`timeout`), a cancelled context, a 418 and a non-JSON body (`unexpected`),
  and input over 32 bytes (no request is sent).
- **`session`**: a fake lookup function whose completions are released out of order. The test
  asserts in-order release, counts, `Quit` waiting, and `Cancel` turning waiting entries into
  `cancelled`. Runs with `-race`.
- **`tui`**: drive `Update` with key and result messages, then assert on the state and on
  `View()` text: symbols, counts, the waiting row, truncation at width 40, the drain state, and
  double Ctrl+C.
- **`main`**: `run(args, stdin, stdout, stderr, env) int` is tested directly against an
  `httptest` server for argument mode, piped mode (stdin as a pipe), `-h`, a bad port and an
  unknown flag. It checks the exit codes 0/1/2 and that stdout holds exactly one line per code.
- **Manual (quickstart)**: a real terminal session with the scanner, or typed codes, against the
  real mimir.
