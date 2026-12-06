-- Client-only. Settings this device keeps in its database rather than in
-- config.toml, so the CLI and the apps on one database share them and an app
-- can change them (decision 0033). Keys: default.notebook, default.event,
-- default.task, default.journal, default.contact (a collection ID).
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
