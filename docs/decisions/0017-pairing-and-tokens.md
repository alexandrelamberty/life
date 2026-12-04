# 0017 — Pairing, device tokens and server commands

2026-11-24 · M2 · Spec sections 11, 14

## Decision

- **Commands:** `lifed serve`, `lifed pair`, `lifed devices list|revoke`,
  `lifed migrate`. Section 14 also mentioned an `admin` prefix; the short forms
  are used. `export` and `check` (`lifed admin …`) come with M4.
- **Pairing codes** are 10 Crockford base32 characters shown as `XXXXX-XXXXX`
  (50 bits), single use, valid 10 minutes, stored as SHA-256 hashes in the new
  server table `pairing_codes`. `lifed pair` writes to the database directly,
  so it works while the server runs. Typed codes ignore case, dashes and spaces,
  and read `O` as `0` and `I`/`L` as `1`.
- **Device tokens** are 256-bit random values (base64url), stored as SHA-256
  hashes in `devices`.
- **The client keeps the token only in the OS keyring** (`zalando/go-keyring`:
  Secret Service, Keychain, Credential Manager; no cgo). There is no file
  fallback. Without a keyring, `life login --print-token` prints it and
  `LIFE_TOKEN` supplies it. `LIFE_TOKEN` also overrides the keyring.
- **The server URL and device** are stored in the database (`sync_state`:
  `server_url`, `device_id`, `device_name`). `server_url` in `config.toml` is
  only the default for `life login`. `life logout` forgets the token and the
  server; data and outbox stay.

## Why

Section 14 says client secrets live in the keyring, "never in the config
file". A token file would be the same risk under another name; an environment
variable is explicit and fits headless machines and CI.
