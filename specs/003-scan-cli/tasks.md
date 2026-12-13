---
description: "Tasks for mimir-cli, scanning books from the terminal"
---

# Tasks: Scan Books from the Terminal (mimir-cli)

**Input**: Design documents from `specs/003-scan-cli/`

**Prerequisites**: plan.md, spec.md, research.md (R1–R8), data-model.md, contracts/cli.md,
quickstart.md

**Tests**: included. The constitution's quality gates require `go test` to cover new code, and
research R8 defines the test strategy.

**Organization**: by user story. US1 is the interactive session (P1), US2 is codes given on the
command line (P2), and US3 is clear feedback when mimir can't answer (P3).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run in parallel (different files, no dependency on unfinished tasks)
- **[Story]**: US1, US2 or US3, from spec.md
- All paths are from the repository root. Run commands in the dev shell.

## Stack layers

Each layer is one pull request in a `gh stack`, opened ready for review (`--open`), and passes
every gate on its own. Layer 1 ships US2 and US3 first, because the session (US1) builds on
their mapping and `run()`. Priority still decides the order of the phases below.

| Layer | Branch | Tasks |
|---|---|---|
| 1 | `cli/1-lookups` | T002–T008, T020–T026 |
| 2 | `cli/2-session` | T001, T009–T019 (the Charm modules arrive with the code that imports them) |
| 3 | `cli/3-records` | T027–T031 |

---

## Phase 1: Setup

- [X] T001 Add the Charm modules (research R1):
  - `go get charm.land/bubbletea/v2@v2.3.0 charm.land/bubbles/v2@v2.2.2 charm.land/lipgloss/v2@v2.1.1`
  - `go mod tidy` once they are imported (T013).

  Check that `govulncheck ./...` reports no findings. Justification (Principle IV, already in
  plan.md): the owner asked for Bubble Tea, and the standard library has no terminal UI.

  > Done: bubbletea v2.3.0, bubbles v2.2.2, lipgloss v2.1.1, with `go mod tidy`. govulncheck: the code is affected by 0 vulnerabilities.
- [X] T002 [P] Create `cmd/mimir-cli/main.go`:
  - `package main`, with a doc comment: "Command mimir-cli sends scanned or typed codes to
    mimir and shows each book (spec 003)."
  - `func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv)) }`.

---

## Phase 2: Foundational

**Purpose**: the lookup mapping and the command skeleton that every story uses.

**⚠️ No story work starts until T003–T008 pass.**

