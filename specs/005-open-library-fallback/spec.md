# Feature Specification: Find Books Missing from Google Books in Open Library

**Feature Branch**: `worktree-005-open-library`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13; FR-013 amended at the owner's request, 2026-12-13)

**Input**: User description: "When Google Books has no entry for a scanned ISBN, mimir should look
the book up in Open Library before answering not found, so books missing from Google Books (for
example French comics like ISBN 9782014002003, "Le meilleur d'Astérix et Obélix – Idéfix") are
still found, catalogued and counted."

## Context

mimir (spec 001) looks up a scanned ISBN in its local catalog and, for a book it hasn't seen,
in Google Books. When Google Books has no entry, mimir answers "book not found" and stores
nothing.

Some real books are missing from Google Books. ISBN 9782014002003 has a valid check digit, and
Google Books returns no result for it (by ISBN-13, by ISBN-10 or as plain text), but Open Library
has an edition for it: *Le meilleur d’Asterix et Obelix - Idéfix*, Editions Albert René, 2015.
Today scanning that book gives "book not found", so it can't be catalogued or counted.

This feature adds Open Library as a second source, used only when Google Books has no entry.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A book missing from Google Books is still found (Priority: P1)

The owner scans a book that Google Books doesn't know but Open Library does. mimir answers with
the book's details from Open Library, stores it in the catalog with a count of 1, and says the
answer came from Open Library.

**Why this priority**: this is the whole point of the feature: books that are "not found" today
become catalogued and counted.

