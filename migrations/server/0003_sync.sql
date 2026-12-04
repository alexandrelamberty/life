-- Server-only (M2, decision 0013). One-time pairing codes from `lifed pair`,
-- stored as SHA-256 hashes; a code is deleted when it is used.
CREATE TABLE pairing_codes (
  code_hash TEXT PRIMARY KEY,
  created   TEXT NOT NULL,
  expires   TEXT NOT NULL
);
