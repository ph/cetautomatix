# Feature Specification: Search the Book Catalog in a Browser

**Feature Branch**: `worktree-007-catalog-search`

**Created**: 2026-12-13

**Status**: Approved (owner, 2026-12-13, after an independent review and with the extras dropped)

**Input**: User description: "Create a UI to search the database of books, I want to be able to
search, and its a read only view, no authentication."

## Definitions

- **Catalog**: the books mimir has stored, one record per ISBN, each created by a successful
  lookup (spec 001, spec 005). A record holds the ISBN-13 and ISBN-10, title, subtitle, authors,
  publisher, publication date, page count, language, cover link, lookup count, and the times it
  was first and last looked up.
- **Search page**: the page this feature adds. mimir serves it on its own address, on the
  computer mimir runs on, and the owner opens it in a web browser there. It only reads: it never
  adds, changes, counts or removes anything.
- **Query**: the text typed into the search page's single search box.
- **ISBN query**: a query that, once spaces and hyphens are removed, is a valid ISBN-13 or
  ISBN-10 by the rules mimir already uses for scanned codes (spec 001 FR-002a, check digit
  included). Every other query, including a 13-digit number with a wrong check digit or an ISBN
  mixed with words, is a **text query**.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Find a book in the catalog (Priority: P1)

The owner has scanned a few hundred books and wants to know whether a given book is already
catalogued, or which of their books are by a given author. They open the search page in a
browser, type part of a title, an author's name, a publisher or an ISBN, and see the matching
books, each with its cover, title, authors and how many times it was looked up.

**Why this priority**: answering "do I have this book?" is the reason for the page. Without
search there is no feature.

**Independent Test**: with a catalog holding known books, type a word from one title, an
author's surname, and an ISBN in turn, and check that each shows exactly the expected books.

**Acceptance Scenarios**:

1. **Given** the catalog holds "Le meilleur d’Asterix et Obelix - Idéfix" by René Goscinny and
   Albert Uderzo, **When** the owner types `idefix` (no accent, lower case), **Then** that book
   is listed.
2. **Given** the same catalog, **When** the owner types `goscinny`, **Then** every book listing
   René Goscinny among its authors is listed, and no other book.
3. **Given** the same catalog, **When** the owner types `9782014002003`, `2014002002` or
   `978-2-01-400200-3`, **Then** that book, and only that book, is listed.
4. **Given** a query of several words such as `asterix uderzo`, **When** it is typed, **Then**
   only books matching every word (in any of the searched details) are listed.
5. **Given** a query that matches nothing, **When** it is typed, **Then** the page says that no
   book matches, and shows the query.
6. **Given** an empty search box, **When** the page opens, **Then** it shows how many books the
   catalog holds and invites a search; it lists no books.
7. **Given** a query matching more than 100 books, **When** it is typed, **Then** the 100 most
   recently looked up are listed, with the total number of matches and a suggestion to narrow
   the search.

---

### Edge Cases

- **Empty catalog**: the page says the catalog is empty and that scanning books fills it.
- **Book details**: each listed book shows the details in FR-003; there is no separate details
  view, so details not listed there (page count, language, lookup times) are not shown.
- **Accents and case**: matching ignores letter case and accents in both the query and the book
  details, so `asterix` finds "Astérix" and `ASTÉRIX` finds "Asterix". Typographic apostrophes
  and straight ones match each other (`d'asterix` finds "d’Asterix").
- **ISBN forms**: an ISBN query typed with or without hyphens or spaces (`978 2 01 400200 3`), as
  13 or as 10 characters (with an `X` in either case), finds the book by either of its ISBNs. A
  partial ISBN, a number with a wrong check digit, or an ISBN with other words is a text query:
  its digits match parts of ISBNs like any other word.
