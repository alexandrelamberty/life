-- Client-only. Bookmark sync with browsers (decision 0115): the browser
-- profiles whose Life extension syncs with this database, and for each the
-- pairs of a browser bookmark and a bookmark item, with the values both
-- sides had when they last agreed (the base of the three-way merge). Not
-- synced, no outbox rows: each device pairs its own browsers.
CREATE TABLE browser_targets (
  id         TEXT PRIMARY KEY,             -- the extension's install ID, one per browser profile
  browser    TEXT NOT NULL DEFAULT '',     -- firefox, chrome, brave… as the extension says
  label      TEXT NOT NULL DEFAULT '',     -- e.g. "Firefox 134 on host"
  roots      TEXT NOT NULL DEFAULT '[]',   -- the root folders it has: toolbar, menu, other, mobile
  created    TEXT NOT NULL,
  last_sync  TEXT NOT NULL DEFAULT '',     -- when a sync last finished
  last_error TEXT NOT NULL DEFAULT '',
  stats      TEXT NOT NULL DEFAULT '{}',   -- what the last sync did
  paused     INTEGER NOT NULL DEFAULT 0,   -- 1: the extension's syncs are refused
  held       TEXT NOT NULL DEFAULT '',     -- why the last sync was held back (too many removals)
  allow_once INTEGER NOT NULL DEFAULT 0    -- 1: the next sync may remove that many
);

CREATE TABLE browser_pairs (
  target   TEXT NOT NULL REFERENCES browser_targets(id) ON DELETE CASCADE,
  node     TEXT NOT NULL,                  -- the browser's bookmark ID
  item     TEXT NOT NULL,                  -- the bookmark item's ID
  l_title  TEXT NOT NULL, l_url TEXT NOT NULL, l_category TEXT NOT NULL, -- the item when last in agreement
  b_title  TEXT NOT NULL, b_url TEXT NOT NULL, b_category TEXT NOT NULL, -- the browser's bookmark then
  PRIMARY KEY (target, node),
  UNIQUE (target, item)
);
