# 0019 — Mobile spike (open)

2026-11-24 · M2 · Spec sections 12, 17

## Status

**Open: the device run has not happened yet**, so the go/fallback choice is
not made. M2's "Done when" needs it.

## Done so far

- The Go half is in `spikes/mobile`: `mobilespike.Run` opens the client
  database (pure-Go SQLite) in a data directory and runs one sync cycle. Its
  test runs it against a real `lifed` API over TLS.
- `core/...` and `spikes/mobile` build for `android/arm64` with
  `CGO_ENABLED=0`.
- Wails v3.0.0 provides `wails3 android overlay:gen`.

## Missing

The development machine has no Android SDK/NDK (installing them means
accepting Google's SDK licence, which the owner does). iOS is out of scope
(decision 0020).
The steps are in `spikes/mobile/README.md`. Record here, for Android: builds
(yes/no), `Run` against `lifed` over HTTPS succeeds, open and sync times, the
database survives an app restart. Then decide **go** (Wails mobile in M6) or
**fallback** (`gomobile bind` in a thin native shell).
