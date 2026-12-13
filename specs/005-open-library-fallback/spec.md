# Feature Specification: Find Books Missing from Google Books in Open Library

**Feature Branch**: `worktree-005-open-library`

**Created**: 2026-12-13

**Status**: Draft

**Input**: User description: "When Google Books has no entry for a scanned ISBN, mimir should look
the book up in Open Library before answering not found, so books missing from Google Books (for
example French comics like ISBN 9782014002003, "Le meilleur d'Astérix et Obélix – Idéfix") are
still found, catalogued and counted."

## Context

mimir (spec 001) looks up a scanned ISBN in its local catalog and, for a book it hasn't seen,
in Google Books. When Google Books has no entry, mimir answers "book not found" and stores
nothing.

Some real books are missing from Google Books. ISBN 9782014002003 (*Le meilleur d'Astérix et
Obélix – Idéfix*, Éditions Albert René, 2015) has a valid check digit, and Google Books returns
no result for it by ISBN-13, ISBN-10 or plain text, but Open Library has an entry for it. Today
scanning that book gives "book not found", so it can't be catalogued or counted.

This feature adds Open Library as a second source, used only when Google Books has no entry.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - A book missing from Google Books is still found (Priority: P1)

The owner scans a book that Google Books doesn't know but Open Library does. mimir answers with
the book's details from Open Library, stores it in the catalog with a count of 1, and says the
answer came from Open Library.

**Why this priority**: this is the whole point of the feature: books that are "not found" today
become catalogued and counted.

**Independent Test**: with the catalog empty, look up 9782014002003. The answer is a book titled
"Le meilleur d'Asterix et Obelix - Idéfix" (as Open Library spells it), from Open Library, with
a lookup count of 1.

**Acceptance Scenarios**:

1. **Given** a book that is not in the catalog, that Google Books has no entry for and that Open
   Library has, **When** it is looked up, **Then** the answer is the book, with the details Open
   Library gives, a lookup count of 1, and the answer marked as coming from Open Library.
2. **Given** a book stored from Open Library, **When** it is looked up again, **Then** the answer
   comes from the catalog with the count increased by one, and neither Google Books nor Open
   Library is contacted.
3. **Given** a book that neither Google Books nor Open Library has, **When** it is looked up,
   **Then** the answer is "book not found" and nothing is stored, as today.
4. **Given** a book that Google Books has, **When** it is looked up, **Then** the answer comes from
   Google Books as today, and Open Library is not contacted.

---

### User Story 2 - Open Library trouble is reported honestly (Priority: P2)

When Google Books has no entry and Open Library can't be reached, answers too slowly, or answers
with something mimir can't use, mimir says the lookup failed temporarily, not that the book
doesn't exist, so the owner knows a retry may work.

**Why this priority**: answering "not found" when the second source simply didn't answer would
hide books that exist. It matters less than US1 because it only happens when Open Library is
having trouble.

**Independent Test**: with Open Library unreachable, look up a book Google Books doesn't know.
The answer is "temporarily unavailable", and nothing is stored or counted.

**Acceptance Scenarios**:

1. **Given** Google Books has no entry and Open Library cannot be reached or doesn't answer in
   time, **When** the book is looked up, **Then** the answer is "temporarily unavailable" and
   nothing is stored or counted.
2. **Given** Google Books has no entry and Open Library answers with something unusable (an
   unexpected status, a malformed answer, or an entry with no title), **When** the book is looked
   up, **Then** the answer is "temporarily unavailable" and nothing is stored or counted.
3. **Given** Google Books itself is unavailable, **When** a new book is looked up, **Then** the
   answer is "temporarily unavailable", as today, and Open Library is not contacted.

---

### Edge Cases

- **Open Library gives only some details** (for example a title and publisher but no authors or
  page count): the book is stored and returned with the missing details empty, as for Google
  Books (spec 001 FR-007).
- **Authors are not on the edition** but on the work it belongs to: the authors' names are still
  returned when Open Library links them. If finding them fails or takes too long, the book is
  returned with no authors rather than not at all.
- **The same new book is looked up many times at the same moment**: exactly one record, with the
  full count, as for Google Books (spec 001 SC-003).
- **A 10-digit ISBN** whose 13-digit form Open Library knows: found, the same as the 13-digit
  form (spec 001 FR-003).
- **Open Library's entry lists a different ISBN** than the one asked for: treated as no entry, so
  mimir never stores another book under the scanned ISBN.
