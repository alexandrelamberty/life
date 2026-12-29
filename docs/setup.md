# Setup

How to build, install and run `life` and `lifed` in their current state (milestone
M4: items, events, tasks, journal entries and contacts in the CLI, synced between
devices through `lifed`, which also serves CalDAV and CardDAV). Sections marked
*later* describe what the spec plans and are not built yet.

## Install from a release

Each [GitHub release](https://github.com/alexandrelamberty/life/releases)
has every part of the suite, built by `.github/workflows/release.yml`
(decision 0050). The `releases/latest/...` links below install the latest
release; GitHub's "latest" skips pre-releases such as `v0.6.0-rc.1`: to
install one, replace `latest/download` with `download/<tag>`, or with
`download/edge` (*Edge builds* below). Each release's page gives its install
commands with its own tag. To build from source: *Build* below.

| Part | Linux (amd64, arm64) | macOS | Windows |
| --- | --- | --- | --- |
| `life` | `install.sh` | `install.sh` (Apple silicon, Intel) | `install.ps1` (x64, ARM) |
| `lifed` | `.deb`, `.rpm`, `install.sh`, image `ghcr.io/alexandrelamberty/lifed` | `install.sh` (binary only) | `.zip` (binary only) |
| `life-desktop` | `.deb`, `.rpm`, `.tar.gz`, `install.sh` | build from source (*Desktop app*) | `_setup.exe`, `install.ps1` |
| `life-android` | `life-android.apk` (arm64, Android 6 or newer) | | |

On Linux and macOS, `install.sh` downloads the part you name, checks it
against the release's `SHA256SUMS` and installs it:

```sh
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh                 # life
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- desktop   # life-desktop
curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh -s -- lifed     # lifed
```

- `life` goes into `/usr/local/bin` when run as root, else `~/.local/bin`.
- `desktop` installs the `.deb` with apt or the `.rpm` with dnf (they pull in
  GTK 4.14 or newer and WebKitGTK 6: Debian 13, Ubuntu 24.04, Fedora 40 or newer), else the
  `.tar.gz` into `~/.local`. Releases have no macOS app: there it stops with a
  message.
- `lifed` installs the `.deb` or `.rpm`, else the binary, the `lifed` user and
  the systemd units; the service is not started (see *Server* below). On macOS,
  or with `--dir` or `--no-service`, only the binary.
- `--version v0.1.0` installs another release (default: the release the script
  comes from), `--dir DIR` puts the binaries in `DIR`.

On Windows, in PowerShell (no admin rights needed):

```powershell
irm https://github.com/alexandrelamberty/life/releases/latest/download/install.ps1 | iex                            # life
$env:LIFE_COMPONENT = 'desktop'; irm https://github.com/alexandrelamberty/life/releases/latest/download/install.ps1 | iex
```

`life` and `lifed` go into `%LOCALAPPDATA%\Programs\<name>`, added to your
`PATH`; `desktop` runs the per-user installer silently (Start menu: Life Suite).
`$env:LIFE_VERSION` picks another release, `$env:LIFE_INSTALL_DIR` another folder.
Where each part puts its files: [configuration.md](configuration.md#installed-files).

**The Windows app is not signed by Microsoft yet.** Files fetched by the
install scripts open without a warning. A file downloaded in a browser does
not: Windows SmartScreen says it "protected your PC": More info → Run anyway.

**Updating.** Nothing updates on its own: releases have no apt or dnf
repository, so `apt upgrade` and `dnf upgrade` never offer a new version of a
package installed from a release (a repository is *later*). To update, run the
same `install.sh` or `install.ps1` command again: it installs the latest
release over the old one (the `.deb` or `.rpm` through apt or dnf as an
upgrade, which keeps your data and configuration). On Android, install the new
`life-android.apk` over the app; for the image, pull the new tag. Update the
server first, then every device: a newer client may write fields an older one
cannot read (a project's `sources` and `websites`, from v0.4.0; a project's or
article's `category`, from v0.6.0), and an older
server rejects such a change.

To check a file by hand: `sha256sum -c SHA256SUMS --ignore-missing`, and its
build provenance with `gh attestation verify <file> --repo alexandrelamberty/life`.

**Edge builds.** Every push to `master` replaces the `edge` pre-release and the
`lifed:edge` image, to try a change on every device before a release:
`curl -fsSL https://github.com/alexandrelamberty/life/releases/download/edge/install.sh | sh`.
They may break. An edge build is named after the version being worked on
(`0.5.0-edge.N` after `v0.4.0`, `0.5.0-rc.1.edge.N` after `v0.5.0-rc.1`), so its
package is newer than the last release and older than the next one; its Android
version code is higher than the release before it, so a release installs over an
edge build of the same or an earlier commit. What each release changed:
[CHANGELOG.md](../CHANGELOG.md).

## Requirements

- Go 1.26 or newer. The `go` command downloads a newer toolchain automatically if
  yours is older, unless `GOTOOLCHAIN=local` is set.
- No C compiler is needed to build: SQLite is pure Go (`modernc.org/sqlite`).
- Optional: [Hugo](https://gohugo.io/installation/) (extended edition) for
  `life site`, and `git` to install themes from a git URL.

Releases have `life` and `lifed` for linux, darwin and windows, each amd64 and
arm64 (tests run on linux/amd64, linux/arm64 and windows/amd64; the darwin
builds are compiled on Linux and not tested); `life-desktop` for linux/amd64,
linux/arm64 and windows/amd64; and the Android app for arm64. Other platforms
that Go supports should work but are not tested.

## Build

```sh
go build -trimpath -o bin/ ./cmd/life ./cmd/lifed
```

To stamp a version:

```sh
go build -trimpath -ldflags "-X life/internal/buildinfo.Version=v0.1.0" -o bin/ ./cmd/life ./cmd/lifed
```

To cross-compile, set `GOOS` and `GOARCH`, for example
`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build …`.

Or install into `$(go env GOPATH)/bin`:

```sh
go install ./cmd/life ./cmd/lifed
```

## Server (`lifed`)

### Install

From a release, `install.sh lifed` or the package does all of this section's
steps except the configuration and starting the service:

```sh
sudo apt install ./lifed_linux_amd64.deb     # or: sudo dnf install ./lifed_linux_amd64.rpm
```

The package installs `/usr/bin/lifed` and `/usr/bin/lifed-backup`, creates the
`lifed` user, `/var/lib/lifed` and `/var/backups/lifed` (owned by `lifed`) and
`/etc/lifed` (group `lifed`), and the units `lifed.service`,
`lifed-backup.service` and `lifed-backup.timer`. It does not start them: write
`/etc/lifed/lifed.toml` first (*Configure*), then `sudo systemctl enable --now
lifed`. An upgrade restarts a running `lifed`; removing the package stops it and
keeps the data, the backups and `/etc/lifed`.

By hand, from a build:

```sh
sudo install -m 0755 bin/lifed /usr/local/bin/lifed
sudo useradd --system --home /var/lib/lifed --shell /usr/sbin/nologin lifed
sudo install -d -o lifed -g lifed -m 0700 /var/lib/lifed
sudo install -d -m 0755 /etc/lifed
```

### Configure

Create `/etc/lifed/lifed.toml`. The file is optional: every key has a default. A
typical setup behind a reverse proxy on the same host:

```toml
listen   = "127.0.0.1:5232"   # Radicale's port
data_dir = "/var/lib/lifed"

[tls]
mode = "off"                  # TLS terminated by the local proxy (Caddy, nginx)
```

Or serving TLS directly, for example with a Tailscale certificate
(`tailscale cert`):

```toml
listen = "100.64.0.1:443"

[tls]
mode      = "files"
cert_file = "/etc/lifed/host.crt"
key_file  = "/etc/lifed/host.key"
```

`lifed` refuses `tls.mode = "off"` on any address other than loopback, because TLS
is always required. See [configuration.md](configuration.md) for every key and
environment variable.

**Behind a proxy on another machine** (for example Traefik in front of a
container): the proxy cannot reach a loopback address, so `lifed` serves TLS
itself and the proxy forwards to it over HTTPS. A self-signed certificate is
enough for that hop:

```sh
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
  -keyout /etc/lifed/lifed.key -out /etc/lifed/lifed.crt -days 365 \
  -subj /CN=lifed -addext "subjectAltName=IP:<lifed-ip>"
```

```toml
listen          = "0.0.0.0:8443"
trusted_proxies = ["<proxy-ip>"]   # see below

[tls]
mode      = "files"
cert_file = "/etc/lifed/lifed.crt"
key_file  = "/etc/lifed/lifed.key"
```

A Traefik route for it (file provider):

```yaml
http:
  routers:
    lifed:
      rule: "Host(`lifed.example.org`)"
      entryPoints: [websecure]
      service: lifed
      tls:
        certResolver: <your-resolver>
  services:
    lifed:
      loadBalancer:
        serversTransport: lifed-tls
        servers:
          - url: "https://<lifed-ip>:8443"
  serversTransports:
    lifed-tls:
      rootCAs: [/etc/traefik/lifed.crt]   # or insecureSkipVerify: true
```

Give the route no login middleware (forward-auth and the like): DAV clients
cannot log in through a web page.

Behind a proxy, every request reaches `lifed` from the proxy's address. Name
the proxy in `trusted_proxies` so `lifed` reads each client's own address
from the `X-Forwarded-For` header the proxy adds (Traefik, Caddy and nginx
with `proxy_add_x_forwarded_for` all do). Without it, the limit of 10 failed
logins a minute counts all clients together: one device with a revoked token
or a wrong DAV password locks every other one out for a minute (HTTP 429), and
the request log shows only the proxy. `lifed` believes the header only from
the addresses listed, since any client can send one.

### Create the database

```sh
sudo -u lifed lifed migrate
# database /var/lib/lifed/lifed.db: schema version 4, epoch 01…
```

`migrate` is safe to run again. It applies only pending migrations, and it leaves
the epoch unchanged. `lifed serve` also migrates at start, so this step is
optional.

The data directory then holds:

| Path | Content |
| --- | --- |
| `lifed.db` (+ `-wal`, `-shm`) | The SQLite database, in WAL mode |
| `lifed.lock` | Held by `lifed serve` while it runs, so `lifed restore` cannot replace the database under it |
| `blobs/` | Attachment files, named by SHA-256; files no attachment has any more are deleted after 24 hours |
| `import-rejects/` | Files `lifed import radicale` could not import, with their reasons |
| `lifed.db.before-restore-<time>` | The database a restore replaced; delete it once the restore is confirmed |

### Run

```sh
sudo -u lifed lifed serve
# {"time":"…","level":"INFO","msg":"listening","addr":"127.0.0.1:5232","tls":"off","epoch":"01…",…}
```

`serve` answers the sync API under `/api/` and CalDAV/CardDAV under `/dav/` (see
*Calendars and contacts over DAV* below). It logs JSON lines to stderr (one per request, at `log_level`), stops cleanly
on Ctrl-C or SIGTERM, and removes deleted items older than
`retention.tombstone_days` at start and then daily. It also reads the feeds of your
feed items (decision 0116): each one every hour (`feeds.refresh_minutes`, or the
feed's own `refresh`), asking only for what changed; their entries reach your
devices when they sync, and entries older than 90 days (`feeds.keep_days`) are
removed unless starred. A feed that fails is tried again later and later (at most
daily); one that answers *410 Gone* is not read again until its URL changes; one
that moved for good gets its new URL. The server reads any address a feed item
names, local network ones included. Clients reach it over HTTPS only (see
*Configure*).

Only one `lifed serve` can run on a data directory: a second one exits with
"lifed is running on <data_dir>".

### Run as a service

```sh
sudo install -m 0644 deploy/lifed.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now lifed
journalctl -u lifed -f
```

The unit runs `lifed serve` as the `lifed` user and lets it write only to
`/var/lib/lifed`; it finds `lifed` in `/usr/local/bin` or `/usr/bin` (the
packages install their copy into `/usr/lib/systemd/system`). To listen on a port
below 1024 (443 on a Tailscale address), uncomment
`AmbientCapabilities=CAP_NET_BIND_SERVICE` in it
(`sudo systemctl edit lifed` for an installed package).

**With Docker** instead, from the release image (amd64 and arm64):

```sh
docker run -d --name lifed -p 8443:8443 \
  -v lifed-data:/var/lib/lifed -v /etc/lifed:/etc/lifed:ro \
  ghcr.io/alexandrelamberty/lifed:latest
docker exec lifed lifed pair
```

or with [`deploy/compose.yaml`](../deploy/compose.yaml) (`docker compose up -d`,
the certificate and key in `./tls`). `latest` is the last release; pin a version
(`lifed:0.1.0`) to choose when you upgrade, or use `lifed:edge`. To build the
image from source: `docker build -f deploy/Dockerfile -t lifed .`.

The image runs as uid 65532: a named volume works as is, a bind-mounted data
directory must be writable by it (`chown 65532:65532 <dir>`), and the key file
readable. It listens on `0.0.0.0:8443` and serves TLS itself from
`/etc/lifed/lifed.crt` and `/etc/lifed/lifed.key` (mounted), since a container
address is not loopback; see *Behind a proxy on another machine* above. Change
it with `LIFED_*` variables (`-e LIFED_LISTEN=…`).

### Manage collections

Calendars, address books and notebooks are usually created by clients (`life
collections new`, or a DAV client). The server can do it too; clients receive
the change on their next sync:

```sh
lifed collections list                 # kind, slug, objects, components, sync rev, ID
lifed collections new family --kind calendar --components VEVENT,VTODO
lifed collections new friends --kind addressbook
lifed collections rename family household
lifed collections rm household --yes   # --yes: its events and tasks go with it
```

Renaming changes the collection's address under `/dav/`: DAV clients must add
it again.

### Back up and restore

| Layer | How |
| --- | --- |
| Continuous | Litestream replicating `lifed.db` (`deploy/litestream.yml`) |
| Daily | `lifed serve` itself, at the time you set: the database (checked), `lifed.toml` and the attachment files (decision 0072) |
| Nightly (script) | `deploy/lifed-backup.sh`: a `lifed backup` copy, checked with `lifed check --no-files`, plus `lifed export --git` |
| Files | The daily backup copies the attachment files; with the script, back up `/var/lib/lifed/blobs/` with your file backup (restic, borg): neither Litestream nor `lifed backup` copies it |
| Readable | The git repository the nightly export commits to: any single object, by hand |
| Devices | Every `life` client holds a full copy |

**The daily backup** runs inside `lifed serve`. Turn it on and choose where it
goes; put it on another disk or a NAS share mounted on the server (below), not
next to the data:

```sh
sudo -u lifed lifed backups schedule --at 03:30 --keep 14 --dir /mnt/nas/lifed-backups
# Directory:  /mnt/nas/lifed-backups
# Schedule:   every day at 03:30 (while lifed serve runs)
# Keep:       14 days
sudo -u lifed lifed backups now
# Backed up to /mnt/nas/lifed-backups/20261213T193000Z: database 152.0 KB, 3 attachment files.
sudo -u lifed lifed backups
# NAME              CREATED           DATABASE  FILES          CONFIG  VERSION
# 20261213T193000Z  2026-12-13 20:30  152.0 KB  3 (2.1 MB)     yes     v0.5.0
# In /mnt/nas/lifed-backups.
```

Each backup is a folder named by its UTC time with `lifed.db`, `lifed.toml`,
`blobs.txt` and `manifest.json`; the attachment files are in `blobs/` next to
the folders, each copied once and shared by every backup that names it. Backups
older than the days kept are removed (never the newest), then the files no
backup names. A failed scheduled backup shows as `Last error` in
`lifed backups schedule`. The directory defaults to `/var/lib/lifed/backups`.

| Command | Does |
| --- | --- |
| `lifed backups [list] [--json]` | The backups, newest first |
| `lifed backups now [--json]` | Make a backup now, then remove the old ones |
| `lifed backups schedule [--at HH:MM \| --off] [--keep N] [--dir path]` | Show or change the daily time, the days kept and the directory |

**On a NAS.** `lifed` writes its backups to a folder: mount the NAS share on
the server and give that folder to `--dir`. For an SMB share (Synology, QNAP,
Windows, Samba), with `cifs-utils` installed:

```sh
sudo install -d -m 0700 /mnt/nas
sudo install -m 0600 /dev/null /etc/lifed-nas.cred
sudoedit /etc/lifed-nas.cred      # username=lifed, password=…, one per line
```

```fstab
# /etc/fstab
//nas.local/backup  /mnt/nas  cifs  credentials=/etc/lifed-nas.cred,uid=lifed,gid=lifed,file_mode=0600,dir_mode=0700,_netdev,nofail,x-systemd.automount  0  0
```

```sh
sudo mount /mnt/nas
sudo -u lifed install -d -m 0700 /mnt/nas/lifed-backups
sudo -u lifed lifed backups schedule --at 03:30 --dir /mnt/nas/lifed-backups
```

An NFS export works the same way (`nas.local:/volume1/backup  /mnt/nas  nfs
_netdev,nofail,x-systemd.automount  0  0`). With `nofail` the server starts
when the NAS is off; that day's backup then fails and shows as `Last error`.
In Docker, mount the share on the host and bind it into the container. The
devices reach shares by themselves (*Network shares* under the CLI); `lifed`
itself does not, as it has no keyring for the passwords.

**The nightly script** does a database copy and the git export:

```sh
sudo install -m 0755 deploy/lifed-backup.sh /usr/local/bin/lifed-backup
sudo install -d -o lifed -g lifed -m 0700 /var/backups/lifed
sudo install -m 0644 deploy/lifed-backup.service deploy/lifed-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now lifed-backup.timer
sudo systemctl start lifed-backup     # once now, to see it work
```

It writes `/var/backups/lifed/lifed-<time>.db`, keeps 14 days of them
(`KEEP_DAYS` in the service), and commits the export to
`/var/backups/lifed/export` (attachments included). Copy that folder and
`/var/lib/lifed/blobs/` off the machine too (restic, borg).

By hand, while the server runs:

```sh
sudo -u lifed lifed check
# sqlite            ok  integrity_check ok
# foreign keys      ok  none dangling
# change log        ok  1 changes, every object at its latest (rev 1)
# dav objects       ok  0 live objects parse, etags match
# collections       ok  every live object is in a live collection of its kind
# search index      ok  0 search rows, 0 links
# attachment files  ok  0 files present
sudo -u lifed lifed backup /var/backups/lifed/manual.db
# Backed up to /var/backups/lifed/manual.db (155648 bytes).
sudo -u lifed lifed export --git /var/backups/lifed/export
# Exported 0 notebooks, 1 calendars, 0 addressbooks, 0 items, 0 dav objects, 0 attachments to /var/backups/lifed/export (rev 1).
# Committed.
```

`lifed check` exits 1 when a check fails; `--json` prints the results as JSON.
It checks that the file of every attachment is in `blobs/` with the right size;
`--blobs` also reads each file and checks its SHA-256 (slow), and `--no-files`
leaves the files out, for a database copy away from its `blobs/` folder. Once a
day `lifed serve` deletes files in `blobs/` that no attachment has any more and
that are older than 24 hours. A deleted attachment does not keep its file: after
that, only a backup has it.

**Restore from an admin device** while the server runs: in the app,
Settings → Server → Restore… and type the backup's name (the app syncs when
it is done); or with `life`:

```sh
life server backups
# NAME              CREATED           DATABASE  FILES      VERSION
# 20261213T203414Z  2026-12-13 21:34  160.0 KB  3 (2.1 MB)  v0.5.0
# In /mnt/nas/lifed-backups on the server.
life server backups restore 20261213T203414Z
# This replaces everything on the server with backup 20261213T203414Z.
# Type its name to go on: 20261213T203414Z
# Restoring 20261213T203414Z…
# Restored 20261213T203414Z, new epoch 01M9RHT3RV11HXSSS81HX3VNG9.
# Clients reload the server's data on their next sync (life sync here).
```

The server copies and checks the backup while it serves on, then answers
every request with `503` for the moment it swaps the database (clients retry
on their next sync).

**Restore on the server** a backup name, a backup folder, a `lifed backup`
file or a Litestream copy
(`litestream restore -o /tmp/lifed.db /var/lib/lifed/lifed.db`):

```sh
sudo systemctl stop lifed
sudo -u lifed lifed restore 20261213T203414Z --yes
# Restored 20261213T203414Z into /var/lib/lifed/lifed.db, new epoch 01….
# 3 attachment files copied back from the backup.
# The previous database is kept as /var/lib/lifed/lifed.db.before-restore-20261213T204100Z.
# Clients reload the server state on their next sync and send their unsynced changes again.
sudo systemctl start lifed
```

`lifed restore` refuses to run while `lifed serve` does. Either way, the
restore checks the backup first and changes nothing if it fails
(`lifed restore --force` restores it anyway), keeps the replaced database next
to it, and gives the server a new epoch. On their next sync, `life` clients
reload everything from the server and send back what the backup lacks, so
changes made after the backup are not lost. The devices stay as they are:
none has to pair again, and a device revoked after the backup stays revoked.
The backup settings stay too. DAV clients may need to refresh their
calendars. From a backup folder, the attachment files the server lacks are
copied back; a database file alone leaves `blobs/` as it is (restore it from
your file backup first if it was lost too). Clients upload any attachment
file the server still lacks.

**Restore drill**: restore the latest backup on a scratch machine (or into a
scratch `LIFED_DATA_DIR`), run `lifed check`, point a test `life` at it
(`life --db /tmp/test.db login …`) and compare `life cal agenda` with your
real one.

### Pair a device

Each device gets its own token. On the server:

```sh
sudo -u lifed lifed pair
# Pairing code: 7KQ2M-X9D4F
# Valid once, until 14:32. On the device, run:
#   life login <server-url>
```

Then run `life login` on the device (see *Sync* below) and type the code. The
server may keep running while you pair.

**With a QR code.** For the app, print a QR code instead and scan it with
Settings → Sync → Scan the code. `--url` is the server's address as the
devices reach it:

```sh
sudo -u lifed lifed pair --qr --url https://lifed.example.ts.net
# (the QR code)
# Pairing code: 7KQ2M-X9D4F
# Valid once, until 14:32. Scan the QR code in the app, or run:
#   life login 'life://pair?code=7KQ2M-X9D4F&server=https%3A%2F%2Flifed.example.ts.net'
```

Once one device is an admin (below), pair the others from it: Settings →
Devices → Pair a device in the app, or `life devices pair --qr`.

**Admin devices.** `lifed pair --admin` pairs a device that may also manage
the server from the device: list and revoke devices, make another device an
admin (`life devices`), pair other devices, and back up and restore the
server (`life server backups`, or Settings → Server in the app). A device paired before v0.5.0 is not an admin: make one with
`lifed devices admin <id>`. Mark only devices you keep at home.

| Command | Does |
| --- | --- |
| `lifed pair [--admin] [--qr --url <url>]` | Print a one-time pairing code, valid for 10 minutes; `--admin`: the device it pairs is an admin; `--qr`: also its QR code, a pairing link to the server at `--url` |
| `lifed devices list [--json]` | Paired devices and DAV app passwords: ID, name, scope (`app` or `dav`), when added, last seen, last cursor (`-` for DAV), active or revoked, admin |
| `lifed devices add-dav <name>` | Create an app password for a CalDAV/CardDAV client and print it once |
| `lifed devices revoke <id>` | Revoke a device or app password (ID or a unique prefix); it stops working at once |
| `lifed devices admin <id>` / `unadmin <id>` | Make a paired device an admin, or take that away (not DAV app passwords) |
| `lifed import radicale <dir> [--dry-run] [--json]` | Import a Radicale user's calendars and address books |
| `lifed migrate` | Create or upgrade the database, then exit |
| `lifed serve` | Run the server |
| `lifed version` | Print the version |

All commands take `--config <file>` (see [configuration.md](configuration.md)).

### Calendars and contacts over DAV

`lifed serve` is a CalDAV and CardDAV server for third-party clients (DAVx⁵,
Thunderbird). Each client
gets its own app password:

```sh
sudo -u lifed lifed devices add-dav phone
# App password for phone (device 01…):
#   kqnbp3-f5gbgn-t284c3-sjrdza
# It is shown only now. In the client, use the server URL https://<host>/ (or .../dav/),
# any user name, and this password.
```

`lifed devices list` shows it with scope `dav`, and `lifed devices revoke <id>`
revokes it. The user name is ignored; any value works.

| Client | Account settings |
| --- | --- |
| DAVx⁵ (Android; Tasks.org for tasks) | *Login with URL and user name*: `https://<host>/`; contact groups: the same method as your existing account; *per-contact categories* if your contacts carry `CATEGORIES` |
| Thunderbird | Calendars: *New calendar → On the network*, location `https://<host>/`. Contacts are added separately: *Address Book → New Address Book → Add CardDAV Address Book*, same URL. The user name may not be empty |

These are the clients that are tested ([decision 0024](decisions/0024-dav-client-matrix.md)).
Other standard CalDAV/CardDAV clients (macOS Calendar and Contacts, jtx Board)
should work but are not tested.

The URLs under `/dav/`:

| Path | What |
| --- | --- |
| `/.well-known/caldav`, `/.well-known/carddav` | Redirect to `/dav/` |
| `/dav/principals/me/` | The one user |
| `/dav/calendars/me/<slug>/` | A calendar, task list or journal |
| `/dav/addressbooks/me/<slug>/` | An address book |

Clients can create, rename and colour calendars and address books, and create,
change, move and delete events, tasks, journal entries and contacts. Objects
are stored exactly as the client sent them. Time-range queries handle
recurrence, exceptions and time zones; `sync-collection` gives clients
incremental sync. Not supported: server-side expansion of recurrences
(`expand`; clients get the full object), and time ranges on alarms
([decision 0022](decisions/0022-dav-in-m3.md)).

`life sync` also brings these calendars, task lists, journals and address
books to the device and sends its changes back (see *Sync* below).

### Import from Radicale

`lifed import radicale` reads Radicale's file storage for one user (the folder
`collection-root/<user>`) and imports every calendar and address book. Stop
Radicale or use a copy of its folder, so files do not change during the import.
`lifed serve` may keep running.

```sh
sudo -u lifed lifed import radicale /var/lib/radicale/collections/collection-root/me --dry-run
# (output for the test fixture testdata/radicale/collection-root/me)
# Dry run: nothing was written.
# skipped README: a file outside any collection
# addressbook contacts: created; 2 added, 0 updated, 0 unchanged, 0 rejected
# calendar jtx: created; 1 added, 0 updated, 0 unchanged, 0 rejected
# notes/: skipped: no calendar or address book tag in .Radicale.props (1 files)
# calendar personal: created; 3 added, 0 updated, 0 unchanged, 3 rejected
#   REJECTED broken.ics: invalid object: VEVENT DTSTART: invalid DATE-TIME "2024-03-12"
#   REJECTED event2.ics: its UID is already used by event.ics in this collection
#   REJECTED journal.ics: component not allowed: the calendar takes VEVENT, VTODO (C:supported-calendar-component-set)
# Total: 6 added, 0 updated, 0 unchanged, 3 rejected.
```

Without `--dry-run` it writes the same, in one transaction, and copies every
rejected file with a `.reason.txt` next to it to
`<data_dir>/import-rejects/<time>/<collection>/`. Folder and file names become
the URL segments, so clients keep their paths.

Running it again is safe:

- an object whose text is unchanged is left alone;
- one whose text changed in Radicale is replaced and listed as
  `updated <file> (differed from lifed)`;
- one that is in lifed but no longer in Radicale is listed as `only in lifed`
  and kept.

Folders without a calendar or address book tag, nested folders and hidden
files are listed as skipped. The command exits with 0 even when objects are
rejected; read the report. `--json` prints the report as JSON.

## CLI (`life`)

### Install

From a release: `install.sh` (Linux, macOS) or `install.ps1` (Windows), see
*Install from a release*. From a build: copy `bin/life` somewhere on your
`PATH`, for example `~/.local/bin/`.

### Configure

`life` works without a config file. To change defaults, create `config.toml` in the
config directory (`~/.config/life/` on Linux, `~/Library/Application Support/life/`
on macOS, `%APPDATA%\life\` on Windows):

```toml
editor     = "nvim"
week_start = "monday"

[defaults]
notebook = "inbox"
```

See [configuration.md](configuration.md) for every key, file location and override.

### Use

`life` works on the local database (`~/.local/share/life/life.db` on Linux), so
every command works offline. Once the device is logged in to a `lifed` server
(see *Sync*), changes are synced after each command and with `life sync`.

The grammar is `life <noun> <verb> [args] [flags]`. Run `life --help`, or
`life <noun> --help`, for the full list.

#### Items

There are eleven item types: `memo`, `note`, `project`, `idea`, `article`,
`page`, `news`, `work`, `gallery`, `bookmark` and `feed`. Every type has the same verbs, except
that bookmarks and feeds have no `publish` (they are not put on the website).
Articles, pages, news, work and galleries are written for the website: they are published by their
status, not marked (see *Website* below).

| Command | Does |
| --- | --- |
| `life <type> new [title] [--tag t]… [--collection c] [--no-edit]` | Create an item. Opens the editor, unless `--no-edit` is given or text is piped on stdin (it becomes the body) |
| `life <type> list [--tag t]… [--status s] [--archived\|--all] [--sort order] [--pinned-first] [--limit n] [--collection c]` | List items, newest change first. `--sort` takes `updated` or `created` (newest first), `title` (A to Z), or `updated-asc`, `created-asc`, `title-desc` the other way round; `--pinned-first` lists pinned items before the others. Pinned items are marked `*`. Archived items are hidden unless `--archived` (only archived) or `--all`. For notes, `--category c` lists that category and those under it (case ignored), and the fourth column is the category. For articles, `--status` takes `draft`, `scheduled` (published with a later date) or `published`. For bookmarks, `--view` lists one of the app's views: `unsorted` (no folder, or directly in `Other` or `Mobile`), `later`, `week` (added in the last 7 days), `duplicates`, `broken` (as checked on this computer) or `archived` |
| `life note\|project\|article\|work\|bookmark\|feed categories` | The categories of that type, with how many items each has |
| `life note\|project\|article\|work\|bookmark\|feed categories tree` | The same as a tree; each count includes the levels below |
| `life note\|project\|article\|work\|bookmark\|feed categories add <category>` | Make an empty category, to fill later. It is kept on this device only, until an item has it |
| `life note\|project\|article\|work\|bookmark\|feed categories mv <category> <new>` | Rename or move a category with everything below it. Into an existing category, the two merge |
| `life note\|project\|article\|work\|bookmark\|feed categories rm <category> [--to c\|--none]` | Remove a category. Its items go to the category above it, to `--to`, or to no category with `--none`; the levels below move up with them. No item is deleted |
| `life <type> show <ref> [--raw\|--render]` | Print the item as Life Markdown. `--raw` prints only the body; `--render` formats it for the terminal |
| `life <type> edit <ref>` | Edit the item in your editor (see below) |
| `life <type> set <ref> key=value…` | Change fields without the editor |
| `life <type> archive <ref>` / `unarchive <ref>` | Hide from or bring back to default lists |
| `life <type> rm <ref> [--yes]` | Delete. Asks first; without a terminal, `--yes` is required |
| `life <type> convert <ref> <new-type>` | Change the type. Fields the new type lacks move to extra fields, so converting back restores them |
| `life memo "text"` | Capture a memo in one line |
| `life idea promote <ref>` | Create a project from an idea; both are linked and the idea's `promoted_to` is set |
| `life project make-work <ref>` | Create a draft work item for the website from a project: its title, tags, notebook, category, start (and end, when the project is done), first website as `url` and sources; the work's `project` is set and links to it. The project is not changed |
| `life bookmark\|feed add <url> [--title t] [--tag t]… [--collection c]` | Save a bookmark or a feed by URL; the title is the URL unless `--title`. A URL already saved (`http`/`https`, `www.`, a trailing slash and tracking parameters do not count) is refused with exit code 5. A bookmark goes to the notebook `bookmarks`, a feed to `feeds` (made when missing) unless `--collection` names one. Fetching a page's title is *later* |
| `life bookmark add --later <url>` | The same, on the read-later list (`read_status: unread`). `life article add` is gone since v0.11: it says to use this (exit code 2) |
| `life article publish <ref> [--on day]` / `unpublish <ref>` | Publish an article: today, or on `--on` (`YYYY-MM-DD` or words: `fri`, `+3d`); without `--on` it keeps the date it has. A later day schedules it: it goes on the site with the first build on that day. `unpublish` makes it a draft again and keeps the date |
| `life feed add <url> [--no-fetch]` | For a feed, `<url>` may be the feed or its site (`https://` is added when missing): `life` finds the feed as `life feed discover` does, adds the first one with its title, kind and site, and lists the others it found. A page with no feed is refused (exit code 5); when the site cannot be reached, the URL is added as given with a warning. `--no-fetch` adds it as given without reading anything |
| `life feed discover <url>` | List the feeds of a page or site, the best first, each read once to check it (URL, kind, entries, title): the page's feed links, a YouTube channel's or playlist's videos (an `@name` page too), or else the usual feed addresses (`/feed`, `/rss.xml`, `/atom.xml`…). Exit code 3 when there is none |
| `life feed import <file.opml> [--notebook n] [--dry-run]` | Import the feeds of an OPML file, as feed readers export them: folders become categories, a URL a feed already has is skipped, new feeds go to the notebook `feeds` (made when missing). Nothing is fetched |
| `life feed export [file] [--archived]` | Write the feeds as an OPML file, which feed readers import (stdout without a file); categories become folders |
| `life feed status` | How the server last read each feed: when, when next, its entries (and unread ones) and the last error. Needs the server (`life login`) |
| `life feed refresh [ref]` | Ask the server to read a feed, or every feed, now; the new entries arrive with the next `life sync`. A feed not yet on the server is refused |
| `life feed entries [feed]... [--all] [--starred] [--category c] [-n 50]` | The entries synced from the server, newest first: the unread ones of every feed (or of those named, or of a category and below it); `--all` adds the read ones, `--starred` lists only starred ones. Muted feeds are left out unless named. `•` marks unread, `★` starred. The first column is the entry's ref |
| `life feed read <entry> [--keep-unread]` | Print an entry as text (title, feed, date, address, then its content or summary, links as `<url>`) and mark it read. `<entry>` is the ref `entries` shows, or 4 or more characters from the start or end of its ID |
| `life feed play <entry> [--keep-unread] [--print]` | Play an entry's video or audio attachment, else its YouTube video, in the player of `[player]` in `config.toml` (mpv, which reads YouTube through yt-dlp), and mark it read. The player runs on its own and the command returns at once. `--print` prints the command line and starts nothing (`--json`: the entry, the address and the command). An entry with nothing to play, or the player turned off: exit code 5; the player not installed: exit code 1 |
| `life feed mark read\|unread\|star\|unstar <entry>...` | Change entries' state; it syncs to your other devices |
| `life feed mark read --all [--feed f]... [--category c] [--older-than 7d]` | Mark every entry read (muted feeds left out unless named), or those of some feeds, of a category, or older than a number of days |
| `life bookmark browsers` | The browser profiles with bookmarks on this computer (Firefox, Chrome, Chromium, Brave, Edge, Vivaldi; Linux and Windows), each with its bookmark count; DEFAULT says which is the default browser and each browser's default profile |
| `life bookmark import [browser\|file] [--profile p] [--notebook n] [--dry-run]` | Import bookmarks from a browser (the default browser when none is named; its default profile unless `--profile`) or a file (an exported `.html`, a `places.sqlite`, a Chromium `Bookmarks`). Folders become categories under `Toolbar`, `Menu`, `Other` or `Mobile`; Firefox tags become tags; a URL already bookmarked is skipped. New bookmarks go to the notebook `bookmarks` (made when missing). Lists failures, or everything with `--dry-run` |
| `life bookmark export [file] [--archived]` | Write the bookmarks as an HTML bookmark file, which every browser imports (stdout without a file) |
| `life bookmark check [ref]... [--all] [--category c]` | Check whether links still work: the bookmarks named, those of a category (and below), or without either the ones due (never checked, or more than 30 days ago; a failed one after a day). `--all` checks every one. Lists the broken and moved links (see *Checking links*). Exit code 1 when no site answered (offline) |
| `life bookmark merge <keep> <ref>...` | Merge copies of one address into `keep`: their tags, links and notes are added to it, and they are deleted. Exit code 5 for a bookmark with another address |
| `life bookmark sync install [browser]... [--program p]` | Register `life` as the Life bookmarks extension's host with the browsers named, or every one found, and write the extension to `browser-extension/` in the data folder (see *Bookmarks in the browser*) |
| `life bookmark sync uninstall [browser]...` | Unregister `life` from the browsers named, or all |
| `life bookmark sync status` | Which browsers are found and registered, and each synced browser profile: its last sync, how many bookmarks are paired, and whether it is paused, held back or failing |
| `life bookmark sync pause\|resume\|allow\|forget <browser>` | Refuse a browser profile's syncs, take them again, let a held-back sync go ahead once, or forget the profile (its next sync pairs by URL again). `<browser>` is the profile's ID from `status` (or its start) or its browser's name when only one profile has it |
| `life bookmark sync extension <dir\|file.zip> [--browser chromium\|firefox]` | Write the extension unpacked into a folder (Chromium family) or as a zip (Firefox) |


A `<ref>` is a full ID, a unique ID prefix of 4 or more characters, or part of the
title as written, spaces included (case does not matter; for a memo without a
title, its first line). An exact
title match wins over partial ones. When several items match, `life` lets you pick
one: with `fzf` if it is installed, otherwise from a numbered list. Without a
terminal it exits with code 4 and lists the matches.

```sh
life memo "Buy milk"
life note new "Go tips" --tag dev/go --no-edit
echo "Save articles, read them offline." | life idea new "Read-later app"
life idea set read-later status=growing tags+=selfhost
life idea list
life idea show read-later
life idea promote read-later
```

Commands that create or change an item print its ID on stdout, and a short message
on stderr, so scripts can capture the ID:

```sh
id=$(life memo "Call the bank")
```

#### Life Markdown

`show` and the editor use the same text format: YAML frontmatter between `---`
lines, then the Markdown body.

```markdown
---
id: 01KA8K2Q7XG4M9T3V5W8Y0ZB1C
type: idea
title: Read-later app
collection: inbox
tags: [selfhost]
links: []
pinned: false
archived: false
status: growing
promoted_to: null
created: 2026-11-23T19:20:00.000+01:00
updated: 2026-11-23T19:41:12.345+01:00
rev: 0
---
Save articles, read them offline. See [[01KA7P3A0B1C2D3E4F5G6H7J8K]].
```

- The common fields come first, then the fields of the type (an empty one shows
  as `null`), then any other keys you add, sorted, then `created`, `updated` and
  `rev`. Times are shown in your time zone.
- Keys `life` does not know are kept as they are. Add `mood: curious` and it stays.
- `id`, `type`, `created`, `updated` and `rev` are read-only. If you change them in
  the editor, the change is undone with a warning. Use `convert` to change the type.
- `[[<id>]]` or `[[<id>|label]]` in the body links to another item.

Fields per type:

| Type | Fields |
| --- | --- |
| memo | `due` (date) |
| note | `source` (URL); `category` (levels joined by ` / `) |
| idea | `status`: seed, growing, ready, done, dropped; `promoted_to` (project ID) |
| project | `status`: planned, active, paused, done, cancelled; `start`, `due` (dates); `area`; `category`; `sources`, `websites` (lists of `http(s)://` URLs: where its source code is, its sites; at most 20 each) |
| work | The website fields as an article's (`status`, `published`, `summary`, `cover`); `project` (a project's ID: the work links to it, and on the site the project's title and link when the project is published); `role`, `client` (at most 200 characters); `start`, `end` (dates; end not before start); `url` (`http(s)://`: the work online); `sources` (`http(s)://` URLs, at most 20); `category` |
| gallery | The website fields as an article's (`status`, `published`, `summary`, `cover`). The body is the photo list: one line `![caption](attachment:<id>)` per photo, in the order shown; write a caption between the brackets, move a line to reorder. `life gallery attach <ref> <photo>…` adds each picture's line at the end |
| news | The website fields as an article's (`status`, `published`, `summary`, `cover`); `url` (`http(s)://`: where to read more; on the site `params.url`) |
| page | The website fields as an article's (`status`, `published`, `summary`, `cover`); `section` (the site section it belongs to; empty = the site's home); `path` (its place in that section: empty = the section's own page, else up to four levels such as `about` or `work/cv`, of lower-case letters, digits, `-` and `_`); `menu`: true, false (in the site's main menu); `weight` (its order there, −10000 to 10000) |
| article | `status`: draft, published; `published` (the publish date); `summary` (at most 1000 characters); `cover` (the ID of one of its attachments); `url` (where it first appeared, when that is elsewhere); `author`; `category`. Articles saved before v0.11 read as drafts, without their old `read_status`, `rating` and `site`; `set` refuses those keys |
| bookmark | `url` (any absolute URL: `https://…`, `file://…`, a `javascript:` bookmarklet); `site` (`http(s)://`); `category` (the folder); `read_status`: empty, or unread (on the read-later list), reading, read |
| feed | `url` (the feed, `http(s)://`); `kind`: rss, atom, json, youtube; `site` (`http(s)://`); `category`; `refresh` (minutes between reads, 15 to 10080; empty = the server's default); `open`: reader, original (the view its entries open in, in the app); `muted`: true, false (left out of the unread lists and counts); `hide` (words: a new entry whose title contains one, case ignored, arrives read; `life feed set` splits on spaces, the app's Manage feeds keeps phrases whole) |

Dates are written `YYYY-MM-DD`.

A note's, project's, article's, bookmark's or feed's `category` places it in a topic tree:
`Software Engineering / Tools`; each type has its own (`life project list
--category`, `life article categories`).
Any `/` separates levels and spaces are tidied, so `Software/Go` is stored as
`Software / Go`. Case is kept as you type it; filters ignore it.

The category commands work on the whole tree:

```console
$ life note categories tree
CATEGORY   NOTES
Drafts     0 (empty)
Home       3
  Garden   2
    Tools  1
$ life note categories mv Home House
moved category "Home": 3 notes now in "House"
$ life note categories rm "House / Garden"
removed category "House / Garden": 2 notes now in "House"
```

After the last command, `House / Garden / Tools` is `House / Tools`. A move or
removal changes each item like an edit, so it syncs to your other devices.
`Drafts` was made with `life note categories add Drafts`: an empty category
exists only on the device that made it.

#### Editing

`life <type> edit <ref>` writes the item to a buffer file in the state directory
(`~/.local/state/life/edits/<id>.md` on Linux) and opens your editor (`editor` in
`config.toml`, else `$VISUAL`, else `$EDITOR`, else `vi`).

- Saving without changes deletes the buffer and prints `no changes`.
- If the text does not parse or a field is invalid, the error is put at the top
  of the buffer as `# life:` lines and the editor opens again. Save an empty file
  to cancel.
- If the item changed while you were editing (a sync ran, or another command
  saved it), your edit is merged into it. Fields changed on both sides keep the
  other value, and yours is recorded for `life conflicts`; body lines changed on
  both sides keep the other text, and yours goes to a conflict copy. If the item
  was deleted meanwhile, it is restored with your edit.
- `life <type> new` uses the same flow, starting from a template. Leaving the
  template unchanged creates nothing.

The buffer stays until the edit finishes, so a crash or a closed terminal loses
nothing. `life recover` finds leftover buffers. It leaves alone a buffer that
another running process still has open (an editor started by another `life`
command, or the desktop app): `apply`, `resume` and `discard` refuse it, and the
interactive mode skips it.

| Command | Does |
| --- | --- |
| `life recover` | On a terminal, asks for each buffer: resume in the editor, apply as is, discard, or skip. Otherwise lists them |
| `life recover list` | List leftover buffers (`changed` means you typed something; `open in <program> (pid N)` means a running `life` or the desktop app still has it open) |
| `life recover apply <id>` | Save a buffer as it is |
| `life recover resume <id>` | Reopen a buffer in the editor |
| `life recover discard <id>` | Delete a buffer |

#### Changing fields with `set`

```sh
life project set "Read-later app" status=active due=2027-03-31
life note set "Go tips" tags+=golang,cli    # add tags
life note set "Go tips" tags-=cli           # remove a tag
life note set "Go tips" source=             # clear a field
life note set "Go tips" category="Software / Go"
life note set "Go tips" collection=work     # move to another notebook
life note set "Go tips" reviewed=true       # an extra field (value read as YAML)
life project set "Life Suite" sources+=https://github.com/me/life-suite   # add a URL
life project set "Life Suite" websites="https://a.org https://b.org"     # replace the list
```

`+=` and `-=` work on `tags` and `links` (values separated by commas) and on the
list fields `sources` and `websites` of projects (URLs separated by spaces). `type` and the read-only fields cannot be
set.

#### Templates

To start new items from your own template, put a Life Markdown file in the
templates directory (`~/.config/life/templates/<type>.md` on Linux). Every key is
optional; the ones present replace the defaults, and the body becomes the
starting body. For example `templates/project.md`:

```markdown
---
tags: [weekly]
status: active
---
## Goals

## Notes
```

#### Calendar, tasks, journal and contacts

Events, tasks and journal entries live in calendars, contacts in address books,
as iCalendar and vCard objects that phones and other apps read over CalDAV and
CardDAV. `life` edits only the properties you change and keeps every other line
of the object as it was.

```sh
life cal add "Dentist" --start "tomorrow 14:00" --location "Rue Haute 1"
life cal add "Standup" --start "mon 9:30" --duration 15m --rrule "FREQ=WEEKLY;BYDAY=MO,WE,FR"
life cal add "Holiday" --start 2026-12-24 --end 2026-12-26     # all day, last day included
life cal agenda                       # 7 days from today, repeats expanded; works offline
life cal agenda --from mon --days 5 --calendar work
life cal show dentist                 # Life Markdown; --raw prints the .ics as stored
life cal edit dentist
life cal mv dentist standup --to work # move events to another calendar

life task add "Call the bank" --due fri --priority 1
life task add "Buy tiles" --category errands
life task list                        # open tasks by due date; --today, --overdue, --all
life task list --category errands     # only the tasks with this category
life task done bank
life task mv bank --to errands        # to another task list

life journal today                    # opens today's entry, or starts one
echo "Long day." | life journal new "Monday" --date 2026-12-07
life journal list

life contact new "Ann Lee" --email ann@example.org --phone "+32 470 12 34 56" --no-edit
life contact find 0470                # name, e-mail, phone or company; spaces and +32/0 ignored
life contact edit ann

life reminders                        # what reminds you in the next 24 hours
life reminders --from mon --days 7
```

| Command | Does |
| --- | --- |
| `life cal agenda [--from d] [--to d\|--days n] [--calendar c]…` | Events overlapping the days shown (default: 7 days from today), recurrences expanded, sorted by start |
| `life cal add <summary> --start d [--end d\|--duration 1h] [--rrule r] [--location l] [--category c]… [--calendar c] [--edit]` | Add an event. A start without a time makes an all-day event; without an end a timed event lasts an hour. Text piped on stdin becomes the description. `--edit` opens it in the editor first |
| `life task add <summary> [--due d] [--start d] [--priority 1-9] [--category c]… [--list l] [--edit]` | Add a task. Tasks belong to no project (decision 0077) |
| `life task list [--today\|--overdue\|--all] [--category c] [--list l]…` | Open tasks by due date (a date-only due date counts as the end of that day; none last), then priority. `--today`: due by tonight; `--overdue`: past due; `--all`: completed and cancelled too; `--category`: only tasks with that category (exact; a `project:<id>` category from an older version is one too). Overdue dates are marked `!` |
| `life task done <ref>` | Mark completed (`STATUS:COMPLETED`, `COMPLETED`, `PERCENT-COMPLETE:100`). A repeating task is completed as a whole series, with a warning; completing one occurrence is *later* |
| `life journal today` | Edit today's entry, or start a new one in the editor |
| `life journal new [summary] [--date d] [--journal c] [--no-edit]` | Write an entry; opens the editor unless `--no-edit` or text is piped on stdin |
| `life journal list [--limit n]` | Entries, newest first, with their word count |
| `life contact list` / `find <query>` | Contacts by name; `find` matches name, e-mail, phone number and company (`raphael` finds Raphaël) |
| `life contact new [name] [--email e]… [--phone p]… [--org o] [--addressbook a] [--no-edit]` | Add a contact (vCard 4.0, or 3.0 in an address book holding only 3.0 cards) |
| `life <cal\|task\|journal\|contact> show <ref> [--raw]` | Life Markdown; `--raw` prints the iCalendar or vCard text byte for byte |
| `life <cal\|task\|journal\|contact> edit <ref>` | Edit in your editor, like items |
| `life <cal\|task\|journal\|contact> rm <ref> [--yes]` | Delete |
| `life <cal\|task\|journal\|contact> mv <ref>… --to <slug>` | Move to another calendar (task list, journal) or address book that takes them. The iCalendar or vCard text is kept byte for byte. All or none: a ref that matches nothing, or a collection that does not take them, moves nothing. One already there is said and left. Prints the IDs; `--json` prints the objects |

| `life reminders [--from d] [--days n]` | The reminders that come from `--from` (default now) for `--days` days (default 1), by time (decision 0091): an event's alarms (VALARM, as Thunderbird or DAVx⁵ set them), a task's alarms or else its due time, a memo's due date and, each morning, how many open tasks and memos are past due. `[notify]` in `config.toml` chooses which, a default reminder before events without an alarm, and the time of day reminders without a time come (`09:00`). It only lists them; the apps' notifications are *later* (v0.8.0) |

`life event` is the same as `life cal`, `life todo` as `life task`.

A `<ref>` works as for items: an ID, an ID prefix of 4 or more characters, the
object's UID, or part of its summary (a contact's name).

Dates accept `2026-12-01`, `2026-12-01 14:00`, `today`, `tomorrow` (`tmr`),
`yesterday`, `now`, a weekday (`fri`: the next one, today included),
`next fri`, `this week`, `next week`, `+3d`, `-1d`, `+2w`, and a time such as
`9:00`, `9am`, `2:30pm`, `noon` or `at 14:00` after any of these (a time alone
is today). `date_format` from `config.toml` is accepted too. A time takes your
time zone (`timezone` in `config.toml`, else the system's); write
`2026-12-01 14:00 UTC` or `… America/New_York` for another one. Durations are
`30m`, `1h30m`, `2d`, `1w`.

**Which calendar.** A new event, task or journal entry goes to `--calendar`
(`--list` for tasks, `--journal` for entries), else the default (`[defaults]`
in `config.toml`, else the one set with `life collections default`), else the
only calendar that takes that kind. When there is none, `life` creates
`personal` (it takes events, tasks and journal entries). When there are several
and none is the default, `life` lists them and exits with code 5:

```
$ life task add "buy milk"
life: 2 calendars take tasks and none is the default; choose one with --list:
  home                  Home
  work                  Work
or make one the default: life collections default <slug> --for task
```

Contacts work the same way with `--addressbook` and `contacts`. The full order
is in [configuration.md](configuration.md#default-collections).

**In the editor**, an event looks like this:

```markdown
---
id: 01KA8K2Q7XG4M9T3V5W8Y0ZB1D
kind: event
calendar: personal
uid: 5f1c2a90-3c11-4f7e-9d0a-2b9c1e4b7a10
summary: Dentist
start: 2026-12-08 14:00 Europe/Brussels
end: 2026-12-08 15:00 Europe/Brussels
all_day: false
location: Rue Haute 1
rrule: null
categories: []
status: null
task: null
updated: 2026-12-06T15:23:43.327+01:00
rev: 0
---
Bring the referral letter.
```

- Times show the zone they are stored in. A time you type without a zone keeps
  the zone the field had. An all-day event has dates only, and `end` is its
  last day. Moving `start` alone moves `end` with it.
- `id`, `kind`, `uid`, `updated` and `rev` are read-only. Changing `calendar`
  moves the entry to another calendar. Unknown keys are an error.
- Tasks have `summary`, `due`, `start`, `status` (`needs-action`, `in-process`,
  `completed`, `cancelled`), `priority` (1 highest to 9), `percent`,
  `categories` and `parent` (a task UID). Journal
  entries have `summary`, `date`, `mood` (`rough`, `meh`, `okay`, `good` or
  `great`; `null` for none) and `categories` (the app shows them as tags). Contacts have `name`,
  `given`, `family`, `org`, `title`, `emails`, `phones`, `urls` (websites), `addresses` (a list of
  `type`, `street`, `locality`, `region`, `code`, `country`), `birthday`
  (`1985-04-12`, or `--04-12` without a year) and `categories`. The body is
  the description (a contact's note).
- Changed occurrences of a repeating event and reminders are not shown; `life`
  warns that they exist and keeps them.
- If the entry changed while it was open (a sync ran), your changes are merged
  into it property by property, as a sync would.

#### Search, tags and links

```sh
life search ete                   # finds "Été à Paris": accents are ignored
life search "read later" proj*    # a phrase and a prefix
life search type:idea tag:selfhost status:growing
life search budget in:work before:2026-01-01
life search dentist type:event    # events, tasks, journal entries and contacts too
life tags                         # every tag with its number of items
life links "Go tips"              # outgoing links and backlinks
```

Search covers items, the summaries, descriptions and categories of events,
tasks and journal entries, and the names, e-mails and phone numbers of
contacts. Filters: `type:` (an item type, or `event`, `task`, `journal`,
`contact`), `tag:` (also matches child tags: `tag:dev` finds `dev/go`; for
events and tasks it matches categories), `status:`, `is:archived`, `is:pinned`,
`before:` and `after:` (creation date, `YYYY-MM-DD`), `in:<notebook>`.
`status:`, `is:` and `in:` apply to items only. Archived items are left out
unless `is:archived` is given. `--type`, `--tag` and `--limit` (default 50)
work as flags too.

`life links` takes an item, or the ID of an event, task, journal entry or
contact. A link to something that does not exist (deleted, or not synced yet)
is shown as missing, never as an error.

#### Attachments

Any file, up to 50 MB, can be attached to an item. Attaching prints the Markdown
that shows it in the body: an image with `![name](attachment:<id>)`; audio,
video, a PDF, a CSV, XLSX, ODS or XLS sheet, a DOCX or ODT document, a text file or an
STL 3D model with a shortcode,
`{{< attachment <id> >}}`, which the apps show with a player or viewer (see
"Shortcodes" below); any other file as a link `[name](attachment:<id>)`. Paste
those lines where you want them, or use `--insert` to add them at the end of
the body.

```sh
life note attach porto map.png tickets.pdf archive.zip
# ![map.png](attachment:01M96CZ5KYP66SVYWEQT6RR55J)
# {{< attachment 01M96CZ5MKDV6FPH3V5C9JA48W >}}
# [archive.zip](attachment:01M96CZ5MQ4R2D0SX3YH7W1K9E)
# attached 3 files to note "Porto trip"; paste the lines above into the body to show them
life note attach porto photo.jpg --insert
life note attachments porto
# ID          NAME         SIZE      TYPE             HERE
# 01M96CZ5KY  map.png      179.7 KB  image/png        yes
# 01M96CZ5MK  tickets.pdf  2.3 MB    application/pdf  no
life attachment get 01M96CZ5MK        # save as ./tickets.pdf; -o <file or dir>, -o - for stdout
life attachment open 01M96CZ5KY       # in its default program
life attachment rm 01M96CZ5KY --yes
```

| Command | Does |
| --- | --- |
| `life <type> attach <ref> <file>… [--insert]` | Attach files. Prints a reference per file, or with `--insert` adds them to the end of the body. A picture attached to a gallery always gets its photo line at the end of the list |
| `life <type> attachments <ref>` | List the item's attachments. `HERE` says whether the file is on this device |
| `life attachment get <id> [-o path] [--force]` | Save the file, under its own name unless `-o` says otherwise. Refuses to replace a file without `--force` |
| `life attachment open <id>` | Open a copy (in `~/.local/state/life/open/`) in the desktop's default program |
| `life attachment rm <id> [--yes]` | Delete the attachment and its file. References to it in bodies stay and show it as missing |

#### Shortcodes

A shortcode on a line of its own embeds an attachment in the desktop and Android
apps (decisions 0037, 0038). `attachment` picks the viewer from the file's type; naming
the viewer picks it yourself, and arguments set it up:

```markdown
{{< attachment 01M96CZ5MKDV6FPH3V5C9JA48W >}}
{{< audio 01M96CZ5MK… start=1:30 loop >}}
{{< video 01M96CZ5MK… width=60% muted poster=01M96CZ5KY… >}}
{{< pdf 01M96CZ5MK… page=3 height=50rem >}}
{{< sheet 01M96CZ5MK… sheet="Budget 2026" rows=50 header=false >}}
{{< doc 01M96CZ5MK… height=40rem >}}
{{< render 01M96CZ5MK… height=20rem >}}
{{< text 01M96CZ5MK… lang=go height=20rem >}}
{{< model 01M96CZ5MK… view=top color=#e0a040 wireframe >}}
```

| Viewer | Shows | Arguments |
| --- | --- | --- |
| `image` | the image | `width`, `alt`, `caption` |
| `audio` | a player | `start` (`90`, `1:30`, `1m30s`), `loop`, `caption` |
| `video` | a player as wide as the note (`width` makes it narrower) | `width`, `start`, `loop`, `muted`, `poster` (an image attachment's ID), `caption` |
| `pdf` | the pages (the first 200) | `page`, `height`, `caption` |
| `sheet` | a CSV (comma, semicolon or tab), XLSX, ODS or XLS (Excel 97–2003) sheet as a table, with a tab per sheet; the values saved in the file, formulas are not computed again; the first 500 rows and 50 columns | `sheet`, `rows`, `header=false`, `height`, `caption` |
| `doc` | a DOCX (Word) or ODT (LibreOffice Writer) document as text: headings, paragraphs, bold, italic, underline, strike-through, links, lists, tables and pictures (PNG, JPEG, GIF, WebP, BMP), with its number of words; not its layout, fonts, headers, footers, footnotes or comments. A long document shows its first part (decision 0057) | `height`, `caption` |
| `render` | an HTML, Markdown or SVG file rendered: HTML sanitised, Markdown as a text of its own, SVG as an image (the first MB; decision 0058). HTML and SVG files get it by type | `height`, `caption` |
| `text` | a text file highlighted as code, or a Markdown file rendered (the first MB) | `lang`, `height`, `caption` |
| `model` (or `stl`) | an STL file in 3D, with its size in mm and its number of triangles: drag to turn it, right-drag or two fingers to pan, pinch or click then wheel to zoom | `view` (`iso`, `front`, `top`, `side`), `color` (`#rgb` or `#rrggbb`), `wireframe`, `height`, `caption` |

Lengths are a number with `px`, `rem`, `em`, `%`, `vh` or `vw` (a bare number is
pixels). Quote a value with spaces (`sheet="Budget 2026"`). Every viewer sits in
the same frame: a header with the file's icon, its name (a click opens the file),
its size and what the viewer knows (pages, length, dimensions, rows, lines), and
an Open button; the `caption` goes under the viewer. An unknown viewer, a
shortcode without an ID and a deleted attachment show a framed warning line
instead. A plain link to an attachment, `[name](attachment:<id>)`, shows as a
chip with the file's icon and size, struck through when the attachment was
deleted; the Attachments panel shows the same icons. In the CLI and in exports a
shortcode is plain text. Old Word `.doc` files and Excel 95 or older `.xls` files are
links.

An attachment `<id>` is a full ID or a unique prefix of 4 or more characters;
`life <type> attachments` lists them. Several matches exit with code 4. A file
over 50 MB is refused with exit code 5.

The files live in `blobs/` next to the database and sync through the server.
Another device receives the list at once and downloads a file the first time
you need it (`get`, `open`, or showing it in the desktop app); `HERE` is `no`
until then. Set `sync.attachments = "all"` in `config.toml` to download every
file after each sync instead. A device uploads a file before it sends the
attachment, so whatever another device lists, it can download.

An attachment cannot be changed: attach the new file and delete the old one.
Deleting an item keeps its attachments; `life doctor` lists those, and
`life attachment rm` deletes them. Deleting an attachment in the app takes its
references out of its item's text; `life attachment rm` leaves its shortcode
or link there, where the note shows "Missing attachment"; `life doctor`
lists the items that name attachments that no longer exist.

Deleting or replacing an attachment deletes its file (decision 0144), unless
another attachment has the same content: at once on this device, with the copy
made by `open`; on your other devices when they sync; on the server with its
daily cleanup, once the file is a day old. Backups and exports made before keep
it, and nothing else does: a file deleted by mistake comes back only from a
backup. If a file held a real password, change the password too.

#### Notebooks, calendars and address books

Items live in notebooks, events, tasks and journal entries in calendars,
contacts in address books. The default notebook (`inbox`, or
`defaults.notebook` in `config.toml`) is created on first use.

```sh
life collections list                 # all three kinds; --kind calendar for one
life collections new work --name "Work"
life note new "Q1 plan" --collection work --no-edit
life collections rename work job      # items move with it
life collections rm job               # only when empty
life collections new family --kind calendar --components event,task
life collections new friends --kind addressbook
```

Default collections are kept per device in the database (the desktop app
shares them); a `[defaults]` key in `config.toml` wins over them:

```sh
life collections default                     # each default and where it comes from
life collections default work --for task     # a calendar needs --for (event, task, journal)
life collections default friends             # a notebook or address book needs none
life collections default --clear --for task
```

```
$ life collections default
FOR              SLUG   NAME  FROM
items            inbox        built in
events                        none: asks when there are several
tasks            work   Work  this device
journal entries  home   Home  the only one
contacts                      none: asks when there are several
```

`life collections list` shows what each collection holds and what it is the
default for (DEFAULT FOR). `rename` changes the slug, which is part of the
collection's DAV URL: DAV clients that have it must add it again.

A calendar takes events, tasks and journal entries unless `--components` says
otherwise. When a notebook and a calendar share a slug, `rename` and `rm` need
`--kind`. A calendar or address book with entries cannot be deleted from
`life`; delete or move its entries first. Using an unknown notebook is an error
(exit code 5), an unknown calendar is not found (exit code 3); create it
first.

#### Export and import

```sh
life export ~/life-export             # Markdown, iCalendar, vCard, attachments + manifest.json
life export ~/life-export --git       # also commit the result (git init on first use)
life import ~/life-export --dry-run   # show what would happen
life import ~/life-export
```

- The folder must be missing, empty, or an earlier export, whose content is
  replaced (a `.git` folder is kept). With `--git`, an export without changes
  makes no commit.
- Items are written to `items/<type>/<year>/<id>--<title>.md`, notebooks to
  `notebooks/<slug>/collection.json`. Times are in UTC so the files do not depend
  on your time zone. Events, tasks and journal entries go to
  `calendars/<slug>/<file>.ics`, contacts to `addressbooks/<slug>/<file>.vcf`,
  byte for byte as stored.
- Export is one-way: editing the files changes nothing until you run `import`.
- Import adds what is missing and never overwrites. An item that differs from
  your local copy is reported as a conflict and left alone, and `import` then
  exits with code 1. Importing into an empty database restores everything.
- Calendar and contact files carry no ID, so they are matched by calendar and
  file name: different text there is a conflict, and so is a new file whose UID
  another entry of the calendar already has. A file that is not valid, or that
  the calendar does not take, is skipped (exit code 1).
- Attachments go to `attachments/attachments.json`, with each file once as
  `attachments/<sha256>`. Files not on this device are downloaded for the
  export; one that cannot be (not paired, or not on the server yet) is listed in
  `manifest.json` under `missing_files`, with a warning. Import checks each
  file's size and SHA-256, and skips an attachment whose file is missing or
  damaged (exit code 1). Exports made before attachments (`"format": 1`) import
  as before.

#### Import a folder of Markdown notes

```sh
life import --markdown ~/notes --dry-run      # what would happen, one line per file
life import --markdown ~/notes                # into the notebook "notes"
life import --markdown ~/notes --notebook kb  # another notebook (created when missing)
life note categories                          # the categories it found
life import --markdown ~/projects-md --type project  # as projects (memo, note, project, idea, article, bookmark, feed)
```

Every `.md` file becomes a note, or an item of the `--type` given (`.git`,
`.github`, `.obsidian` and `node_modules` are skipped):

- **Frontmatter.** `title`, `category` (or `categories`), `tags`, `source` (a
  URL), `created` or `date`, `updated` or `lastmod` fill the note's fields. Any
  other key (`description`, `author`, …) is kept as a field of the note. Keys
  Life sets itself (`id`, `type`, `links`, …) are left out with a note in the
  output. Frontmatter that is not valid YAML is read line by line and marked
  `frontmatter read leniently`.
- **Title.** The frontmatter's, else the first `# heading` (removed from the
  text), else the file name, or the folder's for a `README.md`.
- **Category.** The folders give it, leaving out the top folder all notes
  share, and win over the frontmatter: `inbox/web-services/firebase/README.md`
  → `Web Services`, `inbox/home-and-garden/bonsai/README.md` → `Home and
  Garden`. A frontmatter category that differs is kept in the field
  `frontmatter_category`. A note with no folder of its own keeps its
  frontmatter category. Spellings that differ only in case or a plural `s` are
  made one (the most used wins); the summary lists them.
- **Dates.** From the frontmatter (a date alone is midnight in your time
  zone), else the file's first and last git commit,
  else the file's modification time.
- **Files.** Images and files a note links to become its attachments and the
  links point at them. Files no note links to are left out and listed after the
  table (`skipped` with `--json`): link one from a note to import it. A linked file that
  looks like it holds a password, token or key is imported, and its note's line
  says `may hold credentials`, without the value: check it before you go on, best
  with `--dry-run` first. Links from one note to another become `[[…]]` links.
- **Again.** Each note keeps its path in the field `imported_from`. Running the
  import again adds only files not imported before; it never changes a note.
- **Other types** (`--type`, decision 0084). Frontmatter keys named as a field
  of the type fill it: a project's `status`, `start`, `due`, `area`; an
  article's `url`, `author`, `status`, `published`, `summary` (an old file's
  `read_status`, `rating` and `site` become `imported_read_status` and so on); an
  idea's `status`; a memo's `due`; a bookmark's `url`, `site`, `read_status`; a
  feed's `url`, `kind`, `site`, `refresh`, `open`, `muted`, `hide`. A value the field refuses (`status: someday`
  on a project) stays a field of the item and the line says why, ending in
  `kept as an extra key`. Projects, articles, bookmarks and feeds get the category like
  notes; memos and ideas have none, so the folders become one tag:
  `home/garden/pond.md` → `home/garden`. `source` is a plain field except on
  notes. A memo's title becomes the first line of its text. A file imported
  before is skipped whatever the type it was imported as.

The table shows each file's action (`add`, `exists`, `failed`), title,
category and anything to look at; the files left out and the summary go to stderr. The exit code is
1 if a file could not be imported, 2 for an unknown `--type`.

All your devices and the server need a build with categories (decision 0041)
before notes with one sync: an older build cannot read them.

#### Bookmarks from the browser

`life bookmark import` brings a browser's bookmarks in as bookmark items (decision
0113). The browser can stay open: its files are only read.

```sh
life bookmark browsers                       # which browsers and profiles were found
life bookmark import --dry-run               # the default browser: what would come in
life bookmark import                         # import it
life bookmark import firefox --profile work  # another browser or profile
life bookmark import ~/bookmarks.html        # an exported file (any browser)
life bookmark export ~/life-bookmarks.html   # back out, for any browser to import
```

```text
$ life bookmark browsers
BROWSER   PROFILE   DEFAULT  INSTALL  BOOKMARKS  FILE
chromium  Person 1  profile  system   3          /home/me/.config/chromium/Default/Bookmarks
$ life bookmark import chromium --dry-run
ACTION  TITLE  CATEGORY       URL                                DETAIL
add     Go     Toolbar        https://go.dev/
add     Delve  Toolbar / Dev  https://github.com/go-delve/delve
add     LWN    Other          https://lwn.net/
would import 3 bookmark(s) from Chromium (Person 1) into bookmarks; 0 saved already, 0 duplicate(s), 0 failed
```

- **Folders** become the bookmark's `category`, below the browser's root folder,
  named the same in every browser and language: `Toolbar` (the bookmarks bar),
  `Menu` (Firefox's bookmarks menu), `Other` and `Mobile`. A `/` in a folder's
  name becomes `-`, since it would start a new level.
- **Firefox tags** become tags. Firefox's smart folders (`place:` queries) and
  separators are left out; bookmarklets (`javascript:`) come in.
- **Once per URL.** A URL a bookmark already has, archived ones included, is not
  added again, and a URL the browser has in several folders comes in once, from the
  first. `http` and `https`, `www.`, a trailing slash and tracking parameters
  (`utm_…`, `fbclid`…) do not make URLs different. Running the import again adds
  only new bookmarks; it never changes or removes one.
- **Dates.** A bookmark keeps the date the browser added it as its `created`.
- **HTML files.** In a browser's export, the folder marked as the toolbar is
  `Toolbar`, the one marked as other bookmarks `Other`, and everything else at the
  top `Menu` (Firefox writes its menu there). A file without those marks keeps its
  own folders. `life bookmark export` writes the same way, so a file it writes
  reads back as it was, except `Mobile` and categories outside the four roots,
  which come back under `Menu`.

#### Bookmarks in the browser

The Life bookmarks extension keeps a browser's bookmarks and yours the same, both
ways (decision 0115), in Firefox and the Chromium family (Chrome, Chromium, Brave,
Edge, Vivaldi) on Linux and Windows. It syncs when the browser starts, a few seconds
after its bookmarks change, and every five minutes (for changes made in Life). The
extension cannot reach your data by itself: each time, the browser starts `life`,
which does the sync on this computer's database. So the `life` program must be
installed (the desktop app alone is not enough), and Flatpak and Snap browsers, whose
sandbox does not run programs outside it, cannot sync.

1. Register `life` with your browsers. This also writes the extension to
   `browser-extension/` in life's data folder (`~/.local/share/life` on Linux):

   ```text
   $ life bookmark sync install
   Registered /usr/bin/life with Firefox, Brave.
   Chromium family: open the extensions page (chrome://extensions, brave://extensions…),
   turn on Developer mode, Load unpacked: /home/me/.local/share/life/browser-extension/chromium
   Firefox: install /home/me/.local/share/life/browser-extension/firefox.zip (see docs/setup.md, Bookmarks in the browser)
   ```

   The desktop app does the same: Bookmarks → the sync button (↻) → *Set up these
   browsers*. Run it again after moving `life` to another folder.
2. Add the extension to the browser:
   - **Chrome, Chromium, Brave, Edge, Vivaldi:** open the extensions page, turn on
     *Developer mode*, choose *Load unpacked* and pick the `chromium` folder above.
     After updating Life, run `life bookmark sync install` again and press the
     extension's reload button.
   - **Firefox:** a release Firefox installs only extensions signed by Mozilla; a
     signed Life bookmarks is *later*. Until then, either load it for this session
     (`about:debugging` → *This Firefox* → *Load Temporary Add-on…* → `firefox.zip`;
     it goes away when Firefox quits), or in Firefox Developer Edition or Nightly set
     `xpinstall.signatures.required` to `false` in `about:config` and install
     `firefox.zip` from *Add-ons* → ⚙ → *Install Add-on From File…*.
3. The first sync starts at once. The extension's button shows how it went, with
   *Sync now*.

```text
$ life bookmark sync status
BROWSER   FOUND  REGISTERED  PROGRAM
firefox   no     no
chrome    no     no
chromium  no     no
brave     yes    yes         /usr/bin/life
edge      no     no
vivaldi   no     no

ID          BROWSER    LAST SYNC         PAIRED  STATE
b24acf94-e  Brave 156  2026-12-18 02:11  3       ok
```

How the two sides are kept the same:

- **The first sync** of a browser profile pairs each of its bookmarks with the
  bookmark that has its URL (as the import compares them: `http`/`https`, `www.`, a
  trailing slash and tracking parameters do not count). Where the two differ, Life's
  title and category win, except that a bookmark without a category in Life takes the
  browser's folder. The browser's other bookmarks become bookmarks in the notebook
  `bookmarks`; Life's other bookmarks are added to the browser. A URL the browser has
  twice is synced once; the second copy is left alone. Nothing is removed by a first
  sync.
- **After that**, a change on either side goes to the other: the title, the URL, and
  the folder, which is the category (`Toolbar / Dev` is the folder *Dev* on the
  bookmarks bar). When both sides changed the same thing since the last sync, Life's
  change wins.
- **Removing.** A bookmark removed in the browser is archived in Life (unarchive it
  and it comes back). A bookmark archived or deleted in Life is removed from the
  browser. If the other side changed it in the meantime, it is kept and comes back
  instead.
- **Folders.** A category is created as folders where needed. A category that starts
  with none of the root folders goes under *Other bookmarks* (`Dev / Go` becomes
  *Other bookmarks › Dev › Go*); a category under `Menu` goes under *Other
  bookmarks › Menu* in the Chromium family, which has no bookmarks menu. A folder that
  a sync empties is removed; other empty folders are left alone.
- **Safety.** A sync that would remove more than 20 bookmarks (and more than a tenth
  of those paired) is held back, as when a browser lost its bookmarks. `life
  bookmark sync status` says why; `life bookmark sync allow <browser>` (or *Allow* in
  the app) lets the next sync go ahead.
- **Several browsers** each sync with Life, and so with each other through it. If a
  browser also syncs its bookmarks across computers itself (Firefox Sync, Chrome
  sync), set up Life's sync for it on one computer only: on two, each would add the
  bookmarks the other added, and the browser's sync would bring the copies over
  (Life then leaves the second copy of a URL alone, but the browser keeps both).
- **Not synced:** separators, the order inside a folder (Life adds new bookmarks at
  the end), Firefox tags, and descriptions. Pause a browser with `life bookmark sync
  pause <browser>`.

#### Checking links

Pages move and disappear. The desktop app checks your bookmarks' links in the
background, about once a month each, one site at a time (decision 0119; Settings →
Appearance → *Check bookmark links*, `app.link_checks`). *Broken links* in
Bookmarks lists the pages that are gone, or that did not answer twice in a row. A
moved page shows where it went, with *Fix URL*. The same check fetches each
page's description and picture for the details and the cards; a card or triage
card not checked yet is checked when it shows, so its picture comes at once. What
it finds stays on that computer. The phone does not check. From the terminal:

```console
$ life bookmark check --category Other --all
checking 154 address(es)…
  25/154
  …
checked 154: 3 ok, 1 moved, 2 gone, 147 error, 1 restricted
ID          TITLE                  LINK                                    URL
01KBS35DF8  A page that is gone    gone 404                                http://127.0.0.1:8765/gone
01KBS35GD0  Deleted blog post      gone 404                                http://127.0.0.1:8765/gone2
01KBS35EEG  An article that moved  moved → http://127.0.0.1:8765/new-home  http://127.0.0.1:8765/moved
```

- **ok**, **moved** (a permanent redirect, 301 or 308, to another address),
  **gone** (404 or 410), **error** (no answer: a broken link from the second time
  in a row), **restricted** (the site refuses robots: 401, 403, 405, 406, 429; the
  page may well be fine) and **skipped** (not a web address).
- Each address is asked once, however many bookmarks have it. A check that reaches
  no site at all (offline) stores nothing and exits with code 1.
- `life bookmark list --view broken` lists what the checks found;
  `life bookmark merge <keep> <ref>...` merges copies of one address.

#### Reading feeds

Your server reads the feeds (every hour by default, see `lifed serve` above), and
their entries reach each device when it syncs. In the terminal:

```console
$ life feed entries xkcd
REF            DATE        FEED      TITLE
fwewrv8gc7  •  2026-12-16  xkcd.com  Internet Friends
er27d6638g  •  2026-12-14  xkcd.com  Helicopter Tree Trimming
$ life feed read fwewrv8gc7
Internet Friends
xkcd.com · 2026-12-16
https://xkcd.com/3338/
…
$ life feed mark star fwewrv8gc7
1 entry marked starred
$ life feed mark read --all --feed xkcd
4 entries marked read
```

`life feed read` marks the entry read; `--keep-unread` does not. The app's Feeds
screen does the same with the mouse or J, K, M, S and O (see *Desktop app*).

Videos and podcasts play in [mpv](https://mpv.io), which reads YouTube through
[yt-dlp](https://github.com/yt-dlp/yt-dlp); install both (`sudo apt install mpv`,
and yt-dlp from its releases, as Debian's is often too old for YouTube). Choose the
quality in `config.toml` (see [configuration.md](configuration.md), `[player]`), or in
the app's Settings → Configuration → Video player:

```toml
[player]
quality = "720"
```

```console
$ life feed entries Blender -n 1
REF            DATE        FEED     TITLE
vmedtr78tp  •  2026-11-14  Blender  Grease Pencil + Performance | Blender Today LIVE #293
$ life feed play vmedtr78tp
Playing "Grease Pencil + Performance | Blender Today LIVE #293" in mpv
$ life feed play --print vmedtr78tp
mpv --force-window=immediate '--ytdl-format=bestvideo[height<=?720]+bestaudio/best[height<=?720]/best' 'https://www.youtube.com/watch?v=xJmovF_l1fY'
```

In the app, a video's picture, Play and P start it in mpv; Open in the browser is
still there. A podcast plays its audio in a small mpv window, which you close to
stop it.

#### Website (Hugo)

`life site` builds a static website from the items you mark as published. It
needs [Hugo](https://gohugo.io/installation/), extended edition. Use a recent
release: most themes on [themes.gohugo.io](https://themes.gohugo.io) need Hugo
0.146 or newer, and Debian 13's `apt install hugo` gives 0.131. Download
`hugo_extended_<version>_linux-amd64.tar.gz` from the
[releases](https://github.com/gohugoio/hugo/releases), check it against the
release's `checksums.txt`, and put `hugo` in a folder on your `PATH` before
`/usr/bin` (`~/.local/bin`). An app started from the desktop menu may not have
that folder on its `PATH`: then set `hugo = "/home/<you>/.local/bin/hugo"` in
the site's `site.toml`. Hugo runs with its own folder first on its `PATH`, so
programs a theme needs that you install next to it, such as Dart Sass
(`sass`), are found too.

```sh
life note publish "Bonsai watering"           # mark items (unpublish takes them off)
life idea publish read-later
life site init ~/sites/garden --title Garden --description "Notes that grow." --license MIT   # title, slogan, license → hugo.toml
# created site in ~/sites/garden with 5 sections
life site theme ~/sites/garden https://github.com/theNewDynamic/gohugo-theme-ananke/archive/refs/tags/v2.11.2.tar.gz
# installed theme "gohugo-theme-ananke" in ~/sites/garden/themes/gohugo-theme-ananke
life site build ~/sites/garden --dry-run      # the pages, nothing written
# /notes/bonsai-watering/                   note     Bonsai watering
# /ideas/self-hosted-read-later/            idea     Self-hosted read-later
# 2 pages; 0 files of earlier builds would be removed
life site build ~/sites/garden                # content/ and then hugo → ~/sites/garden/public/
life site serve ~/sites/garden                # preview on http://localhost:1313/ (Ctrl-C stops)
```

- **What goes on the site.** An article, a page, a news item, a work item or a gallery is on the
  site when its status is `published` and its publish date is today or
  earlier: `life article publish <ref> [--on day]` (or `life page|news|work|gallery
  publish …`) publishes it, `unpublish` makes it a draft; a later date
  schedules it, and the first build on that day puts it on the site (each
  build lists what is scheduled). Its page has the publish date, the summary
  as its description and the cover attachment as its cover; an article's
  `url` is the canonical address, a news item's the link to read more, a work's the work online. Memos, notes, ideas, projects and whiteboards are
  published when their frontmatter has `publish: true`: `life <type> publish
  <ref>` adds it, `unpublish` removes it; the globe button in the app's item
  view does the same, and `life <type> set <ref> publish=true` or the editor
  work too. Tasks, events, journal entries, contacts, bookmarks and feeds
  never go on the site. Both sync like any other field. The site groups them by type: published notes
  go to `/notes/`, projects to `/projects/`, articles to `/articles/`,
  news to `/news/`, work to `/work/`, galleries to `/galleries/`, whiteboards to `/whiteboards/`, whatever
  notebook they are in, and a type with nothing published has no section. To
  group by notebook instead, give `--notebook <slug>` (repeatable) to `init`;
  a section can also take only some types of some notebooks (see
  [configuration](configuration.md#website-sitetoml)). Every build lists the
  marked items no section takes. Archived items are left out unless the
  section sets `include_archived = true`.
- **Pages.** Each item becomes `content/<section>/<slug>/index.md`, with the
  attachments its text uses next to it. The slug comes from the title (set the
  field `slug` to choose it). Three more fields of your own go on the page:
  `description` (`life note set <ref> "description=…"`), which themes show
  as its summary, `cover` (`true` for the first image the text uses, or
  that image's file name), for themes that show a cover, and `announce`
  (`true`), for themes whose feed then dates the item from its last change,
  to announce a rewrite. No other field you add is published. Links to other published items become links to
  their pages; a link to an item that is not published shows only its label,
  never the item's title. Images, files and shortcodes (`{{< video … >}}`)
  work on the site as in the app, with the same shortcode names: image,
  audio, video and PDF are shown, a sheet (CSV, XLSX, ODS or XLS) is a table (the
  first 500 rows and 50 columns at most, or `rows=`), a text file is
  highlighted, a document (DOCX or ODT) is its text as in the app, read
  when the site is built, an HTML or SVG file and a `render` block's output
  are rendered by the build as in the app (Markdown ones by Hugo), and a 3D
  model is a download link (the site has no 3D viewer).
  Alerts (`> [!NOTE]`) get the classes `markdown-alert` and
  `markdown-alert-<type>`, as GitHub's: the theme styles them, from
  `layouts/_default/_markup/render-blockquote-alert.html`, which the build writes;
  other block quotes stay the theme's. Math is typeset by Hugo when it
  builds (MathML, no script; Hugo 0.132 or newer), through the `life-math`
  shortcode the build writes. Diagrams are drawn in the visitor's browser:
  a section with one gets `static/life/diagrams.js`, `mermaid.min.js` and
  `viz-global.js` (about 7 MB, served from the site itself); a page loads
  them only when it has a diagram, and shows the source without script.
- **Galleries and whiteboards.** A gallery's photos are a grid of
  thumbnails (Hugo makes them, turned upright as the camera says); a click
  opens the photo in a lightbox with its caption, ‹ › and the arrow keys
  go through them, a swipe on a phone too. Text between photos stays text
  and splits the grid. A whiteboard's page shows the board in a frame you
  drag to move and zoom with the wheel, a pinch, + and − or double-click,
  with Fit, full screen and the SVG itself; without script it is the
  picture. A gallery's first photo and a whiteboard's picture are their
  cover unless you choose one. A section that takes only galleries and
  whiteboards (as `galleries` and `whiteboards` on a new site) starts
  its page with `{{< life-thumbs >}}`: its pages as thumbnails of their
  covers, above the theme's own list (take the line out of
  `content/<section>/_index.md` to keep only the theme's).
- **Where a photo was taken stays private.** The copies of JPEG, PNG and
  WebP pictures the build puts on the site have their GPS location
  removed, on every page: the rest of the EXIF data (camera, date,
  orientation) stays, an XMP packet that names GPS is left out. The
  attachments in Life keep everything.
- **Your files are safe.** The build records what it writes in
  `.life-site/generated.json`. It removes pages you unpublished, and never
  overwrites a file it did not write (nor one it wrote that you changed since): a page that would stops the build with an
  error and nothing changes. Add your own pages (`content/about.md`) and edit
  `hugo.toml` freely; your `content/<section>/_index.md` replaces the generated
  one.
- **Themes.** `life site theme <dir> <source>` installs or replaces the theme
  from a git URL (cloned), a `.zip`/`.tar.gz`/`.tgz` (path or URL) or a folder,
  and sets `theme` in `hugo.toml`. Without `<source>` it installs the last one
  again (to update). If the theme says it needs a newer Hugo than yours
  (`min_version` or `[module.hugoVersion]` in its `theme.toml` or config),
  `life` warns at install and at each build, and a failed build ends with that
  as its likely cause. Some old themes fail on any recent Hugo (they use
  template fields Hugo has removed, such as `.Dir`) without saying so: pick a
  maintained theme. Many themes also need programs besides Hugo to build their
  CSS: [Dart Sass](https://gohugo.io/functions/css/sass/) for SCSS ("Dart Sass
  not found"), or PostCSS or Tailwind CSS installed with `npm install` in the
  site folder ("PostCSS not found", "tailwindcss is not whitelisted"); the
  theme's README says which. Themes that load their parts as Hugo Modules
  ("partial … not found") are not supported.
  Themes that work only as Hugo modules are not supported.
- **Menu.** Each build gives the theme a menu of the sections it builds, in
  `site.toml` order: `params.navigation` and `menus.main`. A menu you set in
  your Hugo config replaces it. `menu = false` on a section (or Settings →
  Website → Sections → edit → *In the site's menu*) leaves it out of the
  menu; it is still built and published. With a site per section the build
  also gives `params.mainURL`, the `home` section's address, so a theme
  that links its title there (lunar) still leads home when `home` is out of
  the menu.
- **Page sections.** A section with `kind = "page"` takes no items: it is a
  page you write, such as a home or an about page, and the menu links to it.
  `init --page about` adds one, as does *Add page section* in the app. The
  first build writes `content/about/_index.md` with its title; then it is
  yours to edit, and builds never touch it again, unless a page item takes
  its place (below).
- **Pages as items.** A page item (`life page new "About"`) is a page of the
  site you write in Life, synced and searched like your other items. Its
  `section` and `path` say where it goes: no section and no path is the
  site's home page (`content/_index.md`; with a site per section the `home`
  section's), a section and no path that section's own page
  (`content/<section>/_index.md`), and a path a page under it
  (`content/<section>/<path>/index.md`, at `/<section>/<path>/`). `menu=true`
  puts it in the main menu at its `weight`. Publish it as an article (`life
  page publish <ref>`). A page whose section is not in `site.toml`, or whose
  place an older page has, is listed with the items no section takes. When a
  page item would replace a section page you wrote or changed, the build
  stops and says to move it in first:

  ```sh
  life site import-pages ~/sites/garden --dry-run   # what would move
  life site import-pages ~/sites/garden             # move them: page items, files removed
  ```

  Every page you wrote (a page section's pages, an items section's
  introduction, and with one site the pages in `content/` outside the
  sections) becomes a published page item at its place, with its title,
  description (as the summary), date, draft state, weight, menu and tags;
  `layout` and `type`, the theme's template for the page (`layout: about`),
  stay on the page; other frontmatter keys become extra keys, which the
  site does not publish. The
  files of its page bundle become attachments, and the links to them
  (`](photo.jpg)`, `{{< image src="photo.jpg" >}}`) point at them. The file is
  then removed; the next build writes the place from the item. Pages a build
  wrote and nobody changed, names Life cannot hold (capitals, spaces) and
  places a page item already has are left where they are. Settings → Website
  → *Move pages into Life…* does the same.
- **A site per (sub)domain.** `init --domains` makes every section a Hugo site
  of its own, for themes that serve each part of a site on its own domain
  (`notes.example.org`, `projects.example.org`): the page section `home` is
  the site of the main domain (`example.org`), always there and first (a build
  adds it back to `site.toml` and says so; the app neither removes nor renames
  it), the shared Hugo settings are in `config.yaml`, and each section has
  its own `sections/<name>/config.yaml` (set its `baseURL` there; it also
  sets `params.content: <name>`, which tells a theme like lunar which kind of
  site it is). `build` writes `public/<name>/` per section; `serve` runs one
  preview server per section, on ports 1313, 1314, … in `site.toml` order
  (`port = …` in a section changes it), and the menu links between them.
  A build clears the rest of the output folder, so `--dest` must be a folder
  for the site only. A
  section whose port is taken stops them all with Hugo's "address already in
  use".

  ```sh
  life site init ~/sites/me --domains --page about --title Me --theme ~/projects/lunar-theme
  # created site in ~/sites/me with 7 sections
  life site build ~/sites/me        # public/home/, public/about/, public/notes/, …
  life site serve ~/sites/me
  # home         http://127.0.0.1:1313/
  # about        http://127.0.0.1:1314/
  # notes        http://127.0.0.1:1316/
  ```

- **Changing the layout.** `life site layout <dir> single|domains` switches an
  existing site between one Hugo site and a site per section (Settings →
  Website → *Change layout…* in the app, which shows the plan first). The
  Hugo config stays the same file: the one site's, or the one every section
  shares, so your comments and settings stay; the main domain's `baseURL`
  moves between it and `sections/home/config.yaml`. Pages and files move
  between `content/` and `sections/<name>/`: the site's own pages become the
  `home` section's, and back. The site's `static/`, `layouts/`, `data/` … are
  copied into every section, and merged back when the copies are the same.
  Nothing is overwritten: a file in the way stops the switch before anything
  moves (exit code 1, the files named). `--dry-run` lists what would move;
  build the site afterwards.

  ```sh
  life site layout ~/sites/me domains --dry-run
  # move  content/_index.md -> sections/home/content/_index.md
  # move  content/about/_index.md -> sections/about/content/_index.md
  # note: hugo.toml stays the Hugo config every section shares; each section gets sections/<name>/config.yaml for its own baseURL
  # note: the page section "home" is the main domain's site, first; it takes the site's own pages and its baseURL
  # 2 files would move or be copied; nothing changed
  life site layout ~/sites/me domains
  ```

- **Publishing.** `public/` is a static site: copy it anywhere (`--dest <dir>`
  writes it elsewhere). Set `baseURL` in `hugo.toml` to the address it will be
  served from. `build --no-hugo` writes `content/` only; run it while `life
  site serve` runs to see changed items. Or publish it from GitHub, as below.

##### Publish from GitHub, as Docker images

`life site push` sends the site folder to a GitHub repository of its own.
GitHub Actions then builds the site with the Hugo version of your computer and
puts the result in Docker images on GitHub's registry, which your server pulls
(decision 0143):

- one site (`layout = "single"`): one image with the content of `public/`,
  `ghcr.io/<owner>/<repo>`;
- a site per section: one image per folder of `public/`,
  `ghcr.io/<owner>/<repo>-home`, `ghcr.io/<owner>/<repo>-notes`, …

On your computer, once:

1. Create an empty repository on GitHub. Make it private: it holds the text
   of your pages, and a page you unpublish stays in its history.
2. Set the real address as `baseURL`: in the Hugo config, or in each
   `sections/<name>/config.yaml` with a site per section. A push refuses a
   site whose address is still `localhost`.
3. Set the folder up and publish. `git` must be able to push without asking:
   an SSH key in your agent, or the repository's `https://` URL and a stored
   login.

```sh
life site github ~/sites/me alexandre/me     # git init, remote origin, and the files below
# .github/workflows/site.yml
# deploy/Dockerfile
# deploy/compose.yaml
# deploy/me-update.service
# deploy/me-update.timer
# deploy/nginx.conf
life site push ~/sites/me                    # build, commit, push
# pushed 1e99605 (46 files); GitHub builds the images: https://github.com/alexandre/me/actions
# ghcr.io/alexandre/me
```

In the app: Settings → Website → *Publish with GitHub* connects the repository
(`life site github`) and lists the images with their addresses and server
ports; *Show server files* opens `deploy/`; the addresses are in the Advanced
tab.

Then `life site push`, or *Publish* in the app's Website area, publishes what
changed. It commits everything in the site folder that `.gitignore` does not
name; `public/` is never pushed. When only the build's number changed, it makes
no commit. A scheduled item goes online with the first push on or after its
day: GitHub cannot read your items.

On the server (Docker with Compose, and systemd), once, after the first images
are built:

```sh
sudo mkdir -p /opt/me                        # the repository's name, in lower case
sudo cp compose.yaml /opt/me/                # from the site folder's deploy/
sudo cp me-update.service me-update.timer /etc/systemd/system/
sudo docker login ghcr.io -u alexandre       # password: a personal access token (classic) with read:packages
sudo systemctl daemon-reload
sudo systemctl enable --now me-update.timer
```

The timer looks for new images every five minutes and restarts what changed.
In the container a site is on port 80. Each has its own port of `127.0.0.1` (`compose.yaml` lists them,
from 8081); your reverse proxy sends each domain there and has the
certificates. When a section gets its first page or loses its last one,
`compose.yaml` changes: copy it to the server again. The other sites keep
their ports. The image of a section that is gone stays on GitHub until you
delete it.

The files are yours to change: once you do, Life leaves them alone and says
so. A theme that needs more than Hugo and Dart Sass (such as Node packages)
needs a step for it in `site.yml`.

The exit code is 1 when Hugo or a push fails (their messages are shown), 5 when `site.toml`
is invalid, 3 when `--notebook` names no notebook.

#### MCP server for AI assistants

`life mcp` lets an AI assistant such as Claude Code use your data through MCP
tools (decision 0044). It speaks the protocol on stdin and stdout and works on
the local database, offline, like every other command; what the tools change
syncs when `life mcp` exits (with `sync.auto`), or with `life sync` or the
desktop app's background sync.

```sh
claude mcp add life -- life mcp          # register it in Claude Code
life mcp tools                           # the tools it offers
life mcp tools --read-only --json
life mcp --toolsets notes --read-only    # override [mcp] in config.toml
```

`life mcp tools` prints:

```text
TOOLSET      TOOL                 ACCESS       TITLE
articles     articles_list        read         List articles
articles     articles_search      read         Search articles
articles     article_get          read         Read an article
articles     article_categories   read         List article categories
articles     article_create       write        Create an article
articles     article_update       write        Change an article
articles     article_set_status   write        Publish or unpublish an article
articles     article_archive      write        Archive an article
articles     notebooks_list       read         List notebooks
articles     tags_list            read         List tags
attachments  attachments_list     read         List attachments
attachments  attachments_search   read         Search attachments
attachments  attachment_get       read         Read an attachment
attachments  attachment_create    write        Attach a text file
attachments  attachment_update    destructive  Change an attachment
attachments  attachment_delete    destructive  Delete an attachment
bookmarks    bookmarks_list       read         List bookmarks
bookmarks    bookmarks_search     read         Search bookmarks
bookmarks    bookmark_get         read         Read a bookmark
bookmarks    bookmark_categories  read         List bookmark categories
bookmarks    bookmark_create      write        Create a bookmark
bookmarks    bookmark_update      write        Change a bookmark
bookmarks    bookmark_archive     write        Archive a bookmark
calendar     events_agenda        read         Show the agenda
calendar     event_get            read         Read an event
calendar     event_create         write        Create an event
calendar     event_update         write        Change an event
calendar     calendars_list       read         List calendars
contacts     contacts_search      read         Find contacts
contacts     contact_get          read         Read a contact
contacts     contact_create       write        Create a contact
contacts     contact_update       write        Change a contact
contacts     addressbooks_list    read         List address books
feeds        feeds_list           read         List feeds
feeds        feeds_search         read         Search feeds
feeds        feed_get             read         Read a feed
feeds        feed_categories      read         List feed categories
feeds        feed_create          write        Create a feed
feeds        feed_update          write        Change a feed
feeds        feed_archive         write        Archive a feed
feeds        feed_entries_list    read         List feed entries
feeds        feed_entry_get       read         Read a feed entry
feeds        feed_entries_mark    write        Mark feed entries
galleries    galleries_list       read         List galleries
galleries    galleries_search     read         Search galleries
galleries    gallery_get          read         Read a gallery
galleries    gallery_create       write        Create a gallery
galleries    gallery_update       write        Change a gallery
galleries    gallery_set_status   write        Publish or unpublish a gallery
galleries    gallery_archive      write        Archive a gallery
ideas        ideas_list           read         List ideas
ideas        ideas_search         read         Search ideas
ideas        idea_get             read         Read an idea
ideas        idea_create          write        Create an idea
ideas        idea_update          write        Change an idea
ideas        idea_promote         write        Turn an idea into a project
ideas        idea_archive         write        Archive an idea
journal      journal_list         read         List journal entries
journal      journal_get          read         Read a journal entry
journal      journal_write        write        Write in the journal
journal      journal_update       write        Change a journal entry
memos        memos_list           read         List memos
memos        memos_search         read         Search memos
memos        memo_get             read         Read a memo
memos        memo_create          write        Create a memo
memos        memo_update          write        Change a memo
memos        memo_archive         write        Archive a memo
news         news_list            read         List news
news         news_search          read         Search news
news         news_get             read         Read a news
news         news_create          write        Create a news
news         news_update          write        Change a news
news         news_set_status      write        Publish or unpublish a news
news         news_archive         write        Archive a news
notes        notes_list           read         List notes
notes        notes_search         read         Search notes
notes        note_get             read         Read a note
notes        note_categories      read         List note categories
notes        note_create          write        Create a note
notes        note_update          write        Change a note
notes        note_archive         write        Archive a note
pages        pages_list           read         List pages
pages        pages_search         read         Search pages
pages        page_get             read         Read a page
pages        page_create          write        Create a page
pages        page_update          write        Change a page
pages        page_set_status      write        Publish or unpublish a page
pages        page_archive         write        Archive a page
projects     projects_list        read         List projects
projects     projects_search      read         Search projects
projects     project_get          read         Read a project
projects     project_categories   read         List project categories
projects     project_create       write        Create a project
projects     project_update       write        Change a project
projects     project_archive      write        Archive a project
tasks        tasks_list           read         List tasks
tasks        task_get             read         Read a task
tasks        task_create          write        Create a task
tasks        task_update          write        Change a task
tasks        task_done            write        Complete a task
work         work_list            read         List work
work         work_search          read         Search work
work         work_get             read         Read a work
work         work_categories      read         List work categories
work         work_create          write        Create a work
work         work_update          write        Change a work
work         work_set_status      write        Publish or unpublish a work
work         work_from_project    write        Make a work item from a project
work         work_archive         write        Archive a work
```

| Tool | What it does |
| --- | --- |
| `notes_list` | Notes without their bodies, newest change first; filters: notebook, tags (a tag matches its children), title part, category (and the ones below it), archived (`exclude`, `only`, `include`), sort (`updated`, `created`, `title`, or `updated-asc`, `created-asc`, `title-desc`), limit (50, at most 200) |
| `notes_search` | Full-text search in notes with the query syntax of `life search` (`tag:`, `in:`, `is:archived`, `before:`, …) |
| `note_get` | One note with its body and every field, by ID or title, with the outline of the body (its headings, where each section starts and how long it is). A long body comes in parts of at most 10,000 characters (`max_chars`, up to 50,000), cut after a line; `truncated` and `next_offset` say how to read on, `section` reads the part under one heading. The other item types' `_get` tools do the same. The server tells the assistant to pass IDs in full: notes imported together (`life import --markdown`) share their first 10 characters, the ULID's time part, so a short prefix matches many. A prefix still works; when it matches several items the error lists the first 10 |
| `note_categories` | The categories with their note counts |
| `note_create` | A new note: title, body, notebook, tags, `source` and `category`; your note template applies first |
| `note_update` | Changes title, notebook, tags, pinned, `source`, `category` and the body (the whole body, exact replacements, or text appended). It takes the `updated` value the assistant read and is refused if the note changed since, so nothing written elsewhere is overwritten |
| `note_archive` | Archives a note, or takes it out of the archive |
| `notebooks_list`, `tags_list` | Notebooks (and the default one) and tags with counts; offered once, by every item toolset |
| `articles_list`, `articles_search`, `article_get`, `article_categories`, `article_update`, `article_archive` | The same for articles; `articles_list` also filters by `status` (`draft`, `scheduled`, `published`) |
| `article_create` | A new article, a draft unless `status` says published: title, body, notebook, tags, `status`, `published` (YYYY-MM-DD), `summary`, `cover` (an attachment ID), `url`, `author`, `category`. Refused when an article with the same URL is already saved (archived ones too; a trailing slash does not count): the message names it |
| `article_set_status` | Publishes an article (`published`, today or on the day given; a later day schedules it) or makes it a draft again, without an `updated` value |
| `pages_list`, `pages_search`, `page_get`, `page_create`, `page_update`, `page_set_status`, `page_archive` | The same for pages (decision 0129); their fields add `section`, `path`, `menu` and `weight`, and `pages_list` filters by `status` |
| `news_list`, `news_search`, `news_get`, `news_create`, `news_update`, `news_set_status`, `news_archive` | The same for news (decision 0130); their field `url` is where to read more |
| `work_list`, `work_search`, `work_get`, `work_categories`, `work_create`, `work_update`, `work_set_status`, `work_archive` | The same for work (decision 0131); fields add `project`, `role`, `client`, `start`, `end`, `url`, `sources` and `category`, and `work_list` filters by `status` and `category`. A `project` must be a project's ID |
| `work_from_project` | Makes a draft work item from a project, as `life project make-work` |
| `galleries_list`, `galleries_search`, `gallery_get`, `gallery_create`, `gallery_update`, `gallery_set_status`, `gallery_archive` | The same for galleries (decision 0132); the body is the photo list, so captions and order change with `gallery_update`; photos are added in the app or with `life gallery attach` |
| `memos_…`, `memo_…` | The same tools for memos: no title needed (the first line is the title), field `due` |
| `ideas_…`, `idea_…` | The same for ideas; `ideas_list` filters by `status` (`seed`, `growing`, `ready`, `done`, `dropped`) |
| `idea_promote` | Makes a project from an idea, linked both ways, as `life idea promote` |
| `projects_…`, `project_…` | The same for projects (with `project_categories`); fields `status`, `start`, `due`, `area`, `category`, `sources` and `websites` (URLs separated by spaces; setting one replaces its list); `projects_list` also filters by `status` |
| `bookmarks_…`, `bookmark_…` | The same for bookmarks (with `bookmark_categories`); fields `url`, `site`, `category` (the folder) and `read_status` (empty, or `unread` for the read-later list, `reading`, `read`); `bookmarks_list` also filters by `read_status`; `bookmark_create` refuses a URL already bookmarked and saves in the notebook `bookmarks` unless one is named |
| `feeds_…`, `feed_…` | The same for feeds (with `feed_categories`); fields `url`, `kind` (`rss`, `atom`, `json`, `youtube`), `site`, `category`, `refresh` (minutes), `open`, `muted` and `hide`; `feed_create` refuses a feed already added and saves in the notebook `feeds` unless one is named; it does not look for the feed as `life feed add` does. Entries: `feed_entries_list` (unread by default, or `all`, `starred`; of a `feed` or `category`; pages with `before`), `feed_entry_get` (the text, in parts of `max_chars`; reading does not mark it read) and `feed_entries_mark` (`read` and/or `starred` by `ids`, or `all_read` of a feed, a category or `older_than_days`) |
| `tasks_list` | Open tasks (or `today`, `overdue`, `all`) by due date then priority, with the current local time; filters: task lists, category |
| `task_get`, `event_get`, `contact_get` | One object with the fields of the editor (`life task edit` shows the same), its calendar or address book, and its text |
| `task_create`, `task_update` | Fields `summary`, `due`, `start`, `status`, `priority`, `percent`, `categories`, `parent` (a task's ID, UID or summary), and the description. An update changes only the fields given and keeps every other line of the iCalendar as it was; it takes `updated` like `note_update` |
| `task_done` | Completes a task (a repeating one as a whole series), as `life task done` |
| `events_agenda` | Events from one day to another (default: 7 days from today), repeating events expanded |
| `event_create`, `event_update` | Fields `summary`, `start`, `end`, `all_day`, `location`, `rrule`, `categories`, `status`. A start without an end lasts one hour; a date as start makes an all-day event; moving the start keeps the length. A change to a repeating event changes the series |
| `journal_list`, `journal_get` | Entries newest first (between two days), one entry by ID or by day |
| `journal_write` | Adds text to the day's entry (today by default), or starts it |
| `journal_update` | Changes an entry's fields (`summary`, `date`, `mood`, `categories`, `status`) and text |
| `contacts_search` | Contacts by part of the name or e-mail, or by phone number (0470… matches +32 470…) |
| `contact_create`, `contact_update` | Fields `name`, `given`, `family`, `org`, `title`, `emails`, `phones`, `addresses`, `birthday`, `categories`, and the note. Photos and other properties keep their bytes |
| `calendars_list`, `addressbooks_list` | Calendars (what each takes, the defaults) and address books |

Dates take the document form (`2026-12-01`, `2026-12-01 14:00`, with an
optional zone) or words (`tomorrow 9:00`, `fri`, `+3d`), in your time zone.
Items, tasks, events, entries and contacts have no delete tool: archive an item,
cancel a task or an event with its status. `--read-only` leaves out every tool
whose access is `write` or `destructive`. An unknown toolset name exits with
code 2.

**Attached files** (decision 0144). Every item type's `_get` tool lists the
item's `attachments`: ID, name, type, size, `created`, and `referenced`, false for
a file no item links to.

| Tool | What it does |
| --- | --- |
| `attachments_list` | The files of one item (`ref`), or of all items, newest first; `unreferenced` lists the leftovers |
| `attachments_search` | Files by name, then by the text in them, with the line that matches. Only files on this device up to 1 MB have their text searched; `not_here` and `too_large` count the others |
| `attachment_get` | A file's details and, for text up to 5 MB, its text in parts, as `note_get` does. For a file that is not on this device it names the command that downloads it |
| `attachment_create` | Attaches a new text file; `link` also adds it to the end of the body |
| `attachment_update` | Changes a text file (whole `content`, or exact `edits`) or renames any file. The result is a new attachment with a new ID, and the links and covers that had the old one get it. An ID read before the change no longer works, so nothing is overwritten unseen |
| `attachment_delete` | Deletes a file for good, with the links to it in its item's text |

Values that look like passwords, tokens or keys are shown as `⟦secret 1⟧`,
`⟦secret 2⟧`, …; `reveal` shows them, and they then enter the conversation. The
assistant can use a placeholder as the text to replace, so you can ask it to put
a dummy password in a file without showing it the real one. The detection goes
by pattern and can miss a secret with an unusual name.

`attachment_update` and `attachment_delete` have the access `destructive`, which
lets the assistant's app ask you first. They answer with `file_removed` (gone
from this device) and `may_remain_in`: the server and other devices until they
sync, and backups made before.

#### Checks and settings

```sh
life doctor              # config, database, search index, editor, time zone, leftover edits, outbox,
                         #   attachments of deleted items, references to deleted attachments, server
life doctor --reindex    # rebuild the search index and links first
life config get          # every setting
life config get defaults.notebook
life config path         # where the config, database, attachment files and edit buffers are
life config edit         # edit config.toml; checked on save
```

`life config set` is *later*.

#### Output for scripts

Every read command accepts `--json` (same as `--format json`) for stable JSON,
and `--format plain` for tab-separated lines without a header. Tables show a
10-character ID prefix; `plain` and `json` show full IDs.

Items in JSON:

```json
{
  "id": "01KA8K2Q7XG4M9T3V5W8Y0ZB1C",
  "type": "idea",
  "title": "Read-later app",
  "collection": "inbox",
  "tags": ["selfhost"],
  "links": [],
  "pinned": false,
  "archived": false,
  "meta": {"status": "growing", "promoted_to": null},
  "extra": {},
  "body": "Save articles, read them offline.",
  "created": "2026-11-23T18:20:00.000Z",
  "updated": "2026-11-23T18:41:12.345Z",
  "rev": 0
}
```

`meta` always holds every field of the type, `null` when unset. Times are UTC.

Events, tasks, journal entries and contacts in JSON (`show`, and what `add`,
`new`, `edit` and `done` print with `--json`) have every field of the kind, as
in the editor (keys in alphabetical order), plus the raw text:

```json
{
  "id": "01KA8K2Q7XG4M9T3V5W8Y0ZB1D",
  "kind": "event",
  "collection": "personal",
  "uid": "5f1c2a90-3c11-4f7e-9d0a-2b9c1e4b7a10",
  "href": "5f1c2a90-3c11-4f7e-9d0a-2b9c1e4b7a10.ics",
  "fields": {
    "all_day": false,
    "categories": [],
    "end": "2026-12-08 15:00 Europe/Brussels",
    "location": "Rue Haute 1",
    "rrule": null,
    "start": "2026-12-08 14:00 Europe/Brussels",
    "status": null,
    "summary": "Dentist"
  },
  "body": "",
  "raw": "BEGIN:VCALENDAR\r\n…",
  "updated": "2026-12-06T14:23:43.327Z",
  "rev": 0
}
```

Lists are shorter. `life cal agenda --json` gives `id`, `calendar`, `summary`,
`location`, `start`, `end` (RFC 3339 in your zone; for all-day events the first
and last date), `all_day` and `recurring` per occurrence. `life task list --json`
gives `id`, `list`, `summary`, `status`, `priority`, `due` (a date, or RFC 3339),
`completed` and `project`. `life contact list --json` gives `id`,
`addressbook`, `name`, `emails` and `phones`. `life journal list --json` gives
`id`, `date`, `summary` and `words`. `life reminders --json` gives `key` (the
same for the same alarm of the same occurrence), `kind` (`event`, `task`,
`memo`, `overdue`), `at` (RFC 3339), `title`, `when` (the event's start or the
due time; a date for a day), `all_day`, `ref` (the event's, task's or memo's
ID) and, for `overdue`, `count`.

| Exit code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General error (also: `import` left objects out, `doctor` found a failure) |
| 2 | Usage error (unknown command or flag, missing argument, `rm` without `--yes` and no terminal) |
| 3 | Not found |
| 4 | Ambiguous reference and no terminal to choose |
| 5 | Validation error (bad field value or date, unknown notebook, several calendars and none chosen, invalid config) |
| 6 | Sync or network error, from `life sync` and `life login` (the local change is saved) |

Global flags: `--db <path>` (or `LIFE_DB`) uses another database, which is handy
for tests. `--no-sync` (or `--offline`) skips the automatic sync after the
command. Colours follow `NO_COLOR` and are only used on a terminal.

#### Shell completion

```sh
life completion bash > ~/.local/share/bash-completion/completions/life
life completion zsh  > "${fpath[1]}/_life"
life completion fish > ~/.config/fish/completions/life.fish
```

Completion suggests item, event, task, journal and contact IDs (with titles),
tags, notebooks, calendars and address books from the local database.

### Sync

Pair the device once, with a code from `lifed pair` on the server:

```sh
life login https://lifed.example.ts.net
# Pairing code (run `lifed pair` on the server): 7KQ2M-X9D4F
# Paired with https://lifed.example.ts.net as "laptop" (device 01…).
# Synced: 12 received, 3 sent. (full resync: first)
```

The URL must use https; without an argument it is `server_url` from
`config.toml`. The device token goes to the OS keyring (Secret Service, macOS
Keychain, Windows Credential Manager), never to a file. On a machine without a
keyring, use `life login --print-token --code <code> > token`, keep the token
somewhere safe, and set `LIFE_TOKEN` to it.

From then on, every command that changes something syncs right after, for at
most 2 seconds. If the server cannot be reached the command still succeeds: the
change waits in the outbox and goes with the next sync. Items you created before
logging in are sent on the first sync; if two devices both created the default
notebook, the one the server got first is kept and the other device's items move
into it.

Calendars, task lists, journals and address books sync too, with their events,
tasks, journal entries and contacts: the device keeps a full copy, so
`life cal agenda` and the other commands work offline. A device that synced
before this version reloads the server state once (`full resync: dav`).

| Command | Does |
| --- | --- |
| `life login [<url> \| <link>] [--code c] [--name n] [--print-token]` | Pair this device and sync. `--name` defaults to the host name; a pairing link (`life://pair?…`) gives the URL and the code |
| `life sync [--full] [--json]` | Sync now. `--full` reloads the whole server state (local changes are kept) |
| `life sync status [--json]` | Server, device, last sync, last error, waiting and rejected changes, open conflicts |
| `life sync retry` | Mark the changes the server rejected to be sent again at the next sync (after the server was updated); run `life sync` to send them now |
| `life conflicts [--all] [--json]` | Field conflicts and conflict copies (also `life conflicts list`) |
| `life conflicts show <id>` | The value that was kept and the one that was replaced, per field; for an event, task, journal entry or contact, the properties both devices changed and this device's whole version |
| `life conflicts resolve <id>` | Mark a field conflict handled |
| `life logout` | Forget the server and token. Local data and waiting changes stay |
| `life devices [list] [--json]` | The server's devices and DAV app passwords, this device marked; for an admin device |
| `life devices pair [--admin] [--qr] [--json]` | A one-time code to pair another device, with its pairing link; `--qr` prints its QR code |
| `life devices revoke\|admin\|unadmin <id>` | Revoke another device, or give or take its admin right (ID or a unique prefix); exit 6 when the server cannot be reached |
| `life server backups [list] [--json]` | The server's backups, newest first, and how the last restore went; for an admin device |
| `life server backups now [--json]` | Make a backup on the server now |
| `life server backups schedule [--at HH:MM \| --off] [--keep N] [--dir path]` | Show or change the server's daily backup time, days kept and backup folder (a path on the server) |
| `life server backups download <name> [-o file]` | Save a backup with its attachment files as a tar (`lifed-backup-<name>.tar`; `-o -` writes to standard output); unpacked, its `<name>` folder can be given to `lifed restore` |
| `life server backups restore <name> [--yes]` | Restore a backup while the server runs: asks to type its name unless `--yes` (needed when not on a terminal); waits for the end; exit 1 when it failed (nothing changed) |

Conflicts never overwrite your data silently:

- When two devices change different fields, or different lines of a body, both
  changes are kept.
- When both change the same field, the version the server got first wins on
  every device, and the other value is recorded: `life conflicts show <id>` shows
  both. Edit the item if you want the other value back, then
  `life conflicts resolve <id>`.
- When both change the same lines of a body, the item keeps the first version,
  and the other text goes into a new item titled
  `<title> (conflict <device> <date>)`, tagged `conflict` and linked to the
  original. Keep what you want in one of them and delete the other.
- An edit always beats a delete: an item deleted on one device and edited on
  another comes back.
- Events, tasks, journal entries and contacts merge property by property (the
  title, the location, each attendee, each e-mail address…). When both devices
  changed the same property, the version the server got first wins and the
  other device's whole entry is recorded in `life conflicts`.

`life sync status` lists changes the server rejected (for example a body over
the server's size limit, or a bookmark sent to a server older than v0.10). They
stay on the device and are sent again once you edit the item, or after `life sync
retry`. When the server's version changes (you updated it), each device sends its
rejected changes again by itself at its next sync (decision 0121); a change still
refused stays rejected until the next server version. In the app, Conflicts →
*Rejected by the server* groups them by error and has **Send again**.

`life doctor` checks that the server answers, that it accepts this device's
token, and that the two clocks agree.

### Back up this device

A device used without a server (Settings → Sync → Use this device only in the
app) keeps its only copy of your data: back it up. A paired device can back
itself up too, as a copy of your own; the server holds its data.

```sh
life backups schedule --at 12:30 --keep 14 --dir /mnt/nas/life-laptop
# Directory:  /mnt/nas/life-laptop
# Schedule:   every day at 12:30 (while the app runs, or life backups now --due)
# Keep:       14 days
life backups now
# Backed up as 20261213T211148Z in /mnt/nas/life-laptop: database 152.0 KB, 3 attachment files.
life backups
# NAME              CREATED           DATABASE  FILES       DEVICE  VERSION
# 20261213T211148Z  2026-12-13 22:11  152.0 KB  3 (2.1 MB)  laptop  v0.5.0
# In /mnt/nas/life-laptop.
```

A backup is a folder named by its UTC time with `life.db`, `config.toml`,
`blobs.txt` and `manifest.json`; the attachment files are in `blobs/` next to
the folders, each copied once, as in the server's backups. The directory
defaults to `backups/` next to the database. The settings are kept in the
database, so the CLI and the app share them.

**A copy on a NAS.** With a network share (see *Network shares* below), each
backup is also copied there, in the same layout, and the share keeps the same
days:

```sh
life backups schedule --share nas:laptop
# Copy to:    share nas, folder laptop
life backups now
# Backed up as 20261213T213914Z in /home/me/.local/share/life/backups: database 152.0 KB, 3 attachment files.
# Copied to share nas.
life backups --share
# NAME              CREATED           DATABASE  FILES       DEVICE  VERSION
# 20261213T213914Z  2026-12-13 22:39  152.0 KB  3 (2.1 MB)  laptop  v0.5.0
# In share nas, folder laptop.
# Restore one with life restore nas:<name>.
```

A copy that failed (the NAS was off) is reported as the last error, and goes
with the next backup. Give each device a folder of its own on the share.

The app makes the daily backup while it runs, once the time has passed; the
Android app also from its background job, when the phone has a network. On a
computer where the app is not always open, run `life backups now --due` from a
timer: it backs up only when today's backup is due and not made yet.

```ini
# ~/.config/systemd/user/life-backup.service
[Service]
Type=oneshot
ExecStart=%h/.local/bin/life backups now --due

# ~/.config/systemd/user/life-backup.timer
[Timer]
OnCalendar=hourly
Persistent=true

[Install]
WantedBy=timers.target
```

```sh
systemctl --user enable --now life-backup.timer
```

**Restore** on a device that is not paired (a paired one refuses: restore the
server's backup instead, or `life logout` first):

```sh
life restore 20261213T211148Z
# Replace this device's data with backup 20261213T211148Z? [y/N] y
# Restored 20261213T211148Z.
# The previous database is kept as /home/me/.local/share/life/life.db.before-restore-20261213T211150Z.
```

The backup is checked first (`--force` restores one that fails the check). The
restore keeps this device's pairing identity and its backup settings, and copies
back the attachment files the backup has and this device lacks. It works while
the app runs: the app shows the restored data at once. `life restore
nas:<name>` restores a backup from the share: it is copied into the backup
folder first, so a new device can start from the NAS (add the share, set
`--share` to the same folder, restore).

| Command | Does |
| --- | --- |
| `life backups [list] [--share] [--json]` | This device's backups, newest first; `--share`: the copies on the share |
| `life backups now [--due] [--json]` | Back up now, then remove the backups older than the days kept. `--due`: only when the daily backup is due (prints `No backup due.` otherwise) |
| `life backups schedule [--at HH:MM \| --off] [--keep N] [--dir path] [--share name[:folder] \| --no-share]` | Show or change the daily time, the days kept, the directory and the share each backup is copied to (exit 5 for a bad value) |
| `life restore <backup> [--yes] [--force]` | Restore a backup (its name, `<share>:<name>` for one on the share, its folder or a `life.db` file); asks first unless `--yes` (needed when not on a terminal); `--force` restores one that fails its check |

### Network shares

A device reaches folders on a NAS or another machine by itself, without
mounting them: SMB (Windows, Samba, Synology, QNAP…, SMB 2 and 3), WebDAV
(Nextcloud, a NAS's WebDAV server), SFTP (any SSH server), or a local folder
(another disk, a share the system mounted). In the app: Settings → Network
shares.

```sh
life shares add nas smb://nas.local/backup/life --user me
# Password for me on nas:
# Added share nas (smb): it answers, 2 entries in its folder.
life shares add cloud https://cloud.example.org/remote.php/dav/files/me/Life --user me
life shares add box sftp://box.local/home/me/life --user me
# The SFTP server box.local:22 has the host key SHA256:3J0q….
# Trust it? [y/N] y
# Added share box (sftp): it answers, 0 entries in its folder.
life shares hide nas
# Share nas is hidden in Files.
life shares
# NAME   KIND    URL                                                     USER  FILES
# box    sftp    sftp://box.local/home/me/life                           me    shown
# cloud  webdav  https://cloud.example.org/remote.php/dav/files/me/Life  me    shown
# nas    smb     smb://nas.local/backup/life                             me    hidden
```

A share is saved only once it answers. The password goes to the OS keyring
(service `life-suite-share`), never to a file; on Android to the Keystore.
Compare an SFTP server's host key with the server's own
(`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on it) before you trust
it; a different key later is refused. The shares are this device's: they do
not sync, and each device adds the ones it uses.

| Command | Does |
| --- | --- |
| `life shares [list] [--json]` | The shares |
| `life shares add <name> <url> [--user u] [--password-stdin] [--replace] [--trust-host-key SHA256:…]` | Add a share once it answers (`--replace` changes one; an empty password keeps the kept one). The URL is `smb://[domain;]host/share[/folder]`, `https://host/folder` (WebDAV; also `http://`, `davs://`), `sftp://host[:port]/folder` or a folder. Exit 5 for a bad name or URL |
| `life shares test <name>` | Connect and count the entries in its folder |
| `life shares ls <name>[:folder] [--json]` | List a folder of the share |
| `life shares hide <name>` / `life shares show <name>` | Keep the share out of the apps' Files (the one the backups go to, say) or show it there again; the backups and the CLI still use it. Settings → Network shares has the same button |
| `life shares rm <name>` | Forget the share and its password; its files stay. Refused while the backups are copied to it |

SFTP logs in with a password; keys from `~/.ssh` and the SSH agent are
*later*. The apps browse the shares in **Files** (in the menu): see *Use*
under the desktop app.

## Desktop app (`life-desktop`)

The desktop app shows and edits the same local database as `life` on the same
machine: what one writes, the other shows within a second. It syncs in the
background with the server `life login` paired, or pair it in its Settings.
It does not need `life`: install either or both. Linux is the platform it is
used and tested on; releases also have a Windows build, being tested on Windows
now. Releases have no macOS build (GitHub often had no macOS runner free);
on a Mac, build it from source (*Build* below).

### Install

From a release: `install.sh desktop`, `install.ps1` with `LIFE_COMPONENT=desktop`
(see *Install from a release*), or the files themselves:

- Linux: `sudo apt install ./life-desktop_linux_amd64.deb` (or `dnf install` the
  `.rpm`) installs `/usr/bin/life-desktop` and a menu entry, Life Suite. Other
  distributions: unpack `life-desktop_linux_<arch>.tar.gz` and install GTK 4 and
  WebKitGTK 6.
- Windows: run `life-desktop_windows_amd64_setup.exe`; it installs for your user
  into `%LOCALAPPDATA%\Programs\Life Suite` without admin rights. Windows 10 and
  11 have the WebView2 runtime it needs; the installer adds it when missing.

### Build

Besides Go you need Node.js 20 or newer with npm, the Wails CLI, and on Linux
the GTK 4 and WebKitGTK 6 development packages (on Debian 13:
`libgtk-4-dev libwebkitgtk-6.0-dev`). `wails3 doctor` lists anything missing.
To play audio and video in notes, WebKitGTK needs GStreamer's plugins: on Debian
13 `gstreamer1.0-plugins-good gstreamer1.0-libav` (MP3, MP4/H.264); without
them such a file shows "cannot play this file here" and still opens in its
program. GStreamer 1.26 (Debian 13) also stalls on some MP4 files whose audio
and video are stored in long runs (as some phones and cameras write them): the
player shows "this file does not load here" after 10 seconds. Rewriting the
file without re-encoding fixes it: `ffmpeg -i in.mp4 -c copy out.mp4`, then
attach `out.mp4`. To take photos in the editor, WebKitGTK reaches the camera
through PipeWire: on Debian 13 `pipewire wireplumber gstreamer1.0-pipewire`
(PipeWire 0.3.64 or newer, running in the session); without it the photo
dialog says no camera was found. Recording sound needs no more than the
sound server. Emoji in notes need an emoji font (`fonts-noto-color-emoji`).
Unlike `life` and `lifed`, the app needs a C compiler (cgo, for the webview).

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
cd app/wails
wails3 build                  # bindings, frontend, then bin/life-desktop
./bin/life-desktop --version
# life-desktop dev go1.26.0 linux/amd64
```

On macOS (releases have no macOS build) the C compiler comes with Xcode's
command line tools (`xcode-select --install`); `wails3 task darwin:package`
then makes `bin/life-desktop.app`, ad-hoc signed, to drag into Applications.
This build is not tested.

### Use

```sh
life-desktop                          # the main window
life-desktop --open calendar          # a page: today, tasks, calendar, journal, contacts,
                                      #   items/note, item/<id>, settings…
life-desktop --capture                # the quick-capture window
life-desktop --list memo              # the quick list of a type: memo, note, project, idea, article
life-desktop --view <id>              # an item in the quick viewer
life-desktop --palette                # the command palette window: commands and search
life-desktop --db /path/to/life.db    # another database (as life --db)
```

The app runs once per user: a second `life-desktop` hands its request to the
running app and exits. The main window opens where the system places it, as
any other window. Closing the main window hides it: the app keeps
syncing and reminding, and starting `life-desktop` again shows it. *Quit Life* in
the palette (Ctrl+K), or Ctrl+Q, ends it. There is no tray icon (decision 0142).

**Notifications** (decisions 0091, 0092). While the app runs, it reminds
you: an event's alarms, a task's alarms or due time, a memo's due date, each
morning how many open tasks and memos are past due, and sync problems (new
conflicts, sync failing for an hour, a failed backup). A click on a
notification opens what it is about; *Snooze 10 min* shows it again later;
a task's *Done* completes it. A reminder that came while the app was closed
shows when it starts, up to 12 hours late. Settings → Notifications turns
each kind on or off, adds a reminder before events without an alarm, sets
the time of a day's reminders (`09:00`), sends a test notification and
lists what is coming in the next two days; it changes `[notify]` in
`config.toml` (see [configuration](configuration.md)). On Linux the app needs a
D-Bus session and a notification server (your desktop's, or dunst, mako…);
without a session bus it runs without notifications.

**Vim keys and word completion** (decision 0095). Settings → Editor → *Vim
keys* (or `vim = true` under `[app]` in `config.toml`) gives the editor
Vim's modes: `:w` saves (and leaves the editor, as Ctrl+S does), `:q`
leaves an unchanged text, `:q!` drops the changes. With or without Vim
keys, Ctrl+N, Ctrl+P or Ctrl+Space completes the word you are typing from
the text's own words, then the dictionary's.

**Your applications in the palette** (Linux, decision 0096). Settings →
Appearance → *Open your applications from the palette* (or
`palette_apps = true` under `[app]` in `config.toml`) lists the
applications of your desktop's menu in the palette: type two letters of a
name, a generic name ("browser") or a keyword, and Enter opens it. The
application runs on its own, so closing Life leaves it open. One that runs
in a terminal (htop) opens in `$TERMINAL`, else in `x-terminal-emulator`.
Bound to a desktop shortcut, `life-desktop --palette` works as an
application launcher.

**Spell checking** (decision 0094). The editor underlines words its
dictionary does not know, in red; right-click one for suggestions or *Add
“word” to your words*. Code, links, URLs, tags and the frontmatter are not
checked. English is built in; Settings → Editor turns checking off,
chooses the language, adds a LibreOffice or Hunspell dictionary (pick its
`.aff` and `.dic`; an `.oxt` extension is a zip that holds them) and lists
your words. Dictionaries in `/usr/share/hunspell` (the `hunspell-fr`
package and the like) are found too. An item with `lang: fr` in its
frontmatter is checked in French. See `[app.spell]` in
[configuration](configuration.md).

**Quick capture from a key.** The app does not grab keys itself. Bind the command
`life-desktop --capture` to a key in your desktop's keyboard shortcut settings
(GNOME: Settings → Keyboard → Custom Shortcuts; KDE: Shortcuts → Custom
Shortcuts; sway: `bindsym $mod+n exec life-desktop --capture`). The window opens
on the kind buttons (memo, task, idea, note): Tab or ←/→ move among them, Enter
takes the one with the focus and goes to the text (Enter at once keeps memo).
In the text, Enter saves and closes, Shift+Enter adds a line, Ctrl+Enter saves
and opens what you wrote; Escape closes. On X11 the window tells the window manager it is a
dialog, so tiling window managers such as i3 float it; on sway, make the window
titled "Quick capture" float.

**Quick list and quick viewer.** `life-desktop --list memo` (or `note`,
`project`, `idea`, `article`) opens a small
window with the items of that type, most recently changed first, without the
main window. Type to filter: every word must be in the title, the excerpt, a
tag (`#go`) or the category; accents and case do not matter. ↑/↓ and
PageUp/PageDown select, Enter or a click opens the item in the quick viewer
and closes the list (Settings → Appearance → "Keep the quick list open after
opening an item" keeps it), Escape clears the filter and then closes the
window. The quick viewer shows the item's text read only: Escape closes it
(back to the list when it stayed open), E opens it in
Life's editor, Ctrl+Enter opens it in Life; a wikilink to an item shows that
item in a viewer. The pin (or P) keeps viewers open, in every viewer at once
(decision 0068): while it is on, an item never replaces the one a viewer shows,
it opens in a viewer of its own, so you can read several notes side by side; opening an item already shown
brings its viewer to the front. Off, the next item replaces the viewer's again;
Settings → Appearance → "Keep quick viewers open" is the same switch.
`life-desktop --view <id>` opens the viewer directly. Their window titles say
what they show ("Memos — Life", or the item's title then "— Life"), for the
window manager's bar and Alt+Tab; i3 rules can match them, for example
`[class="life-desktop" title="^Memos"]`. Like
quick capture they float on i3; where they open is up to your window manager.
The app makes these small windows (and the palette's) hidden a moment after it
starts and keeps them, so they show at once; closing one hides it.
Bind them to keys the same way, for example in i3:

```
bindsym $mod+m exec life-desktop --list memo
bindsym $mod+Shift+n exec life-desktop --list note
```

**The command palette window.** `life-desktop --palette`
opens the palette of Ctrl+K in a window of its own, without the main window,
like a launcher: a command runs and the window closes; it also closes when it
loses the focus. Go to → Memos, Notes, Projects, Ideas or Articles opens the
quick list of that type instead of Life. Enter on a memo, note, project, idea or article opens it in
the quick viewer, Ctrl+Enter in Life; tasks, events and contacts open in Life.
Escape clears the text, then closes. Its window is "Search — Life". For
example in i3: `bindsym $mod+space exec life-desktop --palette`.

What the app offers (on an item and in the editor the buttons show icons; point
at one for its name, as used below):

- **The menu** (decision 0099): search (Ctrl+K); Today with how many tasks
  are due today or late; Tasks, Calendar, Journal, Contacts, Bookmarks, Feeds (with the
  unread entries) and Files; all
  items and each type, with counts (+ on hover makes one); the notebooks in
  their colours (+ makes one); your saved filters, with counts (right-click
  one to rename, move or delete it); the sync state, conflicts and settings
  at the bottom.
- **Today** (decision 0106): the day at a glance in the header (tasks late,
  events, things to buy, the last journal entry, each a link); a quick
  capture line that makes a memo, task, idea or note (Tab switches the type,
  Enter saves); edits in progress, each with Resume and Discard; then three
  columns. Tasks: Overdue (oldest first), Today and Upcoming (the next 7
  days) tabs, a line each with its date and how late it is; on a row, move
  it to today, snooze it to tomorrow, or ⋯ (also right-click) for more;
  *Move all to today* for the overdue ones; a line to add a task due today.
  Moving keeps a due time unless it has already passed. The agenda: the
  day's hours (`app.calendar.hours`, else 08:00–22:00) with a line at
  the time now, *Add event* on an empty day, and tomorrow in one line. The
  journal: the last seven days, a filled day having an entry; today's entry
  written in place, with Highlights, Grateful for and Tomorrow headings to
  add, and *Save entry* (Ctrl+Enter). Shopping lists and pinned items.
- **Shopping lists** (decision 0066): task lists this device uses as shopping
  lists, shown together on Today (or one list, picked in its menu), the same
  thing on several lists once with ×2. Type what to buy and press Enter (it
  goes to the list shown, or the first); tick it off in the shop and the task
  is completed: the row stays ticked (untick it to undo) until *Clear
  checked*. The card counts what was bought this week. "+" creates a list;
  Settings → Tasks → Shopping lists on Today chooses lists you already have,
  and their order. Each entry is a task, so they sync like tasks and other
  CalDAV apps see them; the app leaves these lists out of Today's tasks and of
  the board's default columns.
- **Items** per type, in three panes. On the left, the list:
  - A filter field keeps items with every word typed in their title or text.
    A `#word` followed by a space or Enter becomes the tag filter.
  - Chips filter by notebook, tag, category (or *No category*, for notes,
    projects and articles), status (ideas, projects, articles), read status
    (articles), when it changed (today, this week, month or year) and
    archived state; *Pinned only* is a chip too. A picked chip shows its
    value and ×, and one with many choices has a field to narrow them. A
    category includes those under it. The filter button saves the list's
    filters in the menu (decision 0099).
  - The order is a Sort menu: updated or created, newest or oldest first,
    title A to Z or Z to A. The pin button puts pinned items on top. Each
    item type remembers its order on this device.
  - Sorted by date, the rows are grouped: This week, This month, each month,
    each year. A row shows the title, the date, the start of the text (a
    `[[…]]` link in it shows the title of what it links to), and
    the category, status and tags.
  - **The tree** (notes, projects, articles; decisions 0109, 0110): the
    tree button beside the list button shows the same items under their
    categories; the header, the filter field, the chips and the order stay
    as they are, and the list button goes back. An open category shows the
    categories under it, then its items; items with no category are under
    *No category* at the end. Click an item to open it (Ctrl+click and
    Shift+click select, a right-click gives its menu), a category to open or
    close it.
  - A count beside a category includes those under it and follows the
    filters; a category with nothing in it is greyed. While the list is
    filtered, the categories with nothing in them are left out, and words
    typed in the filter open every category holding a match. In the tree
    view the row of the order also has the eye button, which hides the
    empty categories in one line at the end, *N empty categories*, whose
    *Show* lists them by their whole path; a button that closes every
    category, or opens them all when none is open; and one that makes a
    category. The list and tree buttons are one control: the view shown is
    the one pressed.
  - On hover, + makes a category inside one and ⋯ opens its menu, as does a
    right-click: *New subcategory* (N), *Rename…* (F2, its last level),
    *Move to…* (M, its whole path), *Merge into…* (one that exists: its
    items and lower categories join it), *Show its items* (the list with
    that category), *Pin to sidebar* (a saved filter of that category in
    the menu) and *Delete…* (Del: its items go to the category above or to
    none; no item is deleted). Drag a category onto another to put it
    inside, or onto the empty space to put it at the top (where one of its name
    is already, it asks before merging them). Drag an item onto
    a category (or onto an item in it) to file it there, or onto *No
    category* or the empty space to take it out of its own; with several
    selected (Ctrl or Shift+click), all of them go. Resting on a closed
    category opens it. ↑ ↓ move, → opens
    or goes in, ← closes or goes up, Enter opens an item or opens and closes
    a category, Home and End. The tree remembers what is open and whether
    empties are hidden, per type, on this device. On the phone, a tap opens
    a category or an item; there is no menu or dragging.

  In the middle, the selected item; everything but its text stays at the top
  while the text scrolls:
  - A breadcrumb: notebook › category (notes, projects, articles, bookmarks
    and feeds have one). Both are menus: another notebook moves the item;
    the category's lists those of its type, empty ones too, with a field to find one or
    type a new one (`Home / Garden`), and "No category".
  - Read / Edit, pin, the globe (publish), the external editor, and ⋯.
  - The title, with the type (a menu: another type converts the item; on the
    phone, the notebook's and the category's menus are beside it), *Archived* if it is, dates (hover one for its time),
    word count and reading time under it.
  - The tags as chips: click one to filter by it, × removes it, *+ Tag* adds
    some.

  On the right, the Details column (× or Ctrl+Alt+B hides it):
  - **Properties**: the type's fields. The type, notebook, category, dates,
    pin and Archive are at the top of the item (a whiteboard's Details have
    them here, its category suggesting the ones notes use as you type). A
    project's sources and websites are links, each with × to remove it, and a
    field to add one.
  - **Outline**: the text's headings. Click one to scroll to it; the one you
    are reading is marked. While the item is edited, it follows what you
    type, marks the heading the cursor is under, and a click goes there in
    the text and the preview.
  - **Links**: links and backlinks in one list, with an arrow for the
    direction (↔ both ways, → to it, ← from it). "Add a link…" (or +)
    searches everything (items, events, tasks, journal entries, contacts) and
    adds the choice to the item's `links`; × removes such a link. Links
    written in the text (`[[…]]`) are changed by editing the text. While the
    item is edited, "Insert" (text cursor) on a link puts a `[[…]]` link to
    it into the text at the cursor, inside the line. Dragging a link onto
    the text puts it where it is dropped.
  - **Attachments**: the item's files. Drop files from the file manager on
    the section, or browse. Photos dropped on a gallery join its photo
    list, one line each at the end; the gallery shows them in rows, and
    you caption and reorder them in its text.

  In ⋯, an idea has "Promote to project" (as `life idea promote`), then
  "Open the project"; a project has "Make a work item for the website" (as
  `life project make-work`); a work item's Project field picks one of your
  projects and opens it. Every item has Archive (or
  Unarchive) and Delete. The globe button publishes
  the item on the website and, pressed, takes it off (as
  `life <type> publish|unpublish`); a published item shows a globe in the
  list. Building and publishing the site are in the Website area. Every way of opening an item (links,
  search, Today, `--open /item/<id>`, saving or discarding an edit) lands here,
  in the list of its type; after an edit the list keeps its filters.
- **Editing**: Edit opens the item in its list: the editor takes the place of
  the text, the list stays on the left and the properties, attachments and links
  on the right (they still save at once). The editor shows the body, with `[[`
  completion by title, and a title field above it; "Metadata" shows the YAML
  frontmatter of the same text as `life note edit` and opens by itself when
  saving finds an error in it. Markdown, Split (text left, rendered right) and
  Preview switch the view; the app remembers the choice. Events, tasks, journal
  entries and contacts open as their whole text on a page of their own. The text
  is kept as you type, so a crash loses nothing (`life recover` sees it too), and
  choosing another item leaves it under "Edits in progress" on Today
  (deleting the item removes it from there; an item deleted elsewhere stays
  listed only if its edit has changes, so typed text is not lost);
  Ctrl+S saves. A change made elsewhere meanwhile is merged, as in the CLI.
  "Edit in the external editor" uses `app.editor` (else `editor`) from `config.toml`. An edit
  open in the CLI is refused in the app, and the other way round.
- **Reading the text** (decision 0055): alerts written as on GitHub, a
  block quote whose first line is `[!NOTE]`, `[!TIP]`, `[!IMPORTANT]`,
  `[!WARNING]` or `[!CAUTION]` (any word works; text after it is the title),
  show in a coloured frame with an icon:

  ```markdown
  > [!WARNING] Before you leave
  > Check the gas.
  ```

  A code block shows its language and a Copy button at its top right when the
  pointer is over it (always on the phone). Headings get a `#` on hover, and a
  link to a heading of the same text, `[see](#set-up)` for `## Set up`,
  scrolls to it.
- **Drawings** (decisions 0059, 0088): the pen button in the editor's
  toolbar (or "New → Sketch" in the Ctrl+K palette while an item is edited)
  opens the drawing pad, Excalidraw, over the window: draw with a pen, a
  finger or the mouse, add shapes, arrows, lines, text and pictures, erase,
  undo and redo with Excalidraw's tools and keys (its *?* button lists
  them). A pen's pressure makes its line thinner or thicker, and once a pen
  is used, touches no longer draw. *Save* (Ctrl+S) attaches the drawing as
  an SVG image and inserts it at the cursor; *Cancel* asks first when
  something changed. The SVG keeps the drawing, so the pen button over it
  in the rendered text opens it again; saving puts the edited drawing in
  the old one's place (a new attachment, the old one removed). Sketches
  made before v0.7.0 open as freehand lines and are saved as drawings. The
  website and exports show drawings as images. Everything works offline but
  the shapes library's *Browse libraries* link.
- **Photos and recordings** (decision 0087): the camera and microphone
  buttons beside the pen in the editor's toolbar. The camera shows its
  picture (the back camera first; *Switch* for another); *Take photo* or
  Space keeps it, then *Retake* or *Insert*. The microphone records with
  *Record* / *Stop* or Space, showing the time, then plays the recording
  back: *Record again* or *Insert*. Insert attaches the file
  (`photo-2026-12-15-221032.jpg`, up to 2048 pixels on its longest side;
  `recording-2026-12-15-221032.m4a` on Linux, `.weba` on Android) and inserts it at the cursor: the photo as an image,
  the recording as an audio player. Escape with a photo or recording not
  inserted warns first, and discards it the second time. The first time,
  the system asks to allow the app the camera or microphone; if it was
  refused, allow it in the system's settings. The item must be saved once
  (a new item has no attachments yet). On Linux the desktop app reaches the
  camera through PipeWire (see *Build* under the desktop app).
- **Whiteboards** (decisions 0089, 0108): *Whiteboards* in the menu (on
  the phone and tablet under More) opens their screen: a gallery of the
  boards on the left, each with its picture, when it changed and its
  notebook, and the board you chose beside it. + makes one, named
  *Whiteboard*; so do Go to → Whiteboards and New → Whiteboard in the
  Ctrl+K palette. The search above the gallery finds boards by their
  title, their note's text and the words written on them (texts, labels,
  sticky notes, frame names). On the phone the gallery and the board take
  turns; ‹ Whiteboards goes back.
  - **In place:** click the title to rename the board (Enter keeps it,
    Escape undoes). The notebook chip moves it to another notebook, and the
    tags are chips with *+ Tag*. Beside them the board says *Saved*: it
    saves by itself a moment after each change, when the window hides and
    when you open another board. Ctrl+S saves at once.
  - **Drawing:** Excalidraw's toolbar is at the top: select, hand, shapes,
    arrows, lines, the pen, text, pictures, the eraser, and under its last
    button the frame (F) and more. Letter or number shortcuts pick a tool.
    A selection shows its properties on the right: stroke and fill
    colours, width, style, sloppiness (clean or sketchy), edges, font,
    layers, and actions (duplicate, delete, link). Zoom, *Fit* (the whole
    board) and undo / redo are at the bottom left. New boards draw clean
    lines in Nunito on a dotted grid.
  - **The board's tools** (top right of the board): the sticky note adds
    one in the middle of the view (its arrow picks yellow, pink, green or
    blue; double-click it to write). *Add files* attaches files to the
    board's note and places them: pictures as a preview, other files as a
    card with the file's icon, name and size. The files button lists the
    note's files to place one again. *Card or preview* switches the
    selected files. *Link to a note* links the selected shapes to an item
    you search for: a click on the link opens the item, and the board
    counts it in its links. A placed file's link opens the file in the
    app's viewer over the board; Escape closes it. Removing a file from
    the board keeps it on the note.
  - **Header buttons:** ⋯ has *Open as a note* (the board as a note, to
    edit the note's own text under its picture), *Fit the whole board* and
    Delete. ⓘ shows the Details column (properties, links, attachments);
    *N links* opens it too.
  - **Export** saves the board as an *SVG picture* (it opens in Excalidraw
    again), a *PNG picture* (twice its size) or a *PDF* with a page per
    frame (or one page for a board without frames), where you choose. On
    the phone and tablet the file is attached to the board instead.
  - **Present** shows the board over the whole window, frame by frame:
    → or Space for the next, ← for the previous, Home and End, Esc to stop
    (the buttons at the bottom do the same). Frames go in rows from the
    top, each row from the left. A board without frames is shown whole.

  A whiteboard is a note marked `board: true`: Notes leaves it out, All
  shows it. Its picture, `board.svg`, opens the note's text, and
  `board_text` in its frontmatter holds the words on it for search. The
  CLI and older apps show it as a note with its picture
  (`life note set <id> board=false` makes it a plain note). The minimap
  is *later*.
- **Rendering code** (decision 0058): a fenced block marked
  ` ```html render `, ` ```markdown render ` (or `md`) or ` ```svg render `
  shows its code and, under it, what it renders to: HTML sanitised as a
  body is (no scripts, no event handlers, kept inside its box), Markdown
  as a text of its own (its checklists do not tick and its run blocks do
  not run), SVG as an image. A plain ` ```html ` block only shows its code.
  `{{< render <id> >}}` does the same for an attached `.html`, `.md` or
  `.svg` file; HTML and SVG attachments get it by themselves.
- **Diagrams and math** (decision 0056): a fenced block in ` ```mermaid `
  or ` ```dot ` (also ` ```graphviz `) is drawn as a diagram, in the
  theme's colours; the code button over it shows its source, and a diagram
  with an error shows its source and the message. Math is TeX between
  dollars: `$e^{i\pi}+1=0$` in a line, `$$…$$` displayed in a line, or a
  block from a `$$` line to the next (a ` ```math ` block too). A `$` opens
  math only before a character that is not a space and closes only after
  one, not before a digit, so "$5 and $10" stays text; `\$` is a dollar.
  Everything is drawn on the device, without a network.

  ````markdown
  ```mermaid
  flowchart LR
    Phone --> Server --> Desktop
  ```

  $$
  \int_0^1 x^2\,dx = \tfrac13
  $$
  ````
- **Checklists** (decision 0054): the boxes of a task list (`- [ ] milk`)
  can be ticked in an item's text: the item is saved at once, with only the
  character between the brackets changed (`x`, or a space to untick). In the
  editor's preview a tick changes the text being edited instead, saved with
  it. A box whose item changed elsewhere since it was shown is not saved: the
  item is shown again and the box can be ticked there. Checklists in events,
  tasks, journal entries and contacts, and in the quick viewer, stay read only.
- **Running code blocks** (desktop, off by default; decision 0039): with
  "Run code blocks" on in Settings → Configuration (`enabled = true` under
  `[app.run]` in `config.toml`), a fenced block marked
  `<language> run` (` ```bash run `, ` ```python run `) gets a bar with Run.
  The saved block runs in your home folder without input; its output shows
  under it, errors in red, with the exit code and the time taken, and is not
  saved. Stop ends it; it also stops after `app.run.timeout` (60 s) or 1 MB of
  output. Copy and Clear act on the output. In the editor's preview Run is
  disabled until the item is saved. `bash`, `sh` and `python` work out of the
  box; the same page (or `[app.run.languages]`) adds others and turns them off. A plain
  ` ```bash ` block only shows its code.
- **Attachments**: paste files (a screenshot) into the editor, drop them from
  the file manager onto the text, or use "Attach files" (the paper clip): each
  file is attached and its reference inserted where the cursor is (a dropped
  file: where it was dropped). A new item takes attachments once it is saved;
  events, tasks, journal entries and contacts take none. The item view's
  Attachments panel lists the files: click one to open it in its default
  program; per file, "Save a copy…" (download arrow) copies it elsewhere and
  "Delete" (bin) removes it and takes its references out of the item's text,
  also out of the text being edited (a link inside a sentence leaves its words;
  code is not touched); the paper clip at the top adds files at the end of
  the body. While the item is edited, the paper clip inserts the new files'
  references at the cursor instead, "Insert" (text cursor) puts a file's
  reference into the text at the cursor ("Insert all" at the top, every
  file's), and dragging a file from the panel onto the text puts it where you
  drop it; a reference removed from the text leaves the file attached, so it
  can be inserted again. Audio, video, PDFs, CSV, XLSX, ODS and XLS sheets, DOCX and ODT
  documents, text files and STL models are inserted as shortcodes and show with a player or viewer in the rendered
  text (see "Shortcodes" above); typing `{{<` at the start of a line in the
  editor offers the item's attachments. Images show in the text; clicking any
  attachment link opens the file. Beside each attachment link, *Open* opens it
  in its default program and *Pop out* shows it with Life's own viewer in a
  floating window of its own, the viewer filling the window edge to edge
  (960×760, resize it as you like; Escape closes it; popping out the same
  file again brings its window back). The status bar under it shows the
  file's name, size and what the viewer knows (pages, length, dimensions),
  the viewer's tools, *Open*, *Save…* (a copy, where you choose) and *Print*
  (pictures, PDFs, sheets, documents and text, in the system's print dialog;
  a PDF is prepared page by page first, "Preparing…"); a viewer's frame has *Pop out* beside its
  Open button. Pop out is offered for files Life can show, not for archives. Links to websites, mail addresses and phone
  numbers open in the system's browser or program, with a middle click too;
  the app's window never loads another page. A file attached on another device is
  downloaded the first time it is shown or opened.
- **Tasks**: the header shows how many tasks are open, Board or List (kept
  on this device) and *New task*. On a wide screen the header and the tabs
  take the whole width, and the board (as wide as its columns) or the list
  is centred under them.
  - Tabs with counts: Open, Due today, Overdue, Upcoming (the next 7 days),
    No date and Done. A filter field (words of the title), Priority and Tag
    narrow the tab.
  - The board has one column per task list (a calendar that takes tasks),
    with its colour, name and count. + opens a field at the top of the
    column to add tasks (Escape closes it); ⋯ hides the column or chooses
    the columns.
  - A card shows the priority (coloured ring and flag), the due date with
    how late it is or how soon it comes, subtask progress (1/4) and a mark
    when it has notes.
  - Drag a card onto another column to move it to that list; *Drop here*
    shows where it lands. Under Open, tasks finished this week fold into
    "N done this week" at the bottom of each column.
  - Click a card to open its drawer beside the board. Every change there
    saves at once: the list (moves it), the title, priority P1–P5, the due
    date and time (Today, Tomorrow, Next week), tags, subtasks (tick them,
    *Add a subtask*), notes. The drawer also shows the repeat rule and what
    links to the task. Space marks the selected task done, Enter (or the
    expand button) opens every field as text, as "Edit as text" does.
  - Subtasks are tasks of their own that other CalDAV apps see as subtasks
    (`RELATED-TO`). On the board they show only in their parent's drawer.
    Deleting a parent keeps its subtasks as tasks.
  - Settings → Tasks chooses the lists shown and their order, on this
    device only; with none chosen the board shows every task list but the
    shopping lists, by name.
- **Calendar** (decision 0103): Day, Week, Month and Agenda (the next two
  weeks), the month and year with the week number, and ‹ Today ›.
  - A column on the left: a small month (a dot on days with events; click a
    day to go there), the calendars with a box to hide or show each on this
    device and how many events each has in the days shown (drop events on
    one to move them; + adds a calendar in Settings), *Task due dates* (the
    open tasks due on the days shown, as dashed chips in the all-day lane),
    the next five events, and *To schedule*: open tasks without a time block,
    late ones first.
  - The week: each day's date over its column, today filled, "N overdue" on
    today and "N tasks due" on other days; weekends tinted. All-day events
    span their days in a lane at the top. A red line marks the time now.
  - *New event*, a click on a free slot (an event at that time) or a drag
    over the hours (one over them) opens the event form in a window over the
    calendar; *Create* saves it, Cancel or Escape closes it. *+ Add event* on
    Today and *New → Event* in the palette open the same window. Editing an
    event opens its own page. Click an event for a card with its time, repeat,
    place, calendar, reminders and task, and Edit, Duplicate, Delete and
    Edit as text; Ctrl+click still selects.
  - **Time blocks**: drag a task from *To schedule* onto a day to block an
    hour for it there (in the task's list when that list takes events, else
    the default calendar). A block is an event linked to the task
    (`RELATED-TO`): it shows dashed with the task's check, which completes
    the task. An event's `task:` key (the task's UID) links or unlinks it
    as text.
  - With `app.calendar.hours` set (Settings → Configuration → Calendar
    hours), the day and week views show those hours fitted to the window,
    count the events before and after them at the column's edges, and
    "Whole day" shows the rest.
- **Journal** (decision 0101): on the left, *Search entries* (every word,
  in the summary, text or tags), the month (a filled day has an entry, today
  is ringed; click a day to open it or start its entry), the stats (entries
  this year, best streak, days since the last) and the entries by month, each
  with its day, two lines of text, its mood and its word count.
  - The day's entry is written in place: open Journal and type. It is saved
    a moment after you stop (Ctrl+S or Ctrl+Enter saves at once). The first
    save makes the entry in the default journal.
  - ‹ › and *Today* page the days (Alt+←, Alt+→, Alt+Home). Write / Read
    switches to the entry rendered; an older entry opens in Read. The top
    line says *Saved*, *Saving…* or *Unsaved changes*, with the word count.
  - *Mood* (Rough, Meh, Okay, Good, Great; click it again to clear) and
    tags (*+ Tag*, × removes one) are saved at once.
  - A formatting bar over the text, `[[` to link an item, and *Add a
    section*: Highlights, Grateful for, Tomorrow, Lessons, People, Health or
    Ideas, as a heading at the end (the ones the entry already has are not
    offered).
  - ⋯ → *Open in the editor* edits the whole entry as Life Markdown (its
    summary too); *Delete*.
  - *This day* beside it (× or Ctrl+Alt+B hides it; on the phone, its
    button opens it):
    - Activity: the tasks completed that day, the items created or last
      changed on it, its memos and its events. *Insert* writes them into the
      entry as an *Activity* section of links.
    - The entry's links, both ways.
    - *On this day*: entries of the same day in earlier years.
    - The last entry before the day.
- **Contacts** (search by name, e-mail or phone). On a wide screen the
  contact is centred. + opens the form of a new contact in a window over the
  contact shown; *Edit* changes a contact in place. The form, like those of
  events and tasks, changes only the properties you touched; "Edit as text"
  opens every property as Life Markdown, as `life cal edit` does.
- **Bookmarks** (decisions 0114, 0119): on the left, the views (*All bookmarks*,
  *Unsorted*, *Read later*, *Added this week*, *Duplicates*, *Broken links*), the
  folders as a tree with their counts, without the browsers' root folders: the
  folders of *Toolbar*, *Menu* and *Other* are at the top with your own, a root
  is listed only for bookmarks directly in it, and two folders of one name show
  their root beside them, faint; a folder you name in Move, Rename or New folder
  goes under *Toolbar* (fold them; right-click: *Open*, *Rename or
  move*, *New folder inside*, *Check links*), and the top tags. *Mobile*, the
  phone's bookmarks, is left out of the library. In the header, ⋯
  holds *View options*, *Import*, *Export*, *Browser sync* and *Check links* (desktop), and **+**
  adds a bookmark.
    - **View options** lists where the bookmarks come from: *Toolbar*, *Menu*,
      *Other* and *Mobile* with what each browser calls them, your own folders
      outside them, and bookmarks with no folder, each with how many bookmarks and
      folders it holds. A switch per root shows or hides it: a hidden root's
      bookmarks leave the tree, *All bookmarks*, the views and their counts,
      search and triage on this device, but stay saved, synced and exported, and a
      link to one still opens it. *Root folders* merges the roots at the top (the
      default) or shows them as folders, as in the browser. The options are this
      device's own (see [configuration](configuration.md), *Bookmarks library
      view*). Bookmarks are not in *All* items; search and the notebooks still
  show them.
    - **The library** shows the folder's path as its title, how many bookmarks are
      in how many folders, and three layouts (kept on this computer): a table, cards
      with each page's picture, or folder tiles above the folder's own bookmarks.
      Search titles, addresses, notes and `#tags`; paste a link there and *Add
      this link* adds it. The chips filter: subfolders included or not, a tag, a
      site, the status (*Read later*, *Reading*, *Read*, none, or *Archived*) and
      when it was added; the sort menu orders by folder, title, site, date added,
      tags, link or last opened. Rows show the site's icon (a globe without one, or
      with `app.favicons` off: Settings → Appearance → *Site icons on bookmarks*),
      title, address, folder, tags, date and what the last link check found.
    - **The details column** (desktop; the panel button left of *Add* shows or
      hides it, kept on this computer): a click on a row shows the bookmark there,
      under a preview of the website, live and scaled down. A site that does not
      let other pages show it (many large ones, such as GitHub) shows its picture
      instead, or its icon. A click on the preview opens the page in your browser.
      The live preview asks the site first, like the link checks, so it needs
      *Check bookmark links* on. In triage the same preview tops the card; the
      window button in its toolbar switches between the live page and pictures.
    - **A click** with the details column off opens a row's details in place: the page's picture and description, the URL
      (copy it), the read status, your note and links, a notice for a moved page
      (*Fix URL*) or a broken one, the other copies of the address (*Merge*), and
      *Open*, *Edit*, *Move*, *Delete*. Enter or the ↗ on hover opens the URL in
      your browser.
    - **Many at once**: Ctrl+click adds a row to the selection, Shift+click
      selects a range, Ctrl+A all. A bar then moves (M), tags (T), keeps to read
      later (L), opens (O), archives (A) or deletes (Del) them. Drag rows onto a
      folder in the tree or onto a folder tile. Drag a folder (or a tile) onto
      another to put it inside, or onto the tree's empty space to put it at the
      top; it asks before merging into one of the same name. A browser's own
      root folders stay where they are. J and K move, Space opens the
      details, X selects, E edits, / goes to the search, Escape clears.
    - **+** adds a bookmark: the URL (`go.dev/doc` gets `https://`), and if you
      like a title (else the page's own, fetched from it), a category and *Read
      later*. A URL saved already is pointed out as you type (`http`/`https`,
      `www.`, a trailing slash and tracking parameters do not count); adding it
      opens that bookmark instead. It goes to the notebook `bookmarks`, where
      imports go (made when missing).
    - **Import** lists the browser profiles with bookmarks on this computer, the
      default browser first (as `life bookmark browsers`), and *A file…* (an
      exported `.html`, a Chromium `Bookmarks`, a Firefox `places.sqlite`).
      Choosing one shows what would come in (new, saved already, twice in the
      source); *Import* adds the new ones to the notebook `bookmarks`, as
      `life bookmark import` does. **Export** saves every bookmark as an HTML
      bookmark file. **Browser sync** lists the browsers on this computer and
      whether `life` is set up as their extension's host (*Set up these browsers*
      does it, as `life bookmark sync install`), where the extension is, and the
      browsers that sync, with their last sync and *Pause*, *Resume*, *Allow* (a
      held-back sync) and *Forget*. See *Bookmarks in the browser*.
    - **Unsorted** opens triage, for the bookmarks without a folder (or directly in
      `Other` or `Mobile`), oldest first. *One by one* shows the page, where the
      bookmark came from, a bookmark of the same site you filed already, a saved
      copy of the same address, three suggested folders (1–3; F for another), tags
      to add, and the other unsorted bookmarks that fit the same folder, ticked, to
      file with it (*File all*). Enter files it, L keeps it to read later (it moves
      to the end), A archives, D deletes, S skips, J and K move through the queue,
      O opens the page, Ctrl+Z undoes. *Batch* groups the whole queue by suggested
      folder, with *File all* or *Other folder…* for each group. Suggestions come
      from where you filed bookmarks of the same site or with the same words in
      their titles.
    - On a phone: one pane at a time (the views and folders, then the library or
      triage) with a link back; triage's buttons stay at the bottom. A link shared
      from another app opens *Add bookmark* with it. Links are not checked there.
- **Feeds** (decision 0117): three columns. On the left, *Today*, *All unread*,
  *Starred*, *Read later* and the feeds in their folders (their categories; one
  inside another shows inside it), each with its unread entries, a folder's with
  those of the folders below it. Right-click a feed or a folder for what it can
  do. Drag a feed onto a folder, or a folder onto another, to put it inside; onto
  *No folder* or the empty space to take it out. The keys are those of the tree
  of notes (arrows, Enter). In the middle, the entries of
  what you picked, newest first, *Unread*, *All* or *Starred*, with the feed, the
  age, the start of the text and the picture; more load as you scroll. On the
  right, the entry: its title (a link to the page), the feed and author, the date,
  a YouTube video's picture (click it to watch), an attached file, and the text as
  the feed gives it (scripts, styles and forms removed; pictures load from their
  sites without telling them where they are shown). Opening an entry marks it
  read; it stays in the *Unread* list until you pick another feed. The buttons over
  it, or the keys, mark it unread (M), star it (S) and open it in the browser (O or
  Enter); J and K go to the next and previous entry, Shift+A marks all read (asking
  first above ten). In the header: ↻ asks the server to read every feed now, +
  adds a feed (an address or a site's, a YouTube channel or playlist: *Find* lists
  the feeds there; pick one and a category), and ⋯ imports an OPML file from
  another feed reader or exports yours. Ctrl+B hides the feeds column. Feeds need
  a server: the server reads them, not the app.
- **Files**: a file manager over the network shares of Settings → Network
  shares (see *Network shares* above). On the left, *Locations*: every share
  with its protocol (SMB, WebDAV, SFTP, Disk) and a dot, green when it
  answers, red when it does not (hover it for why); + opens Settings →
  Network shares. Under each share a tree of its folders (a folder's
  subfolders are read when you open it; the chevron opens one without going
  there). System folders (#recycle, #snapshot, @eaDir, ._DAV, dot folders,
  $RECYCLE.BIN, System Volume Information) are hidden: "2 hidden folders ·
  Show" shows them, in the tree and the list, until you hide them again.
  *Pinned*: the folders pinned with the pin button over the list (or *Pin* in
  a folder's ⋯ menu); × unpins. *Storage*: how much of each share's disk or
  account is used, amber from 70 %, red from 90 %, for the shares that say
  (a folder's disk, SMB, SFTP servers with statvfs such as OpenSSH, WebDAV
  servers with quotas such as Nextcloud). Pins follow a folder you rename or
  move in Life.

  In the middle the folder: its path is the title (click a part to go up),
  *Search in …* filters the folder by name or `#tag`, the list / grid switch,
  pin, *Refresh*, *New folder* and *Upload*. Click a column (Name, Kind,
  Size, Modified) to sort, again to turn it round; folders stay first, with
  their number of items. A row's check box (or Ctrl/Shift+click) selects it;
  the bar at the bottom then has *Download* (into a folder you choose; one
  file asks where to save it), *Move*, *Link to…* and *Delete*, Escape or ×
  clears. Hovering a row shows Download, Link to… and ⋯ (Open, Pin, Attach to
  an item, Rename, Move to…, Delete), as does a right-click. Under the list
  "Drop files here" uploads (a click opens the file dialog). The list, the
  sort and whether system folders show are kept on this device.

  A file opens on the right with its kind, size, pages and date, and *Open*,
  *Download*, *Link to…*, *Rename* and ⋯ (Pop out, Attach to an item, Move
  to…, Delete). A PDF shows its pages with thumbnails beside them and a bar
  with the page (‹ ›) and the zoom (− 100 % +, a click on the percentage fits
  the width). Under it *Details* (location, which × copies, kind, size in
  bytes, modified), *Linked to* (+ or *Link to…* searches notes, tasks,
  events, journal entries and contacts; a click opens one, × unlinks it) and
  *Tags* (+ Tag; × removes). Tags and links are kept on this device, not
  synced, as the shares are; renaming, moving or deleting the file in Life
  carries them along (a change made by another program does not).

  The file is shown in the viewer an attachment
  gets (pictures, PDFs, audio, video, text and code, CSV, XLSX, ODS and XLS
  sheets, DOCX and ODT documents, HTML sanitised, SVG, STL models), a
  Markdown file rendered as an item's text is; others with a line saying so.
  *Open* opens it in its default program (the file is copied to this device
  first, again each time), *Download* saves a copy on this device, *Pop out*
  shows it in a floating window as an attachment, *Attach to an item* (search
  and pick a memo, note, project, idea or article) copies it into Life and
  references it at the end of the item's text. An upload never replaces a
  file: a name the folder has gets a number, `photo (2).jpg`; so does a
  download into a folder. Deleting asks first and is for good: a share has
  no bin; deleting a folder deletes all it holds.
  Moving stays inside the share (decision 0086). *Move to…* (on a row, over
  the file, or for the selection) opens a folder chooser that starts in the
  folder shown: click a folder to go in, the path to go up, *New folder…* to
  make one, *Move here* to move. On the desktop, rows drag, the selection
  with them, onto a folder of the list, a folder
  of the tree (a closed one opens when you hold the files over it) or a
  folder in the path above the list; the tree's own folders drag the same way.
  A folder moves with all it holds; a name
  the folder already has is not moved (nothing is replaced), and the notice
  says so. Moving to another share is *later*.
- **The palette**, Ctrl+K (there is no search button): commands and search in one
  input. Commands whose name matches come first (up to five; letters in order
  are enough: "nn" finds New → Note, "cal w" Calendar: week), then the search
  results with the query syntax of `life search`. `>` first lists commands
  only; empty, the palette lists every command, the ones you used last first.
  Commands: go to a page (Today, each item type, Tasks, Calendar day/week/month,
  Journal, Contacts, Conflicts, each Settings page), new memo, task, note,
  project, idea, article, event, journal entry for today or contact (a memo and
  a task in quick capture), Sync now, Full sync, quick capture and the quick
  lists, the theme, folding the menu, and hiding the list or details column.
  ↑/↓ select, Enter runs or opens, Escape closes. A found item opens in this
  window, or in the quick viewer if Settings → Appearance → "Ctrl+K opens
  items" says so; Shift+Enter (or Shift+click) opens it the other way. Other
  results (events, tasks, journal entries, contacts) open in this window.
- **Side columns** (decision 0060): drag the inner edge of the list column
  (Items, Journal, Contacts), of the Calendar's left column, of an item's
  details column or of the task form
  to resize it; a focused edge also moves with ←/→ (Shift: further), Home and
  End, and a double-click puts the default width back. Ctrl+B hides or shows
  the list column while something is open beside it, Ctrl+Alt+B the details
  column (properties, attachments, links); the two buttons at the end of an
  item's or the editor's toolbar do the same. Widths and hidden columns are
  kept on this computer.
- **Conflicts**: field conflicts with both values, conflict copies, and changes
  the server rejected, grouped by error, with **Send again** (as `life sync retry`).
- **The menu** on the left has an icon per screen and item type; its fold button
  (at its top) shrinks it to the icons. At its bottom: the sync state (click
  it to sync now; hover for the last sync and error), Conflicts and Settings.
  Messages such as "Saved" show at the bottom right.
- **Collections** (Settings → Collections): create, edit and delete
  notebooks, calendars and address books, and choose this device's defaults.
  Editing changes the name, description, colour and, for a calendar, what it
  holds; a kind it still holds cannot be removed, and the slug cannot be
  changed here (it is part of the DAV URL; use `life collections rename`). A
  collection is deleted only when empty. When you create a task, event,
  journal entry or contact, several collections fit and none is the default,
  the app asks which one; "Use it from now on" makes it the default. The task,
  event, journal and contact forms let you pick the collection.
- **Settings**, one page per kind in a left column: Sync (pair by scanning a QR
  code or with a code, unpair, a full sync, the sync state), Devices (when
  paired: whether this device is an admin; on an admin device the server's
  devices, revoke one, make one an admin, and Pair a device, which shows a QR
  code for the new device to scan; decisions 0070, 0071), Appearance (theme: system, light, dark; language: the system's, English
  or French, decision 0097; folded menu;
  keeping the quick list open; keeping quick viewers open; where Ctrl+K opens items),
  Notifications (what reminds you, see *Notifications* above), Collections, Logs (the app's log, newest first: sync runs that changed
  something or failed, errors; a level filter, Copy for a bug report, and Open
  the log file; decision 0067), and Configuration: every setting of `config.toml` as a form
  (date format with a preview, week start, time zone, the editors, attachment
  downloads, the server URL for `life login`, running code blocks and their
  languages). A field saves when you leave it and applies at once; only that
  key's line in the file changes, so your comments stay. A value the rules
  refuse shows its error under the field and changes nothing; the round arrow
  removes the key from the file, so its default applies. A change made to the
  file by hand or with `life config edit` shows the next time you open the
  page (decision 0040). Import (desktop only) imports a folder of Markdown
  files as `life import --markdown` does: type a folder or use "Choose
  folder…", pick the type in "Import as" (notes, memos, projects, ideas,
  articles) and the notebook, then Preview shows what would happen (counts,
  categories, merged spellings, files to look at, every note) and Import runs
  it with a progress bar. Website (desktop only) does what `life site` does:
  choose the site folder (an empty one gets "Create site", with a title, an
  address, and a section per type unless you tick notebooks; the title goes
  into the Hugo config, where you set the slogan and license too, as
  `title`, `params.description` and `params.license`, with "Edit Hugo config"
  ("Edit config.yaml" with a site per section);
  a build lists what it moved there from an old `site.toml`), write an items section's introduction ("Introduction": Markdown shown
  before its list of notes, projects or articles), manage a page section's files ("Pages and files": its page, pages under
  it such as `cv` at `/cv/`, files the pages show with a button that copies
  their shortcode, and data files such as `data/movies.json` for the theme's
  shortcodes; text files open in an editor that lists the shortcodes; once
  saved a file is yours and builds never change it), install a theme
  from a git URL, an archive ("Archive…") or a folder, edit the sections
  (path, title, types, notebooks, archived items; the first matching section
  takes an item), see the pages a build writes (and published items no
  section takes), then "Build site" (output in
  the folder's `public/`, Hugo's messages below) or "Preview in browser", which
  runs `hugo server` on this computer until "Stop preview" or the app quits
  ("Update preview" writes changed items). Warnings say when Hugo is missing or
  too old for the theme. About shows the version and commit the app was built
  from, its Go and Wails versions, this device (name, ID, server, changes
  waiting) and what the database holds (items, events, tasks, journal entries,
  contacts, collections, attachments and their size, file locations). "Copy
  details" copies the version and the counts, without paths or names, for a
  bug report.

## Android app (`life-android`)

The Android app runs the same frontend and services as the desktop app, with
its own database in the app's private storage, and syncs with `lifed` (M6, in
progress). Android 6 (API 23) or newer, for the Keystore; tested on Android 15
(phone) and Android 16 (tablet).

### Install

Download `life-android.apk` from a release on the phone and open it (allow your
browser or file manager to install apps when Android asks). Releases are signed
with the same key as `wails3 task phone:release`, so a release installs over a
release build and keeps the app's data; over a debug build it is refused:
uninstall the debug build first, after syncing (uninstalling deletes the app's
database). An APK only installs over one with a lower or equal version code:
releases and edge builds count the commits on `master`, so a later build always
installs over an earlier one.

### Build

Besides what the desktop app needs (Go, Node.js, the Wails CLI) you need the
Android SDK with the NDK and the command-line tools (Android Studio → SDK
Manager), and a full JDK 21 (Debian: `openjdk-21-jdk-headless`; the runtime
alone is not enough). Android Studio's bundled JDK works for debug builds, but
since it moved to Java 25 the lint check of release builds fails with the
project's Android Gradle Plugin (8.7.3); the release workflow uses JDK 21 too.
No emulator is needed; install on a phone with USB debugging on.

```sh
export ANDROID_HOME=$HOME/Android/Sdk
export JAVA_HOME=/usr/lib/jvm/java-21-openjdk-amd64
cd app/wails
wails3 task phone           # debug build: bin/life-android.apk (arm64, about 20 MB)
wails3 task phone:install   # adb install -r (keeps the app's data), then starts it
wails3 task phone:logs      # the app's log
```

`wails3 task phone:release` builds a release APK signed with your own key:
set `ANDROID_KEYSTORE_FILE`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`
and `ANDROID_KEY_PASSWORD`; keep the key out of the repository. Android only
installs an update signed with the key of the installed app, so keep using
the same one (a debug build replaces only a debug build).

Do not use `wails3 task android:run` or `android:run:device`: they uninstall
the app first, which deletes its database and anything not yet synced.

On Xiaomi phones, *Developer options → Install via USB* must be on, and the
phone asks to confirm each install: keep it unlocked and tap Install.

### Pair and use

1. On a paired admin device, open Settings → Devices → Pair a device: it shows
   a QR code. (Or on the server: `lifed pair --qr --url https://…`, or plain
   `lifed pair` for a code to type.)
2. In the app, tap "Not paired: set up sync" (or Settings → Sync), then Scan
   the code and hold the phone over the QR code; allow the camera the first
   time. Or enter the server URL and the code. Leave the device name empty to
   use the phone's name (for example "Redmi Note 14 Pro+ 5G").

The phone must reach the server by name over HTTPS. A name that only your home
DNS knows may not resolve on the phone, which can prefer another DNS server;
a VPN that answers the name (Twingate, Tailscale with split DNS) fixes that at
home and away.

The app syncs on start, when you come back to it, a moment after each change,
every 5 minutes while it is on the screen, and when the network returns after
a failed sync. A change made just before you leave the app is sent at once.
While the app is closed, a background job syncs about every 15 minutes when
there is a network; Android decides the exact moment and may wait longer to
save battery. On phones that limit background work hard (Xiaomi, for
example), setting Life's battery use to "No restrictions" in its app info lets
the job run more regularly. Its runs that changed something or failed are
in the app's log, Settings → Logs (`files/state/app.log` in the app's storage),
marked `why="background, headless"` when the app was closed.
Times and dates follow the phone's time zone, also after travelling, unless
`timezone` is set in its `config.toml`.

**Notifications** (decision 0093). The app reminds you as the desktop app
does (event alarms, tasks and memos due, what is past due, sync problems),
also while it is closed and after the phone restarts. Allow notifications
when the app asks, on its first start (Android 13 and later). A tap opens
what the notification is about; *Snooze 10 min* and a task's *Done* work
without opening the app. Settings → Notifications chooses as on the
desktop. Reminders come at their minute; a reminder synced from another
device while the app is closed comes with the next background sync. On
Xiaomi and other phones that stop apps hard, allow Life's *Autostart* in its
app info, or reminders wait until you open the app.

### Screens on the phone

What to try after building or updating the app, and the week-offline test,
are in [android-checklist.md](android-checklist.md).

The app uses a touch layout on Android (a tablet gets the same one):

- **Tabs** at the bottom: Today, Items, Calendar, Tasks, Search and More. More
  opens a sheet with Journal, Contacts, Bookmarks, Feeds, the item types (each with a + to make a
  new one), Files, Conflicts, Settings, and the sync state with *Sync now*.
- **One pane at a time**: a list, then the item, task or contact full screen,
  with a link back to the list at the top. Android's Back button goes back too.
- **Items**: *Details* opens a sheet with the properties, the outline, the
  links and the attachments; Archive and Delete are in ⋯.
- **Editor**: a plain text area with a toolbar above the keyboard: heading
  (each tap adds a level), bold, italic, list, task, link, `[[` (link to an
  item: a list of matching titles appears as you type) and code, plus 📎 to
  attach a file. While the keyboard is up the tabs hide, so the toolbar sits
  on it. The pen button above it opens the drawing pad (see Drawings); the
  camera and microphone buttons beside it take a photo or record sound (see
  Photos and recordings).
  *Preview* shows the rendered text instead of the editor; its
  checklist boxes tick in the text, as on the desktop.
- **Calendar**: Day, Agenda (the next two weeks, day by day) and Month (dots
  for the days with events; tap a day to open it). The Day view shows the
  hours of `app.calendar.hours` when set; "24h" shows the whole day.
- **Tasks**: the tabs of the desktop and one list of the tasks in the lists
  chosen in Settings → Tasks (every list by default; no board on the phone);
  with several lists, each task shows its list's colour and name. A task
  opens full screen with the desktop's drawer. Swipe a task to the right
  to complete it (or to reopen a completed one); the checkbox works as well.
  The field at the top adds a task with + (or the keyboard's send key).
- **Contacts**: tap a phone number to open the dialer, an e-mail address to
  write a mail.
- **Bookmarks**: the desktop's list, with ↗ on every row to open the link in the
  browser and + to add one; no import or export. *Share* a page from the
  browser (or any app) and pick Life: Add bookmark opens with the link (the first
  `http(s)` address of what was shared).
- **Feeds**: one column at a time: the feeds, then a feed's entries, then the
  entry, each with a link back. + adds a feed; no OPML import or export.
- **Files**: the share's folder (no tree; a menu picks the share), then a file
  full screen with its viewer, as on the desktop. Upload picks files with the phone's picker; attach, rename and
  delete work as on the desktop. Opening a file in another app, popping out and
  saving a copy are *later*.
- **Conflicts**: a banner at the top of every screen while there are open
  conflicts or changes the server rejected; tap it to resolve them.

Attachments are added from the phone's file picker (photos, files), in the
editor or in the item's Details. Not on the phone: the external editor, and
opening or saving an attachment in another app (*later*); images show in the
text. Links to web pages, e-mail addresses and phone numbers open in the app
Android chooses.