- [X] T003 Write `cmd/mimir-cli/internal/scan/scan.go`, as in data-model.md and research R3.
  - **Types**:
    - `Result{Code string; Book *client.Book; Failure *Failure}`, with exactly one of `Book`
      and `Failure` set.
    - `Failure{Reason Reason; Status int}`.
    - `type Reason string`, with the constants `Invalid = "invalid"`, `NotBook = "not_book"`,
      `NotFound = "not_found"`, `Unavailable = "unavailable"`, `ServiceError =
      "service_error"`, `Unreachable = "unreachable"`, `Timeout = "timeout"`, `Cancelled =
      "cancelled"` and `Unexpected = "unexpected"`.
  - **`const MaxLen = 32`** (bytes, the same as mimir) and **`const LookupTimeout = 10 *
    time.Second`**.
  - **`func Normalize(line string) string`** applies `strings.TrimSpace`.
  - **`func Lookup(ctx context.Context, c client.ClientWithResponsesInterface, code string)
    Result`** works in this order:
    1. if `len(code) > MaxLen`, return `Invalid` without sending anything;
    2. derive `context.WithTimeout(ctx, LookupTimeout)`;
    3. call `LookupBookWithResponse`.
  - **Mapping**:
    - `JSON200` → Book;
    - `JSON400` → Invalid; `JSON422` → NotBook; `JSON404` → NotFound; `JSON503` →
      Unavailable; `JSON500` → ServiceError;
    - an error matching `context.DeadlineExceeded` → Timeout;
    - `context.Canceled` → Cancelled;
    - an error whose `*net.OpError` has `Op == "dial"` → Unreachable;
    - anything else (another status, a body that won't decode, other errors) → Unexpected,
      with `Status` set when there was a response.

    Use `errors.Is`/`errors.As` only, never match text.
  - **`func (f Failure) Message(port int) string`** returns the texts of research R3 exactly:
    - "not a valid barcode";
    - "not a book";
    - "book not found";
    - "book source temporarily unavailable, try again later";
    - "lookup service error, check mimir's log or its Google Books key";
    - "mimir is not reachable on 127.0.0.1:<port>";
    - "mimir did not answer within 10 s";
    - "cancelled";
    - "unexpected answer from mimir (HTTP <n>)", or "unexpected answer from mimir" when
      `Status == 0`.
  - **`func NewClient(port int) (*client.ClientWithResponses, error)`** uses the base URL
    `http://127.0.0.1:<port>` and `client.WithHTTPClient(&http.Client{Timeout:
    LookupTimeout})`.

  > Done. Deviation: the client gets a plain `http.Client{}` and the 10 s limit comes only from the per-lookup context, so a timeout always classifies as `Timeout` (an `http.Client.Timeout` error does not wrap `context.DeadlineExceeded`). `classify` also maps a `net.Error` with `Timeout()` to `Timeout`. `Summary` and `Found` were added here so every mode shares them.
- [X] T004 Add row text to `cmd/mimir-cli/internal/scan/scan.go` (research R7). `func Row(r
  Result, port int, width int) string` returns:
  - for a book: `✓ <code>  <title> — <authors joined by ", ">  ·  #<lookup_count>  ·  <new |
    in catalog>`. Use `new` when `source == google_books`. An empty title becomes "(untitled)";
    with no authors, drop the "— …" part.
  - for a failure: `✗ <code>  <message>`.
  - If `width > 0`, cut the title with `…` so the row fits within `width` runes. `width == 0`
    means no limit, for plain output.
- [X] T005 Write `cmd/mimir-cli/internal/scan/scan_test.go` (research R8).
  - **Fixtures**: load `../../../../services/mimir/openapi.yaml` with kin-openapi. Serve each
    response's `example` from `httptest` at the matching status, so the fixtures come from the
    contract.
  - **Table tests** for every reason:
    - 200 → Book with `Title` "Nineteen Eighty-Four";
    - 400, 422, 404, 503 and 500 → their reasons;
    - a closed port (start a server, take its address, close it) → Unreachable;
    - a handler that sleeps longer than a test timeout → Timeout. Make the timeout injectable
      in tests, for example a package variable `lookupTimeout` that tests shorten;
    - a context cancelled before the call → Cancelled;
    - 418 → Unexpected with Status 418;
    - 200 with the body `not json` → Unexpected;
    - a 33-byte code → Invalid, and the server received no request.
  - **`Row`**: a book row, a failure row, truncation at width 30 that ends in "…", and a book
    with no authors.

  > Done. The fixture server lives in `cmd/mimir-cli/internal/mimirtest` (imported only by tests), so `run_test.go` reuses it. It validates `openapi.yaml`, serves each response's example, and records the codes it receives.
- [X] T006 Write the command skeleton in `cmd/mimir-cli/run.go` (contracts/cli.md).
  - `func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string)
    string) int`.
  - `flag.NewFlagSet("mimir-cli", flag.ContinueOnError)` with `-port` (int, default 8080) and a
    usage text. The text names the two modes (codes as arguments; no arguments to scan, or pipe
    codes in), how to quit (`q`, `quit`, Ctrl+D, Ctrl+C twice to cancel), and `-port`.
  - `-h`/`-help` → usage on stdout, return 0. Unknown flag → usage on stderr, return 2. A port
    outside 1–65535 → "mimir-cli: -port must be between 1 and 65535" plus usage on stderr,
    return 2.
  - Mode selection (research R4) with `isTerminal(f any) bool`, which checks for `*os.File`
    and then `Stat().Mode()&os.ModeCharDevice != 0`:
    - arguments → argument mode;
    - else stdin not a terminal → piped mode;
    - else stdout a terminal → UI session;
    - else plain session.

    The session modes return "not implemented" until layer 2. In layer 1 they print a short
    notice to stderr and return 2. Replace that in T016.
  - Exit code constants: `exitOK = 0`, `exitFailed = 1`, `exitUsage = 2`, `exitInterrupted =
    130`.

  > Done. Deviation: `run(args, stdin, stdout, stderr)` takes no `getenv`; nothing reads the environment directly (Bubble Tea v2 reads `NO_COLOR` itself). `chooseMode` was extracted here already.
- [X] T007 Write `cmd/mimir-cli/run_test.go` for the skeleton: `-h` → 0 with "quit" and "-port"
  in stdout; `-bogus`, `-port 0`, `-port 70000` and `-port x` → 2.
- [X] T008 [P] Update `CLAUDE.md` Layout:
  - add a "Tools:" list with `cmd/mimir-cli`: "sends scanned or typed codes to mimir and shows
    each book; `go run ./cmd/mimir-cli` for a session, or pass codes / pipe them in; `-port`
    if mimir isn't on 8080. Spec: `specs/003-scan-cli/`.";
  - add the single-test example `go test ./cmd/mimir-cli/... -run TestLookup -v`.

**Checkpoint**: lookups map to results, and the command parses flags and picks a mode.

---

## Phase 3: User Story 1 — Scan a pile of books in one session (Priority: P1) 🎯

**Goal**: a terminal session that accepts scans while earlier lookups are still waiting, shows
results in scan order, and quits cleanly with a summary (spec US1, FR-003–FR-006, FR-014).

**Independent Test**: with mimir running, `go run ./cmd/mimir-cli`, scan three codes (one
invalid), then `q`. Rows appear in order, the header counts update, and the summary reads
`scanned 3 · found 2 · failed 1` (quickstart §4).

- [X] T009 [US1] Write `cmd/mimir-cli/internal/session/session.go` (research R5, data-model.md).
  - `type LookupFunc func(ctx context.Context, code string) scan.Result`.
  - `type Entry struct{Index int; Code string; Done bool; Result scan.Result}`.
  - `type Counts struct{Scanned, Found, Failed int}`.
  - `func New(parent context.Context, lookup LookupFunc) *Engine`.
  - `(*Engine).Submit(code string) (index int)`:
    - if the engine is no longer accepting, ignore the code and return 0;
    - otherwise append a waiting Entry and start the lookup in a goroutine with the engine's
      context;
    - when it finishes, mark the entry done and send its index on `Updates()`.
  - `(*Engine).Updates() <-chan int` reports completed indexes. The channel is buffered, and
    no send ever blocks a lookup.
  - `(*Engine).Entries() []Entry` returns a copy, in index order.
  - `(*Engine).Released() []Entry` returns the done prefix: entries 1…n with all done.
  - `(*Engine).Counts() Counts`:
    - `Scanned` = entries submitted;
    - `Found` = done with a book;
    - `Failed` = done with a failure, cancelled included.
  - `(*Engine).Quit()` stops accepting. `(*Engine).Pending() int` gives the number waiting.
  - `(*Engine).Cancel()` cancels the engine context, so waiting lookups end as `Cancelled`
    (scan.Lookup maps it).
  - `(*Engine).Wait()` blocks until `Pending() == 0`.
  - Everything is guarded by a mutex and safe for concurrent use.

  > Done. Deviation: `Updates()` is `<-chan struct{}` with a one-slot buffer and a non-blocking send, not a channel of indexes. One signal stands for any number of finished lookups and readers look at `Entries`/`Released` again, so a lookup never blocks however slowly the UI reads. `Wait` uses a `sync.WaitGroup`.
- [X] T010 [US1] Write `cmd/mimir-cli/internal/session/session_test.go`, run with `-race`. Use a
  fake LookupFunc controlled by per-code channels.
  - Submit A, B, C. Finish C, then A: `Released()` is [A], and `Entries()` shows B and C
    waiting/done. Finish B: Released is [A B C].
  - Counts track this throughout.
  - After `Quit()`, `Submit` returns 0 and adds nothing, and `Wait()` returns once B finishes.
  - `Cancel()` with two waiting entries turns both into `Cancelled` failures, so `Failed`
    grows by 2.
  - 100 concurrent Submits from goroutines: indexes 1…100 are unique, and the counts add up.
- [X] T011 [P] [US1] Write `cmd/mimir-cli/internal/tui/styles.go` with Lip Gloss v2 styles:
  - book rows green;
  - failure rows red;
  - waiting rows faint;
  - header bold;
  - prompt `› `.

  Colour downsampling and `NO_COLOR` are left to Bubble Tea v2's renderer (research R1, R7).
  Symbols stay in the text (`scan.Row`), so they read without colour.
- [X] T012 [US1] Write `cmd/mimir-cli/internal/tui/model.go`, a Bubble Tea v2 model (research R5,
  R6, R7; contracts/cli.md "Session keys").
  - **Fields**: engine, port, `textinput.Model` (focused), `spinner.Model`, width and height,
    `draining bool`, `cancelled bool`.
  - **`Init`**: start the spinner tick, plus a command that waits for the next index from
    `engine.Updates()` and returns `lookupDoneMsg{index}` (re-armed after each message).
  - **`Update`**:
    - **Enter**: `scan.Normalize(input.Value())`, then clear the input.
      - Empty → ignore.
      - `q` or `quit` (case-insensitive) → begin draining.
      - Otherwise `engine.Submit(code)`.
    - **Ctrl+D**: when the input is empty, begin draining.
    - **Ctrl+C**:
      - the first one begins draining;
      - if already draining, `engine.Cancel()` and set `cancelled`.
    - **Begin draining**: `engine.Quit()`, set `draining`, and blur the input. If
      `engine.Pending() == 0`, return `tea.Quit`.
    - **`lookupDoneMsg`**: if draining and `Pending() == 0`, `tea.Quit`; otherwise re-arm the
      wait.
    - **`tea.WindowSizeMsg`**: store the size.
  - **`View`**, top to bottom:
    - header `scanned N · found F · failed X`, plus " · finishing K lookups… (Ctrl+C to
      cancel)" when draining with K > 0;
    - rows for every entry in index order: done entries as `scan.Row(result, port, width)`
      styled by outcome, waiting entries as `<spinner> <code>  waiting for mimir` (faint);
    - only the last `height-3` rows if they don't fit;
    - the input line with the prompt, hidden once draining.
  - **Summary**: `func (m Model) Summary() string` returns `scanned N · found F · failed X`,
    printed by run() after the program exits.

  > Done. Ctrl+C is handled both as the `ctrl+c` key (raw mode) and as `tea.InterruptMsg` (an external SIGINT). Once draining, the header reads "finishing K lookups… (Ctrl+C to cancel)", then "cancelling K lookups…" after the second Ctrl+C. `scan.Fit` was exported for the waiting rows and the header. Waiting rows use the spinner frame trimmed of its padding.
