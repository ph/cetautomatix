CREATE TABLE IF NOT EXISTS books (
    isbn13         TEXT PRIMARY KEY,
    isbn10         TEXT NOT NULL DEFAULT '',
    title          TEXT NOT NULL DEFAULT '',
    subtitle       TEXT NOT NULL DEFAULT '',
    authors        TEXT NOT NULL DEFAULT '[]', -- JSON array of strings
    publisher      TEXT NOT NULL DEFAULT '',
    published_date TEXT NOT NULL DEFAULT '',   -- as given by the source
    page_count     INTEGER NOT NULL DEFAULT 0, -- 0 when unknown
    language       TEXT NOT NULL DEFAULT '',
    cover_url      TEXT NOT NULL DEFAULT '',   -- https only; empty when none
    lookup_count   INTEGER NOT NULL CHECK (lookup_count >= 1),
    first_seen     TEXT NOT NULL,              -- UTC, RFC 3339
    last_looked_up TEXT NOT NULL               -- UTC, RFC 3339
);
