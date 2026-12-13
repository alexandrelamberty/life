# 0071 — Pairing with a QR code

2026-12-13 · v0.5.0 (devices and backup), phase B · Spec sections 8, 11, 12, 14 · extends decisions 0017, 0070

## Context

Pairing meant `lifed pair` in a shell on the server, then typing the URL
and a ten-character code on the new device. On a phone that is the slowest
part of setting it up. The user chose to scan a QR code in the app.

## Decision

**The QR code holds a pairing link**: `life://pair?server=<url>&code=<code>`
(`core/pairing`). The server must be https (http only on a loopback
address); the code is the one-time code of decision 0017, unchanged: valid
once, for 10 minutes, stored hashed.

**Who shows it:**

- An admin device (decision 0070): the app's Settings → Devices → Pair a
  device asks `POST /api/v1/admin/pair-codes` for a code (optionally for an
  admin device) and shows the QR code (SVG made in Go), the code and the
  link. `life devices pair [--admin] [--qr]` does the same in a terminal.
- The server, for the first device: `lifed pair --qr --url <https-url>`
  prints the QR code with block characters. lifed does not know how the
  devices reach it, hence `--url`.

**Who reads it:**

- The app: Settings → Sync → Scan the code opens the camera
  (`getUserMedia`, the back camera) and sends a frame every 400 ms, scaled
  to 800 px, to `DeviceService.ScanFrame`, which reads it in Go
  (`makiuchi-d/gozxing`): the same on every platform, with no dependence on
  Google Play's barcode reader. A QR code that is not a pairing link is
  shown as an error and scanning goes on.
- On Android the web view gets the camera from `onPermissionRequest` in
  `MainActivity`, for video only, after the app has the CAMERA permission
  (asked the first time).
- A link pasted in the app's server URL field, or given to `life login`,
  works the same: it carries the code.

QR codes are made with `rsc.io/qr` (level M, 4-module quiet zone).

## Consequences

- The QR code is a secret for 10 minutes: whoever scans it first pairs.
  Show it only to the device you pair.
- The desktop app can scan too, with a webcam; the expected use is the
  desktop showing, the phone scanning.

**Update (2026-12-13, phase G).** gozxing's reader misses about 4% of
valid pairing codes in one orientation (zbar reads them): `Decode` now tries
the picture turned a quarter when the first read fails, which reads all of
them in the tests. The phone's camera check with rc.1 still stands.
