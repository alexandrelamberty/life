-- Client-only. What this device knows of each bookmarked address (decision
-- 0119): the last link check (status, HTTP code, where a moved link leads,
-- the page's description and preview picture) and when a bookmark was last
-- opened from Life. Keyed by items.URLKey, so it outlives a re-import and
-- covers duplicates at once. A cache: not synced, no outbox rows; deleting
-- it loses nothing but the checks.
CREATE TABLE bookmark_state (
  url_key     TEXT PRIMARY KEY,
  status      TEXT NOT NULL DEFAULT '',    -- ok, moved, gone, error, restricted, skipped; '' = never checked
  code        INTEGER NOT NULL DEFAULT 0,  -- the final HTTP status
  final_url   TEXT NOT NULL DEFAULT '',    -- where a moved link leads
  error       TEXT NOT NULL DEFAULT '',    -- what failed (status error)
  fails       INTEGER NOT NULL DEFAULT 0,  -- checks failed in a row (error); broken from 2
  description TEXT NOT NULL DEFAULT '',
  image       TEXT NOT NULL DEFAULT '',    -- the page's og:image
  checked     TEXT NOT NULL DEFAULT '',    -- when it was last checked (RFC 3339, UTC)
  opened      TEXT NOT NULL DEFAULT ''     -- when it was last opened from Life
);

CREATE INDEX bookmark_state_checked ON bookmark_state(checked);
