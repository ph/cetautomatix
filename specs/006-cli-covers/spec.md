# Feature Specification: Book Covers in the mimir-cli Session

**Feature Branch**: `worktree-006-cli-covers`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13)

**Input**: User description: "I want to see the cover of the book in the mimir-cli, if the
terminal support sixels protocol."

## Context

mimir-cli (spec 003) shows each scanned book as one line of text in its interactive session.
mimir's answer already carries a cover link for most books (spec 001 FR-007, FR-008).

Some terminals can draw real pictures inline. The owner asked for sixel graphics. Two other
widely used picture protocols do the same job: Kitty's (Kitty, Ghostty) and iTerm2's (iTerm2,
WezTerm). The owner chose to show covers with whichever of the three the terminal supports, so
that more terminals show covers (decided 2026-12-13). Terminals with none of them keep working
exactly as today; covers are never drawn with low-resolution block characters.

This feature shows the cover of the most recently found book in the interactive session.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - See the cover of the book just scanned (Priority: P1)

The owner scans books in a terminal that can draw pictures. To the right of the list of results,
mimir-cli shows the cover of the last book found, so the owner can see at a glance that the
scanned book is the one in their hands.

**Why this priority**: it is the feature: a visual check that the right book was recognised.

**Independent Test**: in a picture-capable terminal, with mimir running, scan a book whose answer
has a cover link. The cover appears to the right of the results shortly after the book's row.
Scan a second book: the area shows "loading cover…" and then the second book's cover.

**Acceptance Scenarios**:

1. **Given** covers are on, **When** a scanned book's answer has a cover link, **Then** its cover
   is shown to the right of the results, scaled to fit the cover area and keeping its
   proportions, once it has downloaded. Google's "image not available" picture, when that is what
   the link points to, is shown like any other cover.
2. **Given** a cover is shown, **When** another book is found, **Then** the cover area shows
   "loading cover…" at once and then the new book's cover; it never shows one book's cover beside
   another book's row as the latest result.
3. **Given** covers are on, **When** a lookup fails (not found, not a book, an error), **Then** the
   cover area keeps showing the latest found book's cover.
4. **Given** a book whose answer has no cover link, or whose cover can't be downloaded or shown,
   **When** it is found, **Then** the cover area shows "no cover", and the book's row is
   unaffected.
5. **Given** a cover is still downloading, **When** results arrive, scans are entered or the owner
   quits, **Then** none of these waits for the cover.

---

### User Story 2 - Nothing changes where pictures can't or shouldn't be shown (Priority: P2)

On a terminal that can't draw pictures, when output isn't a terminal at all, when the user has
asked for no colour, or when covers are turned off, mimir-cli behaves exactly as in spec 003: no
picture, no downloads, no delay.

**Why this priority**: the tool must keep working everywhere it works today; covers are a bonus.

**Independent Test**: run the session in a terminal without picture support, with `NO_COLOR` set,
and with output redirected to a file. Each behaves and looks as in spec 003, and no cover is
downloaded.

**Acceptance Scenarios**:

1. **Given** a terminal that supports none of the three picture protocols, or that doesn't answer
   when asked, **When** a session runs, **Then** the display is as in spec 003, and no cover is
   downloaded.
2. **Given** `NO_COLOR` is set, **When** a session runs in a picture-capable terminal, **Then**
   covers are off unless the owner turns them on (FR-008), consistent with spec 003 FR-011.
3. **Given** codes given as arguments, piped input, or redirected output, **When** mimir-cli runs,
   **Then** output is unchanged from spec 003, and no cover is downloaded.
4. **Given** the owner turns covers off with the command-line option, **When** a session runs in a
   picture-capable terminal, **Then** it behaves as in scenario 1.

---

### Edge Cases

- **Finding out what the terminal supports** happens while the session starts: the prompt appears
  and scans are accepted at once, covers stay off until the terminal answers, and no answer within
  a second means covers stay off. Nothing is downloaded before covers are known to be on.
- **Terminal multiplexers**: inside tmux, covers are shown only when tmux itself reports picture
  support; inside GNU screen they are never shown automatically. `TERM=dumb` never shows them.
- **No protocol is forced**: covers are only ever drawn with a protocol the terminal reports it
  supports (decided by the owner, 2026-12-13). A terminal that supports pictures but doesn't say
  so shows no covers; turning covers on doesn't change that.
