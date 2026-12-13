# Feature Specification: Scan Books from the Terminal

**Feature Branch**: `worktree-003-lookup-cli`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13)

**Input**: User description: "I want to add a cli tool that will push the read code to the api, I
should be able to specific the code with arguments or start the process that will read code from
stdin loop until quit. Use bubble to make it pretty."

## User Scenarios & Testing *(mandatory)*

The user is the owner, at a terminal on the machine where the book lookup service (mimir,
feature 001) runs. They have a barcode scanner that behaves like a keyboard: each scan types the
barcode's digits followed by Enter. Today the only way to look a book up is to hand-craft an HTTP
request. This feature adds a command-line tool that sends codes to the lookup service and shows
each answer in a clear, good-looking terminal display.

"Code" below means what the scanner typed, or an ISBN typed by hand, exactly as the lookup
service accepts it.

### User Story 1 - Scan a pile of books in one session (Priority: P1)

The owner starts the tool with no codes. It waits for input. They scan book after book; each scan
is sent to the lookup service as soon as Enter arrives, and its result is added to an on-screen
list: the title and authors for a book, or a plain-language reason when the lookup failed. The
owner keeps scanning while earlier lookups are still being answered. When done, they quit, and
the tool prints a short summary of the session.

**Why this priority**: scanning a stack of books is the owner's main reason to have a scanner.
The interactive session is what the user asked for first and what makes the scanner useful.

**Independent Test**: with the lookup service running, start the tool, scan (or type) three codes,
one of them invalid, then quit. The screen showed two books with their lookup counts and one
"not a valid barcode" line, in scan order; the summary says 3 scanned, 2 found, 1 failed.

**Acceptance Scenarios**:

1. **Given** the tool is waiting for input, **When** the owner scans a book's barcode, **Then**
   the list shows the scanned code with that book's title, authors, its lookup count, and
   whether it was already in the catalog or newly added.
2. **Given** a lookup is still waiting for an answer, **When** the owner scans another book,
   **Then** the new scan is accepted at once, both lookups complete, and both results appear in
   the order they were scanned.
3. **Given** the owner types an invalid code, a non-book barcode, or an ISBN no source knows,
   **When** Enter is pressed, **Then** the list shows that code with a reason in plain words
   ("not a valid barcode", "not a book", "book not found") and the session carries on.
4. **Given** a session with several lookups, **When** the owner quits (by typing `q` or `quit`,
   pressing Ctrl+C, or ending input with Ctrl+D), **Then** lookups still waiting are given a
   chance to finish (up to the normal time limit), the tool prints how many codes were scanned,
   found and failed, and it exits.
5. **Given** the owner has quit and lookups are still waiting, **When** they press Ctrl+C again,
   **Then** the tool exits at once, and the waiting lookups are counted as failed ("cancelled").
6. **Given** the owner presses Enter on an empty line, **When** nothing was typed, **Then**
   nothing is sent and nothing is added to the list.

---

### User Story 2 - Look up codes given on the command line (Priority: P2)

The owner runs the tool with one or more codes as arguments. The tool looks each one up, in the
order given, prints one result per code in the same pretty format, and exits. The exit status
tells a script whether every code resolved to a book.

**Why this priority**: useful for a quick single check or for scripting, but it adds little over
the interactive session for the owner's main use.

**Independent Test**: run the tool with one known ISBN and one invalid code. It prints the book
and the reason for the invalid code, then exits with a status that signals a failure.

**Acceptance Scenarios**:

1. **Given** the lookup service is running, **When** the owner runs the tool with a valid book
   ISBN, **Then** it prints the book's title, authors, lookup count and catalog status, and exits
   with success.
2. **Given** several codes are given, **When** the tool runs, **Then** each code is looked up
   exactly once, results are printed in argument order, and the exit status is success only if
   every code resolved to a book.
3. **Given** codes are given as arguments, **When** the tool runs, **Then** it does not wait for
   keyboard input.

---

### User Story 3 - Clear feedback when the lookup service can't answer (Priority: P3)

