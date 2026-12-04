# 0020 — No iOS

2026-11-24 · M2 · Spec sections 1, 2 (D11), 3, 7, 12, 14, 16, 17

## Decision

iOS is not a target. The project focuses on Linux for the CLI and the desktop
app, and on Android for mobile. macOS and Windows stay supported release
targets for `life`, `lifed` and the desktop app.

- No iOS app: M6 is the Android app; the M2 mobile spike covers Android only.
- No iOS CalDAV/CardDAV client in the compatibility matrix (section 7) or in
  M3's acceptance criteria. The DAV clients that must pass are DAVx⁵ (with the
  Android calendar, jtx Board, Tasks.org), the macOS apps and Thunderbird.
- D11 now reads "Wails desktop and Wails Android"; the shared frontend stays.

## Consequences

Less to build and test: no Xcode project, no Keychain-on-iOS code, no
`//go:build ios` files. Nothing in the code depended on iOS. An iPhone could
still talk to `lifed` over standard CalDAV/CardDAV, but it is not tested and
compatibility problems with it are not fixed.