- **Layout**: the cover area is on the right, about 18 columns wide and 12 rows tall, separated
  from the results by one column. Once covers are on, the session's display is at least as tall as
  the cover area, so the prompt doesn't jump when the first cover appears. Rows are cut to the
  width left of the cover area (spec 003's "…" rule); spec 003's "most recent rows that fit" rule
  is unchanged.
- **The terminal is too small** (narrower than 80 columns or shorter than 18 rows): the cover area
  is hidden and results use the full width as today. Resizing shows or hides it.
- **Covers arrive out of order**: a cover that finishes downloading after a later book was found
  is never shown in place of the later book's cover.
- **The same book or link again**: a cover already downloaded in this session is shown again
  without downloading it again. Covers that failed are retried when the book is scanned again.
  At most the 100 most recent covers are kept, as small copies.
- **A slow or silent cover server**: a download that hasn't finished within 5 seconds, redirects
  included, is given up and the area shows "no cover".
- **Unusable files**: anything over 2 MB, larger than 4096×4096 pixels, or not a JPEG, PNG or GIF
  image counts as "no cover". An animated GIF shows its first frame.
- **Small source images**: Google's thumbnails are small (about 128×190 pixels), so they look soft
  when scaled up; this is expected, not a defect.
- **Quitting**: downloads in progress are abandoned; the cover is removed when the session ends,
  and the final frame and summary are as in spec 003.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: In an interactive session drawn in the terminal (spec 003), mimir-cli MUST find out
  whether the terminal can draw pictures with the Kitty, iTerm2 or sixel protocol, and in auto
  mode MUST show covers only if it can and `NO_COLOR` is not set.
- **FR-002**: When covers are on, the session MUST show, in the cover area to the right of the
  results, the cover of the most recently found book, scaled to fit and keeping its proportions;
  "loading cover…" while that cover downloads; or "no cover" when it has none (FR-005).
- **FR-003**: A cover MUST be downloaded only when covers are on, only from the cover link in
  mimir's answer, and only over `https`, including every redirect (at most 3). An `http` link
  counts as no cover. Requests MUST carry no credentials and no cookies, and identify mimir-cli
  generically, with nothing about the user.
- **FR-004**: A cover download MUST end within 5 seconds in total and MUST NOT read more than 2 MB;
  an image larger than 4096×4096 pixels, or not JPEG, PNG or GIF, counts as no cover.
- **FR-005**: When a book's answer has no cover link, or its cover can't be downloaded or shown,
  the cover area MUST show "no cover", and the book's result MUST be unaffected.
- **FR-006**: Covers MUST NOT delay showing a result, accepting a scan, or quitting.
- **FR-007**: A cover downloaded during a session MUST NOT be downloaded again during it while it
  is among the 100 most recent; failed downloads are not remembered.
- **FR-008**: mimir-cli MUST offer a command-line option to choose covers: automatic (the default,
  FR-001), on (as automatic, but also when `NO_COLOR` is set) or off. No setting forces a
  picture protocol the terminal doesn't report. The help MUST mention
  it (spec 003 FR-013), and spec 003's command-line contract MUST be updated to include it.
- **FR-009**: Argument mode, piped mode and the plain session (spec 003) MUST NOT change: no
  covers, no downloads, no terminal control codes.
- **FR-010**: Covers MUST NOT change any count, exit status or summary, or the order and text of
  result rows (beyond their shorter width while the cover area is shown).

### Key Entities

- **Cover**: the picture behind a book's cover link; for display only, kept in memory for the
  session and never stored.
- **Cover area**: the part of the session screen to the right of the results that shows the latest
  book's cover, "loading cover…" or "no cover".
- **Cover mode**: automatic, on or off, chosen on the command line.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: In a picture-capable terminal, scanning 20 books from the catalog with the cover
  server working normally, at least 19 covers appear within 2 seconds of their result.
- **SC-002**: The cover shown always belongs to the latest found book; checked by scanning books
  quickly in a row and by delaying one cover so it arrives after the next book is found.
- **SC-003**: Results appear as fast as without covers: spec 003's check of 20 scans at one per
  second still shows every result, in order, with covers on.
- **SC-004**: With the cover server unreachable, every scan still shows its result as fast as
  without covers, and the session never hangs.
- **SC-005**: The prompt appears and the first scan is accepted as fast as without covers, whatever
  the terminal answers, or doesn't, when asked what it supports.
- **SC-006**: In each case of User Story 2, the session's output is unchanged from spec 003 and no
  cover is downloaded.

## Out of Scope

- Drawing covers with block characters on terminals without a picture protocol.
- Covers in argument mode, piped mode or the plain session.
- A cover per result row, or browsing earlier covers.
- Storing covers on disk between sessions.
- Changes to mimir: covers come from the links its answers already carry.

## Dependencies

- **mimir-cli (spec 003)**: this feature extends its interactive session. Its code is on the
  `cli/1-lookups` to `cli/3-records` stack (PRs #134–#137), not yet on `trunk`; this feature stacks
  on top of it and merges after it.
- **Cover links** come from mimir's answers (spec 001 FR-008, and Open Library covers once spec
  005 ships). Books without one show "no cover".

## Assumptions

- One cover at a time, for the most recently found book, beside the list (confirmed by the owner,
  2026-12-13). It shows that the right book was recognised without crowding the list; a cover per
  row would push most results off a normal terminal.
- Covers are on by default when the terminal supports a picture protocol (confirmed by the owner,
  2026-12-13); the option turns them off, or on despite `NO_COLOR`.
- `NO_COLOR` turns covers off in automatic mode (decided by the owner, 2026-12-13).
- Cover links point to public image hosts (Google Books, Open Library). Downloading them tells
  those hosts which books are scanned in a session, including books mimir answers from its catalog
  without asking Google Books. This is accepted for a personal tool, and covers can be turned off.
- The sizes (18×12 cover area, 80×18 minimum terminal) are a starting point; the plan may adjust
  them once the layout is tried in a real terminal.