When the lookup service is not running, is unreachable, or is temporarily unable to reach its
book source, the tool says so plainly instead of hanging or showing a raw error.

**Why this priority**: the owner will regularly forget to start the service, and a confusing
error makes the tool feel broken. It matters less than the lookups themselves.

**Independent Test**: stop the lookup service, run the tool with a code, and see a message that
the service isn't reachable and on which port, within the time limit.

**Acceptance Scenarios**:

1. **Given** the lookup service is not running, **When** a lookup is attempted (in either mode),
   **Then** the result for that code says the service could not be reached on the configured
   port, within 10 seconds.
2. **Given** the service answers that its book source is temporarily unavailable, **When** the
   result is shown, **Then** it says "try again later", and in a session the owner can simply
   scan the same book again.
3. **Given** the service does not answer within the time limit, **When** the limit passes,
   **Then** the result for that code says the service did not answer in time, and in a session
   the tool keeps accepting scans.

---

### Edge Cases

- **Input is not a terminal** (codes piped in, e.g. from a file): the tool reads one code per
  line until the end of input, looks them up in input order, prints one plain result line per
  code without the interactive display, then a summary line on the error output, and exits with
  the same status rules as User Story 2. A `q`/`quit` line also ends it.
- **Output redirected but input is the keyboard** (`tool > file`): still an interactive
  session; whether the input is a terminal alone decides the mode. Only the styling follows the
  output.
- **Surrounding spaces** on a line or argument are trimmed before sending. Inner spaces and
  hyphens are left as typed; the service accepts them.
- **Very long input** (the scanner misfires, or something is pasted): anything longer than the
  service's 32-character limit, after trimming, is shown as "not a valid barcode" without being
  sent, and counts as scanned and failed.
- **The same book scanned twice in a row**: each scan is a separate lookup, and each successful
  one adds one to the book's count, as the service does; the list makes the repeat visible by
  showing the code and the new count.
- **Terminal resized or very narrow**: the display stays readable; long titles are shortened
  rather than wrapping the list into chaos.
- **Colour not wanted**: when the output is not a terminal, or the user has asked terminals not
  to show colour, the tool prints without colour or decoration.
- **Many scans in one session** (hundreds): the screen shows the most recent results that fit;
  the summary still counts the whole session.
- **The service answers something unexpected** (unknown error, malformed answer): the result says
  the service gave an unexpected answer, with its status, and the session carries on.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST send each code to the lookup service's existing book lookup and show
  the result. It MUST NOT change the lookup service.
- **FR-002**: When started with one or more codes as arguments, the tool MUST look up each code
  once, in argument order, print one result per code, and exit without reading input.
- **FR-003**: When started with no codes, the tool MUST read codes from input, one per line,
  sending each as soon as its line ends, until the user quits or input ends. If the input is a
  terminal this is an interactive session; otherwise it is piped mode (plain output, results in
  input order). Whether the input is a terminal alone decides the mode.
- **FR-004**: In an interactive session the tool MUST accept a new code while earlier lookups are
  still in progress, and MUST show results in the order the codes were entered.
- **FR-005**: The user MUST be able to quit an interactive session by entering `q` or `quit` (in
  any letter case), pressing Ctrl+C, or ending input (Ctrl+D). On quitting, the tool MUST wait for
  lookups still in progress (no longer than their time limit) and then print a summary: codes
  scanned, books found, failures. A second Ctrl+C while waiting MUST exit at once, counting the
  waiting lookups as failed ("cancelled"). In argument and piped modes, Ctrl+C MUST stop at once
  with the interrupted exit status (FR-012).
- **FR-006**: For a book, the result MUST show at least the code as entered, the title, authors,
  the lookup count, and
  whether the book was already in the catalog or newly added. Other details (ISBN, publisher,
  year) MAY be shown when space allows.
- **FR-007**: For a failed lookup, the result MUST show the code and a plain-language reason that
  maps each answer the service can give: not a valid barcode; not a book; book not found; book
  source temporarily unavailable, try again later; lookup service error; service not reachable;
  service did not answer in time; unexpected answer; cancelled. The lookup service error message
  MUST suggest checking the service's log or its Google Books key.