- [X] T013 [US1] Write `cmd/mimir-cli/internal/tui/model_test.go`, driving `Update` with
  messages and a fake engine LookupFunc (no terminal). Cover:
  - typing a code and Enter submits it, and the row shows the spinner text "waiting for mimir";
  - a `lookupDoneMsg` turns it into "✓ … #1 · new";
  - an empty Enter adds nothing;
  - `QUIT` + Enter with nothing pending returns a quit command;
  - `q` with one pending shows "finishing 1 lookups…", and quits when it completes;
  - Ctrl+C twice with one pending cancels, and the entry becomes "✗ … cancelled";
  - at width 40, no rendered row is wider than 40 runes;
  - with 50 entries at height 10, the view shows the last 7 rows.
  Run `go mod tidy` (T001) now that the Charm modules are imported.
- [X] T014 [US1] Write `cmd/mimir-cli/internal/plain/plain.go`, the plain session for keyboard
  input with redirected output (research R4, R6).
  - `func Run(ctx context.Context, in io.Reader, out, errw io.Writer, e *session.Engine, port
    int, sig <-chan os.Signal) int`.
  - Read lines with `bufio.Scanner` in a goroutine.
  - Each line follows the same Normalize, empty and quit rules as the UI, then calls Submit.
  - As entries are released, in order, print `scan.Row(r, port, 0)` to `out`.
  - EOF or `q`/`quit` → Quit, then wait.
  - The first signal → Quit. A second → Cancel.
  - When nothing is pending after Quit, print the summary to `out` and return 0.

  > Done. `Run(in, out, e, port, sig)` takes no context; the engine carries it. Output is flushed in scan order from `Released()` on each update.