**Independent Test**: against a stand-in Open Library that serves a copy of the real edition
record for 9782014002003, with the catalog empty, look it up. The answer is a book whose title is
exactly `Le meilleur d’Asterix et Obelix - Idéfix` (with Open Library's curly apostrophe),
publisher `Editions Albert René`, publication date `2015`, origin Open Library, lookup count 1.
SC-001 is the same check against the real Open Library.

**Acceptance Scenarios**:

1. **Given** a book that is not in the catalog, that Google Books has no entry for and that Open
   Library has, **When** it is looked up, **Then** the answer is the book with the details Open
   Library gives, a lookup count of 1, and its origin given as Open Library.
2. **Given** a book stored from Open Library, **When** it is looked up again, **Then** the answer
   comes from the catalog with the count increased by one, and neither Google Books nor Open
   Library is contacted.
3. **Given** a book that neither Google Books nor Open Library has, **When** it is looked up,
   **Then** the answer is "book not found" and nothing is stored, as today.
4. **Given** a book that Google Books has, **When** it is looked up, **Then** the answer comes from
   Google Books as today, and Open Library is not contacted.

---

### User Story 2 - Open Library trouble is reported honestly (Priority: P2)

When Google Books has no entry and Open Library can't be reached, answers too slowly, refuses
because of its usage limits, or answers with something mimir can't use, mimir says the lookup
failed temporarily, not that the book doesn't exist.

**Why this priority**: answering "not found" when the second source simply didn't answer would
hide books that exist. It matters less than US1 because it only happens when Open Library is
having trouble.

**Independent Test**: with the stand-in Open Library unreachable, look up a book Google Books
doesn't know. The answer is "temporarily unavailable", and nothing is stored or counted.

**Acceptance Scenarios**:

1. **Given** Google Books has no entry and Open Library cannot be reached, doesn't answer in time
   or refuses because of a usage limit, **When** the book is looked up, **Then** the answer is
   "temporarily unavailable" and nothing is stored or counted.
2. **Given** Google Books has no entry and Open Library answers with something unusable (an
   unexpected answer, a malformed record, or an edition with no title), **When** the book is
   looked up, **Then** the answer is "temporarily unavailable" and nothing is stored or counted.
3. **Given** Google Books itself is unavailable, **When** a new book is looked up, **Then** the
   answer is "temporarily unavailable", as today, and Open Library is not contacted.

---

### Edge Cases

- **No entry**: Open Library has no edition for the ISBN, or the edition it had was deleted. If
  Open Library says an edition has moved to another record, mimir follows that once.
- **The edition doesn't list the scanned ISBN**: if the edition lists ISBNs and neither the
  scanned ISBN-13 nor its ISBN-10 is among them, it is treated as no entry, so mimir never stores
  another book under the scanned ISBN. An edition that lists no ISBN at all is accepted, since
  Open Library found it by that ISBN. The ISBNs stored and answered are always the scanned code's
  (as today), never Open Library's.
- **Some details missing** (for example no page count or language, as for 9782014002003): the
  book is stored and returned with them empty, or zero for the page count, as for Google Books
  (spec 001 FR-007).
- **Authors**: taken from the edition when it lists them; otherwise from the first work the
  edition belongs to. Their order is kept, duplicates are dropped, and at most 10 are fetched. If
  some author names can't be fetched in time, the names that were fetched are kept; if none were,
  the book is returned with no authors rather than not at all.
- **Language**: given in the same two-letter form as Google Books (for example `fr`). A language
  with no two-letter form is left empty.
- **Cover**: when the edition has a cover image, a medium-sized link to it is returned over
  `https`; otherwise the cover link is empty. mimir never returns a link to a blank placeholder.
- **Publication date**: passed through as Open Library gives it, which may be free text (for
  example `2015` or `Mar 05, 2015`).
- **Many lookups of the same new book at the same moment**: they share one Open Library lookup,
  so Open Library's usage limits aren't hit and the result is exactly one record with the full
  count (spec 001 SC-003).
- **A 10-digit ISBN** whose 13-digit form Open Library knows: found, the same as the 13-digit
  form (spec 001 FR-003).
- **Invalid codes and non-book barcodes**: rejected before any source is contacted, as today.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When the catalog doesn't hold a valid ISBN and Google Books answers that it has no
  entry for it, mimir MUST look the ISBN up in Open Library before answering.
- **FR-002**: mimir MUST NOT contact Open Library when the catalog holds the book, when Google
  Books has the book, when Google Books is unavailable or refuses mimir's credentials, or when the
  code is invalid or not a book.
- **FR-003**: When Open Library has a usable edition for the ISBN, mimir MUST store the book in
  the catalog with a lookup count of 1 and answer with it, following the same counting and
  no-duplicate rules as books from Google Books (spec 001 FR-006).
- **FR-004**: A book from Open Library MUST be answered with the same fields as any book (spec
  001 FR-007), filled as the edge cases above describe: the scanned ISBN-13 and its ISBN-10;
  title; subtitle; authors' names; publisher (the first listed); publication date as given; page
  count; language; cover link; lookup count; first seen. Details Open Library doesn't give MUST be
  empty, or zero for the page count.
- **FR-005**: An edition with no title MUST be treated as unusable and answered "temporarily
  unavailable" (US2 scenario 2), not stored: it is a data problem on Open Library's side, not
  proof that the book doesn't exist, so the owner should not be told it doesn't exist.
- **FR-006**: An answer for which mimir fetched the book from Open Library MUST give its origin as
  Open Library, distinct from the catalog and from Google Books. This includes lookups that arrive
  at the same moment and share the fetch, as Google Books answers do today. The catalog does not
  record a book's origin; later answers say "catalog", and the origin of a stored book is visible
  only in the log.
- **FR-007**: When Open Library has no entry for the ISBN (see edge cases), mimir MUST answer
  "book not found" and store nothing.
- **FR-008**: When Open Library cannot be reached, doesn't answer in time, refuses because of a
  usage limit, or answers with something unusable, mimir MUST answer "temporarily unavailable"
  and MUST NOT store a record or change any count.
- **FR-009**: Lookups of the same ISBN that need Open Library at the same moment MUST share a
  single Open Library lookup.
- **FR-010**: A lookup MUST always answer within 8 seconds of mimir receiving it, however slow
  Google Books and Open Library are. Finding the edition has its own time limit within that, and
  author names are given up first, as the edge cases describe, before the edition is.
- **FR-011**: The machine-readable description of mimir's lookup (spec 004) and the client
  generated from it MUST be updated:
  - the origin gains a third value meaning "just fetched from Open Library";
  - the descriptions that name only Google Books (book not found, temporarily unavailable,
    publication date, cover link, the service summary) MUST name both sources;
  - the check that every origin value occurs in answers (spec 004 SC-003) MUST cover the new
    value.
  Adding a value is a compatible change: callers that don't know it still get a valid answer.
- **FR-012**: mimir's log line for each lookup (spec 001 FR-013) MUST say whether Open Library was
  tried and, if so, its outcome: found, no entry, or unavailable.
- **FR-013**: mimir MUST send Open Library only requests for the scanned ISBN's edition and that
  edition's work and authors. It MUST NOT send credentials. It MUST identify itself by the
  project name and, only when the owner has configured one, a contact address. A contact address
  is a setting outside the repository, is never written to logs, and raises how often mimir may
  ask Open Library (see Assumptions). Without one, mimir sends no personal details.

### Changes to earlier specs

This feature amends spec 001 and spec 004 as follows; the other requirements stand.

- **Spec 001 FR-005**: details come from Google Books or, when it has no entry, from Open Library.
- **Spec 001 FR-008**: the cover link is Google's image link, or Open Library's for books found
  there (edge cases above).
- **Spec 001 FR-009**: "book not found" now means neither source has an entry.
- **Spec 001 FR-013**: the log line also says whether Open Library was tried (FR-012 above).
- **Spec 001 Lookup outcomes**: a successful answer may also come from Open Library.
- **Spec 001 SC-005 and SC-006** apply to Open Library as well: no Open Library request for
  invalid codes, non-books or stored books.
- **Spec 004**: the description and generated client change as FR-011 says.

### Key Entities

- **Book origin**: where an answer came from: the catalog, Google Books, or (new) Open Library.
- **Book**: unchanged; a book from Open Library is stored and counted like any other. No origin is
  stored with it.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: ISBN 9782014002003, "not found" today, is found from the real Open Library, stored
  and counted; scanning it again gives the catalog answer with the count increased by one.
- **SC-002**: When both sources are working normally, 95% of lookups that fall back to Open Library
  are answered within 6 seconds.
- **SC-003**: No lookup ever takes longer than 8 seconds, even when a source is slow or silent, so
  a scanning tool that waits 10 seconds (spec 003) always gets an answer.
- **SC-004**: First-time lookups of books Google Books has are no slower than today: 95% within 3
  seconds (spec 001 SC-002).
- **SC-005**: While Open Library is down, 100% of lookups for books in the catalog or in Google
  Books still succeed.
- **SC-006**: While Open Library is down, no book Google Books lacks is reported as "book not
  found"; each is reported as "temporarily unavailable".
- **SC-007**: 100 lookups of a new book found only in Open Library, sent at the same moment, leave
  exactly one record with a count of 100, and cause at most one Open Library edition lookup.
- **SC-008**: Requests to Open Library happen only in the cases FR-001 allows (FR-002); verified by
  looking up an invalid code, a non-book, a stored book and a Google Books book with no Open
  Library request recorded.

## Out of Scope

- Filling in details missing from Google Books records with Open Library's.
- Searching Open Library by title or by anything but ISBN.
- Re-fetching or updating stored books from either source.
- Trying Open Library when Google Books is unavailable or out of quota (see Assumptions).

## Dependencies

- **mimir-cli (spec 003)** shows "new" for a first-time book by checking that the origin is Google
  Books. It MUST instead show "new" whenever the origin is not the catalog, so that Open Library
  answers, and any future source, show as new. Whichever of the two features merges second makes
  that change.

## Assumptions

- Open Library is used only as a fallback: Google Books stays the first source because its records
  are usually more complete (page count, language and cover are often missing from Open Library
  editions).
- When Google Books is temporarily unavailable, mimir keeps answering "temporarily unavailable"
  without trying Open Library (confirmed by the owner, 2026-12-13). Since stored books are never
  re-fetched, a thinner Open Library record stored during a Google Books outage would stay thin
  for good, while a retry usually reaches Google Books. One accepted cost: when Google Books
  refuses because the daily quota is used up, retries fail until the quota resets. Falling back in
  that case could be a later feature.
- Open Library is free and needs no account or key. It limits how often a client may ask: about
  once a second without a contact address, about three times a second with one. One person
  scanning books stays within either, and FR-009 covers bursts of the same book. The owner chose
  to allow an optional contact address (2026-12-13), accepting that Open Library then sees it
  alongside the ISBNs looked up.
- The 10-second limit of mimir-cli (spec 003) is the tightest wait among mimir's callers, which is
  why FR-010 and SC-003 cap a lookup at 8 seconds.
