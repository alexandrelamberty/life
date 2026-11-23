-- Shared tables (section 6). Keep identical in migrations/server and
-- migrations/client; TestSharedSchemaIdentical enforces it.

CREATE TABLE collections (
  id            TEXT PRIMARY KEY,          -- ULID
  kind          TEXT NOT NULL CHECK (kind IN ('calendar','addressbook','notebook')),
  slug          TEXT NOT NULL,             -- URL segment under /dav/<kind>s/me/
  display_name  TEXT NOT NULL,
  description   TEXT,
  color         TEXT,                      -- #RRGGBB
  components    TEXT,                      -- JSON: ["VEVENT","VTODO","VJOURNAL"] for calendars
  props         TEXT NOT NULL DEFAULT '{}',-- other DAV properties, kept verbatim
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0,
  UNIQUE (kind, slug)                      -- slugs are unique per kind (decision 0004)
);

CREATE TABLE items (
  id            TEXT PRIMARY KEY,          -- ULID
  collection_id TEXT NOT NULL REFERENCES collections(id),
  type          TEXT NOT NULL CHECK (type IN ('memo','note','project','idea','article')),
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
CREATE INDEX items_type ON items(type, archived, updated);

CREATE TABLE dav_objects (
  id            TEXT PRIMARY KEY,          -- internal ULID
  collection_id TEXT NOT NULL REFERENCES collections(id),
  href          TEXT NOT NULL,             -- resource name, e.g. <uid>.ics
  uid           TEXT NOT NULL,
  component     TEXT NOT NULL,             -- VEVENT | VTODO | VJOURNAL | VCARD
  raw           TEXT NOT NULL,             -- source of truth (D2)
  etag          TEXT NOT NULL,             -- sha256 of raw, quoted
  -- index columns, re-extracted from raw on every write
  summary       TEXT,                      -- SUMMARY or FN
  dtstart_utc   TEXT, dtend_utc TEXT, all_day INTEGER,
  has_rrule     INTEGER NOT NULL DEFAULT 0,
  rrule_until_utc TEXT,                    -- NULL = infinite
  due_utc       TEXT, status TEXT, priority INTEGER, completed_utc TEXT,
  categories    TEXT NOT NULL DEFAULT '[]',
  emails        TEXT, phones TEXT,         -- contacts, JSON arrays
  created       TEXT NOT NULL,
  updated       TEXT NOT NULL,
  rev           INTEGER NOT NULL DEFAULT 0,
  deleted       INTEGER NOT NULL DEFAULT 0,
  UNIQUE (collection_id, href),
  UNIQUE (collection_id, uid)
);
CREATE INDEX dav_time ON dav_objects(collection_id, dtstart_utc, dtend_utc);

CREATE TABLE attachments (
  id TEXT PRIMARY KEY, owner_id TEXT NOT NULL, filename TEXT NOT NULL,
  mime TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL,
  created TEXT NOT NULL, rev INTEGER NOT NULL DEFAULT 0, deleted INTEGER NOT NULL DEFAULT 0
);  -- bytes live on disk, content-addressed: blobs/ab/cd/<sha256>

CREATE TABLE links (                       -- derived, rebuilt on write
  src_id TEXT NOT NULL, dst_ref TEXT NOT NULL, kind TEXT NOT NULL, -- 'explicit' | 'wikilink' | 'project'
  PRIMARY KEY (src_id, dst_ref, kind)
);

CREATE VIRTUAL TABLE search_fts USING fts5(
  ref UNINDEXED, kind UNINDEXED, title, body, tags, tokenize = 'unicode61 remove_diacritics 2'
);

-- Server-only tables (section 6).

CREATE TABLE changes (
  rev        INTEGER PRIMARY KEY AUTOINCREMENT, -- the global revision (D4)
  entity     TEXT NOT NULL,                     -- 'collection' | 'item' | 'dav' | 'attachment'
  entity_id  TEXT NOT NULL,
  collection_id TEXT,
  op         TEXT NOT NULL CHECK (op IN ('put','delete')),
  device_id  TEXT,                              -- NULL = third-party DAV client
  op_id      TEXT,                              -- idempotency key from the client
  at         TEXT NOT NULL
);
CREATE INDEX changes_coll ON changes(collection_id, rev);

CREATE TABLE applied_ops (op_id TEXT PRIMARY KEY, device_id TEXT NOT NULL, result TEXT NOT NULL, at TEXT NOT NULL);

CREATE TABLE devices (
  id TEXT PRIMARY KEY, name TEXT NOT NULL, token_hash TEXT NOT NULL,
  scope TEXT NOT NULL,                 -- 'app' | 'dav'
  created TEXT NOT NULL, last_seen TEXT, last_cursor INTEGER, revoked INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE conflicts (
  id TEXT PRIMARY KEY, entity TEXT NOT NULL, entity_id TEXT NOT NULL,
  losing_version TEXT NOT NULL,        -- full JSON or raw text of the version that lost
  device_id TEXT, created TEXT NOT NULL, resolved INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE server_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
-- keys: epoch (ULID, set on creation and regenerated after a restore)