- [X] T015 [US1] Write `cmd/mimir-cli/internal/plain/plain_test.go`. Use an `io.Pipe` as input,
  a fake LookupFunc and a signal channel the test controls. Cover:
  - rows print in scan order even when they complete out of order;
  - `quit` stops reading, waits, and prints the summary;
  - two signals with one pending → that entry prints "cancelled" and Run returns 0.
- [X] T016 [US1] Wire the sessions into `cmd/mimir-cli/run.go`, replacing T006's placeholder.
  - **UI session**: create the engine with `scan.Lookup` bound to the client, build the model,
    and `tea.NewProgram(model, tea.WithInput(stdin), tea.WithOutput(stdout)).Run()`.
    - Bubble Tea handles Ctrl+C as a key in raw mode, so don't use `signal.Notify` here.
    - After `Run`, print `model.Summary()` to stdout and return `exitOK`.
    - If `Run` fails, print the error to stderr and return 1.
  - **Plain session**: `signal.Notify(sigs, os.Interrupt)`, then `plain.Run(...)`, and return
    its code.

  > Done. The `signal.NotifyContext` interrupt now covers only argument and piped modes. The plain session uses `signal.Notify`, and the UI session leaves signals to Bubble Tea. Both sessions print the summary to stdout and exit 0.
