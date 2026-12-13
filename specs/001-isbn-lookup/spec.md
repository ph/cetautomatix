# Feature Specification: Book Lookup by Barcode

**Feature Branch**: `worktree-001-isbn-lookup`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13)

**Input**: User description: "I am building an api that will receive an isbn number and the service
will look into an sql database if it exist, if it doesn't it will query google books, insert the
data in the db and return the information including a link to the cover page. If the service
already saw the item it will increment the count."

## User Scenarios & Testing *(mandatory)*

The caller is a program on the owner's machine that has a scanned barcode, or a typed ISBN, and
wants the item's details. The owner scans everything with a barcode scanner; on a book, the
barcode is the book's 13-digit ISBN. This feature looks up books only; other barcodes are
recognized and answered "not supported yet".

### User Story 1 - Look up a book the service has never seen (Priority: P1)

A caller sends an ISBN the service has not been asked about before. The service gets the book's
details from Google Books, keeps them in its own catalog, and returns them to the caller, including
a link to the cover image.

**Why this priority**: this is the core value. Without it the catalog never fills and nothing else
works.

**Independent Test**: with an empty catalog, look up a real ISBN. The answer carries the book's
details and cover link, and the catalog now holds that book with a lookup count of 1.

**Acceptance Scenarios**:

1. **Given** the catalog does not hold ISBN 9780141036144, **When** a caller sends its scanned barcode, **Then**
   the caller gets the book's title, authors and other details, a cover link, and a lookup count
   of 1, and the catalog now holds the book.
2. **Given** a book whose Google Books entry has no cover image, **When** a caller looks it up for
   the first time, **Then** the caller gets the details with no cover link, and this is not an
   error.

---

### User Story 2 - Look up a book the service already knows (Priority: P2)

A caller sends an ISBN the service has already seen. The service answers from its own catalog
without asking Google Books, and adds one to the number of times that book has been looked up.

**Why this priority**: repeat lookups are faster, keep working when Google Books is slow or
unavailable, and the count shows which books are asked for most. It depends on User Story 1 having
filled the catalog.

**Independent Test**: look up the same ISBN three times. All three answers carry the same details,
the counts are 1, 2 and 3, and Google Books was asked only once.

**Acceptance Scenarios**:

1. **Given** the catalog holds a book with a lookup count of 4, **When** a caller looks it up,
   **Then** the caller gets the stored details with a lookup count of 5, and Google Books is not
   asked.
2. **Given** the catalog holds a book under its 13-digit ISBN, **When** a caller looks it up with
   the equivalent 10-digit ISBN, **Then** the caller gets the same book and its count goes up by
   one; no second record is created.
3. **Given** Google Books is unavailable, **When** a caller looks up a book the catalog holds,
   **Then** the caller still gets the stored details and the count goes up by one.
4. **Given** a book the catalog does not hold, **When** two callers look it up at the same moment,
   **Then** the catalog ends up with one record for it, with a lookup count of 2.

---

### User Story 3 - Get a clear answer when a lookup can't succeed (Priority: P3)

A caller sends something that isn't a valid code, the barcode of something that isn't a book, an
ISBN no source knows, or a lookup while Google Books is unavailable. The caller gets an answer that says which of these happened, so it can
decide whether to fix its input, give up, or try again later.

**Why this priority**: callers can work without it, but they would have to guess why a lookup
failed. It matters most once the service is used by several callers.

**Independent Test**: send a malformed code, a DVD barcode, a valid but unknown ISBN, and a new
ISBN while Google Books is unreachable; each gets a different, documented answer and nothing is stored.

**Acceptance Scenarios**:

1. **Given** any state, **When** a caller sends "12345" or a barcode whose check digit is wrong,
   **Then** the caller is told the barcode is invalid, and Google Books is not asked.
2. **Given** any state, **When** a caller sends a valid barcode that is not a book, such as the
   12-digit barcode of a DVD or a 13-digit barcode not starting with 978 or 979, **Then** the
   caller is told this kind of item is not supported yet, Google Books is not asked, and nothing
   is stored.