- **FR-008**: Leading and trailing spaces MUST be trimmed. Lines that are then empty MUST be
  ignored and not counted. Input that is then longer than 32 characters MUST be reported as not a
  valid barcode without being sent, and counted as scanned and failed.
- **FR-009**: Each lookup MUST give up after 10 seconds without an answer and report it as
  "did not answer in time".
- **FR-010**: The tool MUST talk to the lookup service on the local machine (127.0.0.1), port
  8080 by default, the same default as the service. The user MUST be able to choose another port,
  for a service started on another port. The host is not configurable.
- **FR-011**: When the output is not a terminal, the tool MUST print plain, uncoloured,
  one-line-per-code results suitable for logs and scripts. Colour and decoration MUST also be
  dropped when the user's environment asks for no colour. Summaries in argument and piped modes
  go to the error output, so the normal output stays one line per code.
- **FR-012**: The exit status MUST be:
  - success when every code given as an argument or piped in resolved to a book, and whenever an
    interactive session ends by the user quitting (including Ctrl+C), whatever its results;
  - a distinct failure status when at least one code given as an argument or piped in did not
    resolve to a book;
  - a distinct misuse status for an unknown option, or a port that is not a number from 1 to
    65535;
  - a distinct interrupted status when Ctrl+C stops argument or piped mode.
- **FR-013**: The tool MUST provide brief usage help on request, naming both modes, how to quit,
  and how to choose the service port.
- **FR-014**: The interactive display MUST show: an input prompt; a running list of results with
  books and failures visually distinct (by colour and by a symbol, so it still reads without
  colour); a visible "waiting for answer" state for lookups in progress; and a running count of
  scanned, found and failed codes.

### Key Entities

- **Code**: what the user scanned or typed; sent to the lookup service as is (after trimming).
- **Lookup result**: for one code, either a book (title, authors, lookup count, already in the
  catalog or newly added, plus optional details) or a failure reason; plus whether it is still
  waiting for an answer.
- **Session**: the run of the tool; holds the ordered list of results and the counts of scanned,
  found and failed codes shown in the summary.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The owner can scan 20 books in a single session at scanning speed (about one scan
  per second) with every scan accepted and every result shown, none lost or out of order.
- **SC-002**: For a book already in the catalog, the result is on screen within 1 second of the
  scan.
- **SC-003**: Every possible lookup outcome (book, each of the service's error answers, service
  down, no answer in time) produces a message a non-developer can understand, with no raw error
  text; verified by triggering each outcome once.
- **SC-004**: With the lookup service stopped, the tool reports the problem within 10 seconds in
  both modes, and never hangs.
- **SC-005**: A script can tell success from failure using only the exit status, for both
  command-line codes and piped input.
- **SC-006**: First-time use needs no documentation beyond the tool's own help: the owner can
  start a session, scan, and quit on the first try.

## Assumptions

- The owner asked for a pretty terminal interface built with Bubble Tea ("bubble"); the plan will
  use it and justify the dependency under Principle IV. This spec only states what the display
  must do.
- The tool is named `mimir-cli` and lives in `cmd/mimir-cli/`, as the owner chose (constitution 1.4.0,
  Principle I). It is a command-line tool, not a deployed service.
- The tool runs on the same machine as the lookup service, which only listens on the local
  machine (feature 001, FR-014). Reaching a service on another machine is out of scope.
- The tool is for the owner's own use: no login, no configuration file, no history saved between
  sessions. The lookup service already keeps the catalog and the counts.
- The scanner is configured to send Enter after each barcode, as is standard for keyboard-style
  scanners. Scanners that send Tab or nothing are out of scope.
- Every scan counts as a lookup, including accidental double scans, matching feature 001's rule
  that every successful lookup is counted. Suppressing repeats is out of scope.
- The tool never stores, edits or deletes books; it only asks the lookup service.
- Depends on feature 001's lookup contract (`specs/001-isbn-lookup/contracts/http-lookup.md`),
  which is already merged and running.
