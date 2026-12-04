-- Clients record field-level merge losses (M2, decision 0014). Same definition
-- as the server table, so it is shared and TestSharedSchemaIdentical checks it.
CREATE TABLE conflicts (
  id TEXT PRIMARY KEY, entity TEXT NOT NULL, entity_id TEXT NOT NULL,
  losing_version TEXT NOT NULL,        -- full JSON or raw text of the version that lost
  device_id TEXT, created TEXT NOT NULL, resolved INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 0
);

-- Client-only. A push the server rejected as invalid is kept and not sent again
-- until the object changes (section 8, "rejected").
ALTER TABLE outbox ADD COLUMN rejected INTEGER NOT NULL DEFAULT 0;