3. **Given** an ISBN that is valid but unknown to Google Books, **When** a caller looks it up,
   **Then** the caller is told no book was found, and nothing is stored.
4. **Given** a book the catalog does not hold and Google Books unavailable or too slow, **When** a
   caller looks it up, **Then** the caller is told the lookup failed temporarily and can be
   retried, and nothing is stored.

---

### Edge Cases

- An ISBN written with hyphens or spaces (`978-0-14-103614-4`) is the same as without them.
- Some books carry a small 2- or 5-digit add-on barcode (usually the price) next to the main one,
  and some scanners send it along, giving 15 or 18 digits. The service uses only the first 13
  digits when they form a valid book barcode, and ignores the add-on.
- A 10-digit ISBN ending in `X` (for example `080442957X`) is valid.
- A 10-digit and a 13-digit ISBN for the same book are the same book.
- A 13-digit ISBN starting with 979 has no 10-digit equivalent; it is still valid.
- Google Books returns more than one match for an ISBN: the service uses the entry whose
  identifiers include the requested ISBN, and if several do, the first one.
- Google Books returns entries, but none of them lists the requested ISBN among its identifiers:
  this is "not found", and nothing is stored, so a wrong book never enters the catalog.
- Google Books refuses the request because a usage limit was reached: this is a temporary
  failure (FR-010).
- A request whose ISBN field is far longer than any ISBN (more than 32 characters) is rejected as
  invalid before any other work.
- Google Books returns a book with missing fields (no authors, no page count): the service stores
  and returns what exists, and leaves the rest empty.
- Google Books gives a cover link that is not secure (`http:`): the service returns it as `https:`.
- The catalog is unavailable: the caller is told the lookup failed temporarily, and nothing is
  counted.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The service MUST accept a lookup request that carries a single code: a scanned
  barcode (13-digit EAN or 12-digit UPC, optionally followed by a 2- or 5-digit add-on), or a
  typed ISBN of 10 or 13 digits with optional hyphens or spaces.
- **FR-002**: The service MUST reject a code with the wrong length, characters other than digits
  (and a final `X` or `x` for 10-digit ISBNs), or a wrong check digit, without contacting Google
  Books. Prefixes such as `ISBN ` are rejected.
- **FR-002a**: A valid 13-digit barcode starting with 978 or 979, or a valid 10-digit ISBN, is a
  book. Any other valid barcode MUST be answered "not supported yet", without contacting Google
  Books and without storing or counting anything.
- **FR-003**: The service MUST treat a 10-digit ISBN and its 13-digit equivalent as the same book.
- **FR-004**: When the catalog holds the requested book, the service MUST answer from the catalog
  and MUST NOT contact Google Books.
- **FR-005**: When the catalog does not hold the requested book, the service MUST get its details
  from Google Books, store them in the catalog, and then answer.
- **FR-006**: Every successful lookup MUST add exactly one to the book's lookup count, and a book
  stored for the first time MUST start at 1. Concurrent lookups MUST NOT lose counts or create
  duplicate records.
- **FR-007**: A successful answer MUST include: the 13-digit ISBN, the 10-digit ISBN when one
  exists, title, subtitle, authors, publisher, publication date, page count, language, a cover
  link when one exists, the lookup count after this lookup, and when the book was first seen.
  Fields the source doesn't provide are empty. The publication date is returned as the source gives
  it, which may be only a year or a year and month.
- **FR-008**: The cover link MUST be the image link Google Books gives for the matched entry,
  changed to `https` if needed. It is a thumbnail-sized image, and may be Google's own "image not
  available" picture.
- **FR-009**: When Google Books has no entry for the ISBN, the service MUST say no book was found
  and MUST NOT store anything.
- **FR-010**: When Google Books or the catalog cannot be reached, does not answer in time, or
  refuses because of a usage limit, the service MUST say the lookup failed temporarily and can be
  retried, and MUST NOT store a partial record or change any count. When the failure is the
  service's own fault, such as Google Books rejecting its credentials, the service MUST instead
  report an internal error.