- [X] T017 [US1] Extend `cmd/mimir-cli/run_test.go`: run() with `stdin` an `*os.File` that is a
  terminal can't be faked portably, so test the mode-selection function separately:
  - extract `chooseMode(nArgs int, stdinTTY, stdoutTTY bool) mode`;
  - table-test all 4 rows of contracts/cli.md "Modes".

  > Done early, in layer 1: `TestChooseMode` covers all 4 rows of contracts/cli.md "Modes", plus arguments with a pipe and piped input with redirected output.
- [X] T018 [US1] Manual check in a real terminal (quickstart §4 rows i–n) against mimir running
  with the real key:
  - three quick scans, one invalid;
  - `q`;
  - double Ctrl+C;
  - `NO_COLOR=1`;
  - `> out.txt`;
  - 20 scans at about 1/s (SC-001).

  Record the results in tasks.md.

  > Done 2026-12-13 by driving the built binary through a pseudo-terminal (80×24, `TERM=xterm-256color`, Python `pty`) against mimir on 8099 with the real key. This stands in for typing; the owner's own scan at the terminal is the remaining manual check.
  - i: 3 quick codes, one invalid. A `⣽ 9780441013593  waiting for mimir` row appears, then `✓ … Dune — Frank Herbert  ·  #1  ·  new`; the header counts update.
  - j: `q` → `scanned 3 · found 2 · failed 1`, exit 0.
  - k: listener that never answers, Ctrl+C → "finishing 1 lookups… (Ctrl+C to cancel)"; a second Ctrl+C → `✗ … cancelled`, exit 0 within 0.01 s.
  - l: `NO_COLOR=1` → no colour SGR codes, symbols kept.
  - m: stdout to a file → plain session: 2 rows plus the summary in the file, 0 ESC bytes, exit 0.
  - n (SC-001): 20 codes at one per second (20.8 s) → 20 result rows, all in scan order, `scanned 20`.
  - SC-002: a catalog hit takes 5–6 ms end to end.
  - mimir's log: key 0 times.
- [X] T019 [US1] Run `nix develop .#ci -c scripts/check`: every gate passes.

  > Done: all 8 gates passed on `cli/2-session`.

