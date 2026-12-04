# 0019 — Mobile spike: go for Wails on Android

2026-11-24 · M2 · Spec sections 12, 17

## Decision

**Go**: M6 builds the Android app with Wails v3, with the shared frontend
(D11) and `core` compiled into the app. The fallback (`gomobile bind` in a
thin native shell) is not needed.

One check is still open and carries over to M6: sync over **HTTPS** with a
trusted certificate from the phone. The device run used plain HTTP through a
USB tunnel (below). Go on Android reads the system CA store, so no problem is
expected, but M6 must confirm it against the Tailscale-certified `lifed`
before anything else.

## Device run (2026-12-04)

Phone: Xiaomi Redmi, model 24115RA8EG (HyperOS 2, Android 15, API 35),
arm64. Wails v3.0.0, NDK r30, Android Studio's bundled JDK, Gradle 9.2.1.
Server: `lifed` on the development machine, `tls.mode = "off"` on loopback,
reached from the phone with `adb reverse tcp:52321 tcp:52321`.

| Check | Result |
| --- | --- |
| Go code builds for Android (`c-shared`, arm64) and the APK packages | yes (17 MB debug APK) |
| App starts, WebView loads the frontend, frontend calls the Go service | yes |
| First run: open a new `life.db` in `getFilesDir()`, full snapshot from `lifed` | yes; 5 items |
| Second run: open + incremental pull | open 9 ms, sync 26 ms, UI round trip 68 ms |
| Token saved in the Android Keystore (`application.Mobile.SecureSet`) and read back | yes |
| After force-stopping and restarting the app: database and token still there | yes; open 2 ms, sync 27 ms, 5 items, token read back |
| Sync over HTTPS with a trusted certificate | **not tested** (see above) |

## Findings for M6

- **Storage:** `application.Mobile.StoragePath()` is `getFilesDir()`
  (`/data/user/0/<app id>/files`); pure-Go SQLite works there unchanged.
- **Token:** the Keystore through `application.Mobile.SecureSet/SecureGet`
  replaces the OS keyring that `core/sync` uses on desktops (decision 0017).
  M6 needs a credentials backend for it in `core/sync`.
- **Build:** the system JRE is not enough; Gradle needs a full JDK
  (`JAVA_HOME` = Android Studio's `jbr`).
- **Xiaomi phones:** installing over USB needs *Developer options → Install
  via USB*. Simulated taps (`adb shell input`) stay blocked even with *USB
  debugging (Security settings)* on, so the spike app takes its settings
  from a file put into its storage with `adb shell run-as` (debug builds
  only) instead of typing them on the phone.
- `wails3 task android:run:device` uninstalls the app first, which deletes
  its data; use `adb install -r` to keep it.

## Also checked for M2 (2026-12-04)

- Two client databases, paired with a TLS `lifed` through the real `life`
  binary, edited the same items while the server was down and converged after
  syncing (field merge, line merge, edit beats delete, a same-field conflict
  recorded, a conflict copy for the same line; exports identical).
- The full-size simulation passed (`task sim`, seed 1796391397154292662,
  5 clients × 10,000 operations, 49 minutes): 12,298 syncs of which 2,213
  failed on purpose, 668 merges, 28 field conflicts, 28 conflict copies,
  40,263 edits checked, no pending edit lost, all clients converged.

## Why

M6 depends on one frontend running on desktop and Android (D11). The spike
shows the parts that could have ruled Wails out on Android work: the Go
runtime as a shared library, pure-Go SQLite in app storage, the binding
between WebView and Go, and secure storage for the token.