- **FR-011**: The answers for invalid code, not supported yet, book not found, temporary failure
  and internal error MUST be distinct so a caller can tell them apart without reading free text.
- **FR-012**: The service MUST be open to any caller, with no credentials and no limit on the
  number of lookups. This is a minimum viable product that runs on the owner's own machine;
  access control and rate limiting are out of scope.
- **FR-014**: The service MUST accept requests only from the machine it runs on, so that running
  it without access control does not expose it to the local network or the internet.
- **FR-013**: The service MUST write one structured log line per lookup that shows the ISBN,
  whether the answer came from the catalog or from Google Books, and the outcome, so an operator
  can trace failures. Lookups are not stored in the catalog.

### Key Entities

- **Book**: one book in the catalog, identified by its 13-digit ISBN. Holds the 10-digit ISBN
  when one exists, the descriptive details listed in FR-007, the cover link, the lookup count, when
  it was first seen, and when it was last looked up.
- **Lookup**: one request from a caller for a barcode or ISBN. It ends in one of seven outcomes: answered
  from the catalog, answered after fetching from Google Books, rejected as invalid, not supported
  yet, not found, temporary failure, or internal error.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: At a steady 10 lookups per second, 95% of lookups for books already in the catalog
  are answered in under 300 milliseconds, measured from the moment the service receives the
  request to the moment it sends the answer.
- **SC-002**: When Google Books is working normally, 95% of first-time lookups are answered in
  under 3 seconds, measured the same way.
- **SC-003**: 100 lookups of the same new ISBN sent at the same moment leave exactly one record
  for it, with a lookup count of exactly 100.
- **SC-004**: While Google Books is unavailable, 100% of lookups for books already in the catalog
  still succeed.
- **SC-005**: 100% of invalid codes and non-book barcodes are answered without any request to
  Google Books.
- **SC-006**: Once a book is stored, later lookups for it never cause another request to Google
  Books. (Lookups for a new book that arrive at the same moment may each ask Google Books once.)

## Assumptions

- The catalog is the service's own SQL database, as the description says; which database and how
  it is hosted is decided in the plan.
- The service calls Google Books with the owner's own key, and refuses to start without one.
  Calls without a key share one daily limit with every other keyless caller and are often refused
  (a test on 2026-12-13 got "quota exceeded"); a key's free limit (about 1,000 requests a day)
  covers the expected volume of first-time lookups, tens to hundreds a day. (Corrected after
  approval: the approved text said a key was optional.)
- The MVP runs on the owner's own machine, together with its catalog. Deploying it to a server or
  the cloud is out of scope; doing so later needs access control and rate limiting first.
- Accepted risk: because there is no limit (FR-012), a script on the owner's machine that looks up
  many new ISBNs can use up the Google Books daily limit. Until the limit resets, lookups of new
  books fail temporarily (FR-010); books already in the catalog are still answered.
- Accepted risk: if Google Books returns wrong or incomplete details, they are stored for good,
  because this feature has no refresh, edit or delete. An operator fixes such a record by hand
  in the catalog.
- Stored details are never refreshed from Google Books in this feature; a book's details stay as
  they were when it was first looked up.
- The cover link is the one Google Books provides. The service does not copy or host cover images.
- The lookup count means the number of successful lookups: the first sets it to 1, and every
  later successful lookup adds 1, including retries from the same caller (owner's choice).
- A lookup that ends in "invalid", "not found" or "temporary failure" is not counted, and a
  "not found" result is not remembered: asking again asks Google Books again.
- Capturing the scans is out of scope: the scanner types into a program of the owner's choosing,
  which calls the service. Video games, DVDs, Blu-rays and other non-book items are a later
  feature, once a data source for their barcodes is chosen.
- Looking up several ISBNs in one request, searching by title or author, and editing or deleting
  catalog entries are out of scope.
- The lookup count is returned to the caller; there is no separate report of the most looked-up
  books in this feature.
- "First seen" and "last looked up" are additions to the owner's description; they cost nothing
  and help an operator.
