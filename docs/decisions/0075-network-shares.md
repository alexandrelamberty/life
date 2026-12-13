# 0075 — Network shares: SMB, WebDAV, SFTP and folders, as backup destinations

2026-12-13 · v0.5.0 (devices and backup), phase G · Spec sections 11, 12, 14 · extends decision 0074

## Context

The v0.5.0 plan uses a NAS for backups and, in phase H, as a Files view in
the apps. The user chose SMB, WebDAV and SFTP (no NFS). A phone cannot
mount a share, and a laptop should not need root to reach one, so the
devices must speak these protocols themselves, in pure Go (no CGO in
`core/`, Android builds).

## Decision

**`core/shares`.** One small interface, `FS`: `List`, `Stat`, `Open`,
`Write`, `Mkdir` (with parents), `Remove`, `Rename` and `Close`, on
slash-separated paths relative to the share's folder (`..` refused), a
missing path wrapping `fs.ErrNotExist`. Four drivers:

- SMB 2/3 with `github.com/cloudsoda/go-smb2`, the maintained fork of
  `hirochachacha/go-smb2` that rclone uses. It brings `gokrb5` (pure Go)
  along; we use NTLM only.
- WebDAV with our own client over `net/http` (PROPFIND, GET, PUT, MKCOL,
  DELETE, MOVE): the few methods a file store needs, no new dependency.
- SFTP with `github.com/pkg/sftp` over `golang.org/x/crypto/ssh`, password
  and keyboard-interactive login. The host key is trusted on first use, after
  the user saw its SHA-256 fingerprint (`HostKeyError`), and kept with the
  share; another key is refused.
- A local folder: another disk, or a share the system mounted.

A share is a name and a URL (`smb://[domain;]host/share/folder`,
`https://host/folder`, `sftp://host/folder`, a path), a user and the SFTP
host key. It is saved only once it answers.

**This device's, not synced.** Shares are kept in the client's `settings`
table (`share.<name>`, JSON without the password), like the backup settings:
another device may not reach the same NAS the same way, and its password
belongs to that device. Passwords go to the OS keyring (service
`life-suite-share`) or, on Android, to the Keystore (`life-share:<name>`),
which the background job now also hands over from Java. A restore keeps the
device's own shares.

**Backups are copied, not written, to the share.** A backup is still made
in the local folder (checked there, attachment files deduplicated); then
`backups.Push` copies it to `<share>/<folder>` in the same layout
(`<name>.partial` renamed when complete, attachment files the share lacks
or has with another size), and `PruneRemote` keeps the same days there,
removing unused files after an hour. Each backup also sends any earlier one
the share lacks, so a copy that failed (the NAS was off) goes with the next
one; the failure is the last error. `<share>:<name>` restores one: `Pull`
copies it into the local folder, then the restore of decision 0074 runs.
Two copies (local and NAS) for free, and a new device can start from the
NAS.

**lifed does not use `core/shares`.** The server has no keyring and runs
as a service: a NAS is mounted on the server (cifs, NFS) and given as the
backup folder; the setup guide shows how.

## Consequences

- SMB is tested against a real Samba server only when `LIFE_TEST_SMB_URL`
  is set (a container); WebDAV and SFTP run in-process in every test run.
- New dependencies: `cloudsoda/go-smb2` (a pseudo-version: the fork has no
  tags), `pkg/sftp`, `golang.org/x/crypto` directly; `x/net`, `x/sys`,
  `x/term` and `x/text` moved up a minor version.
- Later: SFTP keys from `~/.ssh` and the SSH agent; Kerberos for SMB;
  lifed copying to a share by itself. Phase H builds the Files view on the
  same `FS`.