**Checkpoint**: US1 is done. You can scan a pile of books in one session.

---

## Phase 4: User Story 2 — Look up codes given on the command line (Priority: P2)

**Goal**: `mimir-cli <codes>`, and piped input, print one plain result per code in order, with
an exit status a script can use (spec US2, FR-002, FR-011, FR-012).

**Independent Test**: `mimir-cli 9780141036144 123` prints the book, then "✗ 123 not a valid
barcode", and exits 1 (quickstart §2–3).

- [X] T020 [US2] Implement argument mode in `cmd/mimir-cli/run.go`.
  - `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)`.
  - For each argument in order: `scan.Lookup(ctx, c, scan.Normalize(arg))`, then print
    `scan.Row(r, port, 0)` to stdout.
  - If `ctx` was cancelled by the signal: stop, print the summary to stderr, and return 130.
  - At the end, print the summary `scanned N · found F · failed X` to stderr. Return 0 if every
    code is a book, otherwise 1.
  - Empty arguments after trimming are skipped and not counted.
- [X] T021 [US2] Implement piped mode in `cmd/mimir-cli/run.go`, the same as argument mode but
  with codes read one per line by `bufio.Scanner` from stdin until EOF or a `q`/`quit` line
  (any case). Skip empty lines without counting them. Use the same signal handling, summary and
  exit codes.
- [X] T022 [US2] Extend `cmd/mimir-cli/run_test.go` with an `httptest` server serving
  openapi.yaml's examples (reuse a helper shared with scan_test, or a small copy). Point run()
  at it with `-port <its port>`. Cover:
  - args `[book]` → stdout is exactly one line starting with "✓ 9780141036144", stderr has the
    summary, exit 0;
  - args `[book, 123]` → two lines in order, exit 1;
  - stdin `"book\n\n  123  \nq\nbook\n"` (a `strings.Reader`, so not a terminal) → exactly 2
    stdout lines, stderr `scanned 2 · found 1 · failed 1`, exit 1;
  - stdout contains no ESC (`\x1b`) bytes in either mode.
- [X] T023 [US2] Live check (quickstart §2 rows a–f, §3 rows g–h) against mimir with the real key
  (never printed). Record the results in tasks.md.

  > Done 2026-12-13 against mimir on `MIMIR_PORT=8099` with the real key (never printed). a: `✓ 9780141036144  Nineteen Eighty Four — George Orwell  ·  #1  ·  new`, exit 0. b: book `#2 · in catalog` then `✗ 123  not a valid barcode`, exit 1. c: `-port 0`, `-port x`, `-bogus` → reason + usage on stderr, exit 2. d: `-h` usage on stdout, exit 0. e: `not a book`, `book not found`, exit 1. f: 40-digit code → `not a valid barcode`, exit 1, absent from mimir's log. g: 2 lines, stderr `scanned 2 · found 1 · failed 1`, exit 1. h: `out.txt` 1 line, 0 ESC bytes. mimir's log: 8 lookups (exactly the codes sent), key 0 times.

**Checkpoint**: US2 is done. It is scriptable.

---

## Phase 5: User Story 3 — Clear feedback when mimir can't answer (Priority: P3)

**Goal**: an unreachable, slow or failing mimir gives a plain message within 10 s, never a hang
or a raw error (spec US3, FR-007, FR-009, SC-003, SC-004).

**Independent Test**: stop mimir, run `mimir-cli 9780141036144`, and get "mimir is not
reachable on 127.0.0.1:8080" within 10 s, exit 1.

- [X] T024 [US3] Extend `cmd/mimir-cli/run_test.go`:
  - with `-port` set to a closed port, run() prints "✗ 9780141036144  mimir is not reachable on
    127.0.0.1:<port>" and returns 1 in well under 10 s;
  - with a server answering 503 `temporarily_unavailable`, the row says "try again later";
  - with a server answering 500, the row says "check mimir's log or its Google Books key".
- [X] T025 [US3] Check that no row anywhere contains raw error text (SC-003). In scan_test,
  assert that for every reason, `Message` contains none of "dial tcp", "context deadline",
  "EOF" or "json:".
