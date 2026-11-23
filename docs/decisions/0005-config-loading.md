# 0005 — Config loading

2026-11-23 · M0 · Spec sections 4, 11, 14

## Decision

- Library: `pelletier/go-toml/v2` for both `config.toml` and `lifed.toml`.
- Client (`core/config`):
  - Paths per platform as in section 11; `XDG_*_HOME` wins everywhere when set
    to an absolute path. Path rules are pure functions of `GOOS` and the
    environment, so every platform is tested on any host.
  - Precedence: flag, then environment, then file, then defaults.
  - Unknown keys are warnings, so an older `life` can read a newer file.
  - `server_url` must be `https://` (TLS is always on, section 14).
  - `date_format` is a Go layout; it must round-trip a date (contain year,
    month and day).
- Server (`server/config`):
  - Defaults, then `lifed.toml`, then `LIFED_<SECTION>_<KEY>` environment
    variables.
  - Unknown keys are errors: a typo in a TLS or limit setting must not be
    ignored on the server.
  - `tls.mode` is `off` or `files`. `off` is only accepted on a loopback
    listen address (TLS terminated by a local proxy), which keeps "TLS always
    on" true for every network-facing listener. ACME is added when implemented.
  - Default listen `127.0.0.1:5232`, Radicale's port, so a proxy can be
    switched over without changing clients' ports.

## Why

Section 11 names the files and section 14 names the server settings, but neither
fixed key names, precedence or validation.
