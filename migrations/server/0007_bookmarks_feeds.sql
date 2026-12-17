-- Shared (section 6). Bookmarks and feeds are item types (decision 0112).
-- SQLite cannot change a CHECK constraint in place, so items is rebuilt:
-- the same columns in the same order, the data copied, the indexes made
-- again. Nothing references items, so it can be dropped with foreign keys on.
CREATE TABLE items_new (
  id            TEXT PRIMARY KEY,          -- ULID
  collection_id TEXT NOT NULL REFERENCES collections(id),
  type          TEXT NOT NULL CHECK (type IN ('memo','note','project','idea','article','bookmark','feed')),
  title         TEXT NOT NULL DEFAULT '',
  tags          TEXT NOT NULL DEFAULT '[]',
  links         TEXT NOT NULL DEFAULT '[]',
  pinned        INTEGER NOT NULL DEFAULT 0,
  archived      INTEGER NOT NULL DEFAULT 0,
  meta          TEXT NOT NULL DEFAULT '{}', -- type-specific fields
  extra         TEXT NOT NULL DEFAULT '{}', -- unknown frontmatter keys
  body          TEXT NOT NULL DEFAULT '',   -- Markdown, no frontmatter
  schema_ver    INTEGER NOT NULL DEFAULT 1,
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0
);
INSERT INTO items_new (id, collection_id, type, title, tags, links, pinned, archived, meta, extra, body,
                       schema_ver, created, updated, rev, deleted)
  SELECT id, collection_id, type, title, tags, links, pinned, archived, meta, extra, body,
         schema_ver, created, updated, rev, deleted FROM items;
DROP TABLE items;
ALTER TABLE items_new RENAME TO items;
CREATE INDEX items_type ON items(type, archived, updated);
CREATE INDEX items_collection ON items(collection_id);
