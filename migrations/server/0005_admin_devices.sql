-- Server only (decision 0070). An admin device may pair other devices,
-- manage devices and the server's backups through /api/v1/admin. A pairing
-- code says whether the device it pairs becomes an admin.
ALTER TABLE devices ADD COLUMN admin INTEGER NOT NULL DEFAULT 0;
ALTER TABLE pairing_codes ADD COLUMN admin INTEGER NOT NULL DEFAULT 0;