- **Very long or odd queries**: a query longer than 200 characters is cut to 200 characters, and
  the page says so. Characters that have a meaning in search syntaxes, such as `%`, `_`, `*`,
  `"` or `\`, are matched literally.
- **Text from the sources**: titles, authors and other details come from Google Books and Open
  Library. They are always shown as plain text, so markup or scripts inside them are never
  interpreted by the browser.
- **Books added while the page is open**: a new search or reloading the page includes them. The
  page does not need to update by itself.
- **mimir stopped while the page is open, or catalog unreadable**: the next search says the
  catalog can't be reached right now and that retrying later may work. It never shows "no book
  matches" in that case. (With mimir stopped, the page can't be opened at all, as with any
  stopped service.)
- **Cover that fails to load or is missing**: a neutral placeholder is shown instead, and the rest
  of the page is unaffected.
- **Other web pages**: a page from another site open in the same browser can't read search
  results or book details, and can't make mimir look up or count a book.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: For a text query, the search page MUST list the catalog books in which every word
  of the query (words are separated by spaces) is found, ignoring case and accents, in at least
  one of title, subtitle, authors, publisher, ISBN-13 or ISBN-10. A word may match part of a
  detail (`gosc` finds Goscinny).
- **FR-002**: For an ISBN query (see Definitions), the search page MUST list exactly the book
  whose ISBN-13 is that ISBN's 13-digit form, or no book.
- **FR-003**: Each listed book MUST show its cover (or a placeholder), title, subtitle when it has
  one, authors, publisher, publication date, ISBN-13 and lookup count. Unknown details are left
  out rather than shown as blank or zero.
- **FR-004**: The results MUST update 300 ms after the owner's last keystroke, with no button to
  press, and immediately on the Enter key.
- **FR-005**: With an empty query, the page MUST list no books and MUST show the total number of
  books in the catalog. With a query, it MUST show how many books match.
- **FR-006**: Matching books MUST be listed most recently looked up first, ties broken by ISBN-13,
  and at most 100 MUST be listed. When more match, the page MUST say how many match in total and
  suggest narrowing the search.
- **FR-007**: The search page MUST be read-only. Opening it or searching MUST NOT add, change or remove any catalog record, and MUST NOT change any lookup count or
  lookup time. There MUST be no control that edits, deletes or triggers a lookup.
- **FR-008**: The search page MUST NOT ask for any sign-in. It MUST be reachable only from the
  computer mimir runs on, as mimir itself is (spec 001 FR-014), because it has no access control.
- **FR-009**: Because a browser can be made to call addresses on its own computer by any web page,
  mimir MUST, for every request it serves (the search page, searches, book details and the
  existing lookups):
  - refuse a request that names any host other than `localhost`, `127.0.0.1` or `[::1]` (with
    mimir's port);
  - refuse a request that the browser marks as sent on behalf of another site;
  - never allow another site's page to read its answers.

  Tools that aren't browsers, such as mimir-cli, are unaffected.
- **FR-010**: All text from the catalog MUST be displayed as plain text; markup in book details
  MUST never be interpreted.
- **FR-011**: When the catalog can't be reached or read, the page MUST say so plainly and suggest
  retrying; it MUST NOT present that as "no book matches".
- **FR-012**: Every search, answered or failed, MUST produce one log line
  in mimir's logs with its outcome, the number of matches, how long it took and,
  on failure, the reason. No log line may contain the query text, including inside a logged
  address, because it may be personal.
- **FR-013**: Covers MUST be loaded only from `https` links, and the requests for them MUST NOT
  tell the cover's site which page asked (no referrer), so the query never reaches Google Books or
  Open Library.
- **FR-014**: Searching MUST NOT make a lookup fail or answer more slowly than spec 001 and
  spec 005 allow, even while searches run at the same time as scans.

### Key Entities

- **Book record** (existing, spec 001): one per ISBN-13, with the details listed under
  Definitions. This feature reads it and never writes it.
- **Search**: a query (possibly empty) and the books it lists. It exists only in the page;
  nothing about it is stored.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: With a catalog of 10,000 books, 95% of searches show their first results within
  1 second of the owner stopping typing.
- **SC-002**: For a set of 20 test queries over a known catalog (titles, partial words, accented
  and unaccented, authors, publishers, ISBN-13, ISBN-10, hyphenated ISBNs, words in two different
  details), every query lists exactly the expected books.
- **SC-003**: After any sequence of searches, every catalog record,
  lookup count and lookup time is byte-for-byte unchanged.
- **SC-004**: From a computer other than the one mimir runs on, the search page can't be opened.
  A page from another site, open in the owner's browser, can neither read a search result nor
  cause a lookup or a count change, including through a host name that points at 127.0.0.1.
- **SC-005**: A book whose title contains markup such as `<script>` or `<b>` is shown with those
  characters as text, and nothing runs or changes style.
- **SC-006**: From opening the page, typing one query and taking no other action shows whether a
  given book is catalogued.
- **SC-007**: In a page already open, after mimir is stopped, the next search shows the "can't
  reach the catalog" message, never "no book matches", within 5 seconds.
- **SC-008**: While a book with a cover is shown after a search, the request to the cover's site
  carries neither the query nor any address of the search page.
- **SC-009**: While a script runs 10 searches a second over a 10,000-book catalog, lookups still
  meet spec 001's time limits and none fails.

## Assumptions

- **Who uses it**: the owner, on the computer where mimir runs, in a recent desktop browser. No one
  else needs access, so there are no accounts and no sign-in, as the owner asked.
- **Where it runs**: mimir serves it, under the same "this computer only" rule that keeps mimir
  safe without access control.
- **Covers**: cover pictures load from the links Google Books and Open Library gave, so the
  browser contacts those sites when showing a book with a cover, as mimir-cli already does. They
  learn which cover is shown, never the query (FR-013).
- **Catalog size**: up to about 10,000 books, a large personal library. Larger catalogs still
  work, but SC-001 is only promised up to that size.
- **Languages**: the page is in English; book details are shown as stored, in whatever language
  the sources gave.
- **Fresh data**: results reflect the catalog when each search runs.

## Out of Scope

- Editing, deleting, importing or exporting books, and scanning or looking up books from the page
  (scanning stays with mimir-cli).
- Reaching the page from another device, a phone, or the internet: that would need access control.
- Updating results by itself while the page sits open.
- Dropped at approval (owner, 2026-12-13) as beyond the request: a separate details view for a
  book, choosing the order of results, showing results page by page, keeping the search in the
  page's address for reload and bookmarks, and keyboard-only use as a requirement.

## Dependencies

- Spec 001 (mimir and its catalog) and spec 005 (books from Open Library) define the records
  shown.
- Spec 004: if this feature adds anything to mimir's machine-readable API description, that
  description stays the source of truth and its checks keep passing.
- Constitution 1.5.0: a web user interface follows the frontend rule, and its gates join
  `scripts/check` in the change that adds it.
