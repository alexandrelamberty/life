-- Feed entries (decision 0116): a shared table, synced as the entity "entry".
-- The server writes them from the feeds it reads; devices change only read
-- and starred. Old entries become tombstones after feeds.keep_days.
CREATE TABLE feed_entries (
  id        TEXT PRIMARY KEY,           -- ULID, made by the server
  feed_id   TEXT NOT NULL,              -- the feed item
  key       TEXT NOT NULL,              -- the feed's own ID for the entry
  url       TEXT NOT NULL DEFAULT '',
  title     TEXT NOT NULL DEFAULT '',
  author    TEXT NOT NULL DEFAULT '',
  published TEXT NOT NULL,              -- the feed's date, else first read
  updated   TEXT NOT NULL,
  summary   TEXT NOT NULL DEFAULT '',
  content   TEXT NOT NULL DEFAULT '',
  image     TEXT NOT NULL DEFAULT '',
  enclosure TEXT NOT NULL DEFAULT '',   -- JSON {url, type, length}, or ''
  read      INTEGER NOT NULL DEFAULT 0,
  starred   INTEGER NOT NULL DEFAULT 0,
  created   TEXT NOT NULL,              -- when the server first read it
  rev       INTEGER NOT NULL DEFAULT 0,
  deleted   INTEGER NOT NULL DEFAULT 0,
  UNIQUE (feed_id, key)
);
CREATE INDEX feed_entries_feed ON feed_entries(feed_id, deleted, published);
CREATE INDEX feed_entries_unread ON feed_entries(deleted, read, published);
CREATE INDEX feed_entries_rev ON feed_entries(rev);
