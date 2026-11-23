# Setup

How to build, install and run `life` and `lifed` in their current state (after
milestone M0). Sections marked *later* describe what the spec plans and are not
built yet.

## Requirements

- Go 1.26 or newer. The `go` command downloads a newer toolchain automatically if
  yours is older, unless `GOTOOLCHAIN=local` is set.
- No C compiler is needed to build: SQLite is pure Go (`modernc.org/sqlite`).

Release binaries are built for linux/amd64, linux/arm64, darwin/arm64 and
windows/amd64. Other platforms that Go supports should work but are not tested.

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

### Create the database

```sh
sudo -u lifed lifed migrate
# database /var/lib/lifed/lifed.db: schema version 1, epoch 01…
```

`migrate` is safe to run again. It applies only pending migrations, and it leaves
the epoch unchanged.

The data directory then holds:

| Path | Content |
| --- | --- |
| `lifed.db` (+ `-wal`, `-shm`) | The SQLite database, in WAL mode |
| `blobs/` | Attachment files (*later*) |

### Run as a service (*later*)

`lifed serve`, a systemd unit and a Docker image arrive with the server in M2.
Backups with Litestream and the restore procedure arrive in M4 (spec section 14).

## CLI (`life`)

### Install

Copy `bin/life` somewhere on your `PATH`, for example `~/.local/bin/`.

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

Only `life version` exists today. The item commands (`life memo new`,
`life note edit`, search, export) arrive in M1, and the calendar, task, journal and
contact commands arrive in M4. The full command list is in spec section 11.

### Pair with a server (*later*)

`lifed pair` and `life login` arrive in M2. The device token is stored in the OS
keyring, never in `config.toml`.