- [X] T026 [US3] Live check (quickstart §5 rows o–p): mimir stopped → unreachable within 10 s;
  mimir on `MIMIR_PORT=8099` with `-port 8099` → works. Record the results.

  > Done 2026-12-13. o: mimir stopped → `mimir is not reachable on 127.0.0.1:8099` in 0.006 s, exit 1; with nothing on 8080, the default port gives the same with `:8080`. A listener that never answers → `mimir did not answer within 10 s` after 10.02 s, exit 1. p: every row of T023 ran with `-port 8099`. Also: Ctrl+C while waiting for piped input → summary, exit 130; Ctrl+C mid-lookup in argument mode → `✗ … cancelled`, summary, exit 130.

**Checkpoint**: US3 is done.

---

## Phase 6: Polish and records

- [X] T027 [P] Check that mimir is untouched (spec FR-001): `git diff trunk -- services/` is empty.

  > Done: `git diff trunk -- services/` is empty on every layer.
- [X] T028 [P] Run `govulncheck ./...` and confirm no findings, with the Charm modules in.
  Record the versions in tasks.md.

  > Done: "Your code is affected by 0 vulnerabilities." The Charm modules are bubbletea v2.3.0, bubbles v2.2.2 and lipgloss v2.1.1. govulncheck also lists two `golang.org/x/text` v0.14.0 advisories (GO-2026-6629, GO-2026-5970) in a module trunk already requires; the code doesn't reach them, and this feature doesn't change that module.
- [X] T029 Run `nix develop .#ci -c scripts/check` on each layer before pushing. CI passes on
  every PR.

  > Done: all 8 gates passed locally on each layer, and `ci` passed on #134 (1 min 3 s), #135 (56 s), #136 (1 min 8 s) and #137 (1 min 17 s).
- [X] T030 Conformance (constitution III): a table in the layer-3 PR covering US1 scenarios 1–6,
  US2 1–3, US3 1–3, every edge case, FR-001–FR-014 and SC-001–SC-006. Give each item its
  evidence: a test name, a quickstart row, or a live check.

  > Done: the conformance table is in #137. Every item is met except SC-006 (first use needs only the help), which waits for the owner's first session.
- [X] T031 Record the results (live checks, SC-001 timing, versions) in
  `specs/003-scan-cli/tasks.md` and `quickstart.md` on `cli/3-records`.

  > Done: results are in `quickstart.md` "Results (2026-12-13)" and in the notes above.

---

## Dependencies & Execution Order

- **Setup**: T001 and T002 are parallel.
- **Foundational**: T003 → T004 → T005; T006 → T007; T008 is parallel. All need T001 and T002.
- **US2 (T020–T023)** and **US3 (T024–T026)** need the foundational tasks only, and form layer 1.
  US3's tests extend run_test.go after US2's (same file).
- **US1 (T009–T019)** needs the foundational tasks, and T016 needs T006's mode selection.
  Order: T009 → T010; T011 is parallel with T009; T012 → T013; T014 → T015; then T016 → T017
  → T018 → T019. It forms layer 2, stacked on layer 1.
- **Polish (T027–T031)** comes last. T027 and T028 are parallel.

## Parallel Examples

```text
Setup:        T001 (go.mod)            ‖ T002 (main.go)
Foundational: T003–T005 (scan/)        ‖ T006–T007 (run.go)   ‖ T008 (CLAUDE.md)
US1:          T009–T010 (session/)     ‖ T011 (tui/styles.go) ; then T014–T015 (plain/) ‖ T012–T013 (tui/model.go)
Polish:       T027                     ‖ T028
```

## Implementation Strategy

- **First increment (layer 1)**: Foundational + US2 + US3. `mimir-cli <codes>` and piped input
  work, with every failure explained. This is small, and useful for scripts right away.
- **Main value (layer 2)**: US1, the interactive session the owner asked for, built on the
  tested mapping and the session engine.
- **Records (layer 3)**: live terminal checks and the conformance table.
- Each layer passes `scripts/check` on its own before the next one is stacked.
