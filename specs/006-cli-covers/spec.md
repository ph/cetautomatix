# Feature Specification: Book Covers in the mimir-cli Session

**Feature Branch**: `worktree-006-cli-covers`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "I want to see the cover of the book in the mimir-cli, if the
terminal support sixels protocol."

## Context

mimir-cli (spec 003) shows each scanned book as one line of text in its interactive session.
mimir's answer already carries a cover link for most books (spec 001 FR-007, FR-008). Some
terminals can draw pictures inline using the sixel graphics protocol; others can't, and must keep
working exactly as today.

This feature shows the cover of the most recently found book in the interactive session when the
terminal can draw sixel images.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See the cover of the book just scanned (Priority: P1)

The owner scans books in a terminal that supports sixel graphics. Next to the list of results,
mimir-cli shows the cover of the last book found, so the owner can see at a glance that the
scanned book is the one in their hands.

**Why this priority**: it is the feature: a visual check that the right book was recognised.

**Independent Test**: in a sixel-capable terminal, with mimir running, scan a book whose answer
has a cover link. The cover appears beside the results within a moment of the book's row; scan a
second book and its cover replaces the first.

**Acceptance Scenarios**:

1. **Given** a sixel-capable terminal, **When** a scanned book's answer has a cover link, **Then**
   its cover is shown beside the results, scaled to fit the cover area, once it has downloaded.
2. **Given** a cover is shown, **When** another book is found, **Then** the new book's cover
   replaces it. A failed lookup leaves the current cover in place.
3. **Given** a book whose answer has no cover link, or whose cover can't be downloaded or read,
   **When** it is found, **Then** the cover area shows a short "no cover" note in place of the
   previous cover, and the book's row is unaffected.
4. **Given** results arrive while a cover is still downloading, **When** they are shown, **Then**
   they appear without waiting for the cover; covers never delay a result, a scan, or quitting.

---

### User Story 2 - Nothing changes where pictures can't be shown (Priority: P2)

On a terminal without sixel support, or when output isn't a terminal at all, mimir-cli behaves
exactly as it does today: no escape codes, no picture, no downloads, no delay.

**Why this priority**: the tool must keep working everywhere it works today; covers are a bonus.

**Independent Test**: run the session in a terminal without sixel support, and with output
redirected to a file. Both behave and look as in spec 003, and no cover is downloaded.

**Acceptance Scenarios**:

1. **Given** a terminal that doesn't support sixel graphics, **When** a session runs, **Then** the
   display is as in spec 003, and no cover is downloaded.
2. **Given** codes given as arguments, piped input, or redirected output, **When** mimir-cli runs,
   **Then** output is unchanged from spec 003, and no cover is downloaded.
3. **Given** the owner turns covers off with a command-line option, **When** a session runs in a
   sixel-capable terminal, **Then** it behaves as on a terminal without sixel support (scenario 1 of this story).

---

### Edge Cases

- **The terminal is too small** for a cover beside the results (narrower than about 80 columns or
  shorter than about 16 rows): no cover is shown until it is large enough, and the results use the
  full width as today. Resizing shows or hides the cover area.
- **Covers of different shapes**: each is scaled to fit the cover area, keeping its proportions.
- **Google's "image not available" picture**: shown like any other cover; it is what mimir's
  answer links to (spec 001 FR-008).
- **The same book scanned again**: its cover is shown again without downloading it a second time
  in the same session.
- **A slow or silent cover server**: a cover that hasn't downloaded within 5 seconds is given up,
  and the cover area shows "no cover".
- **A very large or unusual file behind the link**: anything over 2 MB, or not a JPEG, PNG or GIF
  image, is treated as "no cover".
- **Quitting while a cover downloads**: the download is abandoned; quitting and the summary are as
  in spec 003.
- **Detection gives no answer** (the terminal doesn't reply when asked what it supports): treated
  as no sixel support, decided within half a second so the session starts without a visible delay.
- **The final screen**: when the session ends, the last frame stays readable as in spec 003; the
  summary line is printed after it.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: In an interactive session drawn in the terminal (spec 003 FR-003, FR-014),
  mimir-cli MUST find out whether the terminal can draw sixel images, and MUST show covers only
  if it can.
- **FR-002**: When covers are on, the session MUST show the cover of the most recently found book
  in an area beside the results, scaled to fit it and keeping its proportions.
- **FR-003**: A cover MUST be downloaded only from the cover link in mimir's answer, only over
  `https`, and only when it will be shown. Nothing else is sent with the request: no credentials
  and nothing identifying the user.
- **FR-004**: A cover download MUST give up after 5 seconds and MUST NOT read more than 2 MB. Only
  JPEG, PNG and GIF images are shown; anything else counts as no cover.
- **FR-005**: When a book's answer has no cover link, or its cover can't be downloaded or shown,
  the cover area MUST show a short "no cover" note, and the book's result MUST be unaffected.
- **FR-006**: Covers MUST NOT delay showing a result, accepting a scan, or quitting; a result is
  shown as soon as its lookup ends, whether or not its cover has arrived.
- **FR-007**: A cover downloaded once MUST NOT be downloaded again during the same session.
- **FR-008**: mimir-cli MUST offer a command-line option that turns covers off, and its help MUST
  mention it (spec 003 FR-013).
- **FR-009**: Argument mode, piped mode and the plain session (spec 003) MUST NOT change: no
  covers, no downloads, no terminal control codes.
- **FR-010**: A failed or skipped cover MUST NOT change any count, exit status or summary.

### Key Entities

- **Cover**: the picture behind a book's cover link; for display only, kept for the length of a
  session and never stored.
- **Cover area**: the part of the session screen beside the results that shows the latest cover,
  or "no cover".

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In a sixel-capable terminal, the cover of a book found in the catalog appears within
  2 seconds of its result for 95% of scans when the cover server is working normally.
- **SC-002**: In a terminal without sixel support, and with redirected output, the session's output
  is unchanged from spec 003, and no cover is downloaded.
- **SC-003**: Results appear as fast as without covers: the 20-scans-at-one-per-second check of spec
  003 (SC-001) still shows every result, in order, with covers on.
- **SC-004**: With the cover server unreachable, every scan still shows its result within the same
  time as without covers, and the session never hangs.
- **SC-005**: The session starts with no visible delay from finding out what the terminal supports
  (under half a second).

## Out of Scope

- Image protocols other than sixel (for example the kitty or iTerm2 protocols).
- Covers in argument mode, piped mode or the plain session.
- A cover per result row, or browsing earlier covers.
- Storing covers on disk between sessions.
- Changes to mimir: covers come from the links its answers already carry.

## Dependencies

- **mimir-cli (spec 003)**: this feature extends its interactive session and is built on top of
  it; it can merge only after spec 003's code does.
- **Cover links** come from mimir's answers (spec 001 FR-008, and Open Library covers once spec
  005 ships). Books without one show "no cover".

## Assumptions

- One cover at a time, for the most recently found book, beside the list (confirmed by the owner, 2026-12-13). It shows that the right
  book was recognised without crowding the list; a cover per row would push most results off a
  normal terminal.
- Covers are on by default when the terminal supports sixel graphics (confirmed by the owner, 2026-12-13); the off option is for
  terminals that claim support but draw badly, or for a quieter screen.
- Cover links point to well-known public image hosts (Google Books, Open Library). Downloading
  them reveals to those hosts which book was just scanned; this is accepted, as mimir already
  asks Google Books about every new book.
- The size limits (80 columns, 16 rows) are a starting point; the plan may adjust them once the
  layout is tried in a real terminal.