- **Cover**: when Open Library has a cover image for the edition, its link is returned over
  `https`; otherwise the cover link is empty.
- **Invalid codes and non-book barcodes**: rejected before any source is contacted, as today.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: When the catalog doesn't hold a valid ISBN and Google Books answers that it has no
  entry for it, mimir MUST look the ISBN up in Open Library before answering.
- **FR-002**: mimir MUST NOT contact Open Library when the catalog holds the book, when Google
  Books has the book, when Google Books is unavailable or refuses mimir's credentials, or when the
  code is invalid or not a book.
- **FR-003**: When Open Library has an entry for the ISBN, mimir MUST store the book in the
  catalog with a lookup count of 1 and answer with it, following the same counting and
  no-duplicate rules as books from Google Books (spec 001 FR-006).
- **FR-004**: A book from Open Library MUST be answered with the same fields as any book (spec
  001 FR-007): the 13-digit ISBN; the 10-digit ISBN when one exists; title; subtitle; authors'
  names; publisher (the first one listed); publication date as Open Library gives it; page count;
  language; a cover link when one exists; the lookup count; and when it was first seen. Details
  Open Library doesn't give MUST be empty, or zero for the page count.
- **FR-005**: An entry with no title MUST be treated as unusable (US2 scenario 2), not stored.
- **FR-006**: The first answer for a book found in Open Library MUST say it came from Open
  Library, distinct from the catalog and from Google Books. Later answers for that book say they
  came from the catalog, as for every stored book.
- **FR-007**: When Open Library has no entry for the ISBN, mimir MUST answer "book not found" and
  store nothing.
- **FR-008**: When Open Library cannot be reached, does not answer in time, or answers with
  something unusable, mimir MUST answer "temporarily unavailable" and MUST NOT store a record or
  change any count.
- **FR-009**: The machine-readable description of mimir's lookup (spec 004) MUST include the new
  "came from Open Library" value, and the generated client MUST be regenerated from it, so callers
  can tell the three origins apart.
- **FR-010**: mimir's log line for each lookup (spec 001 FR-013) MUST show when the answer came
  from Open Library, and when Open Library was tried and had no entry or failed.
- **FR-011**: mimir MUST NOT send Open Library anything but the ISBN it looks up and the
  follow-up requests needed for that book's authors. It MUST NOT send credentials, and MUST
  identify itself to Open Library by the project name only, with no personal contact details.

### Key Entities

- **Book source**: where an answer came from: the catalog, Google Books, or (new) Open Library.
- **Book**: unchanged. A book from Open Library is stored and counted like any other.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: ISBN 9782014002003, which is "not found" today, is found, stored and counted, and
  scanning it again gives the catalog answer with the count increased by one.
- **SC-002**: When both sources are working normally, 95% of lookups that fall back to Open
  Library are answered within 6 seconds, and no lookup takes longer than 8 seconds, so a scanning
  tool that waits 10 seconds always gets an answer.
- **SC-003**: First-time lookups of books Google Books has are no slower than today: 95% within 3
  seconds (spec 001 SC-002).
- **SC-004**: While Open Library is down, 100% of lookups for books in the catalog or in Google
  Books still succeed, and no book Google Books lacks is reported as "not found".
- **SC-005**: 100% of invalid codes, non-book barcodes, catalog books and books Google Books has
  are answered without any request to Open Library.

## Dependencies

- **mimir-cli (spec 003)** shows "new" for a first-time book by checking that the answer came from
  Google Books. Once this feature ships, it MUST also show "new" for answers from Open Library;
  otherwise such books would be shown as already in the catalog. Whichever of the two features
  merges second makes that change.

## Assumptions

- Open Library is used only as a fallback: Google Books stays the first source because its
  records are usually more complete (page count, language and cover are often missing from Open
  Library editions).
- When Google Books is temporarily unavailable, mimir keeps answering "temporarily unavailable"
  without trying Open Library. A retry then reaches Google Books, which keeps catalog records as
  complete as possible. Falling back in that case too could be a later feature.
- Open Library is free and needs no account or key; its public lookup by ISBN is enough. mimir's
  usage (a person scanning books) is far below any fair-use limit.
- Books already stored are never re-fetched or updated from either source.
- The 10-second limit of mimir-cli (spec 003) is the tightest wait among mimir's callers, which is
  why SC-002 caps a lookup at 8 seconds.
