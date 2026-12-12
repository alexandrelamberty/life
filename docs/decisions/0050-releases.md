# 0050 — Releases on GitHub, install scripts

2026-12-10 · Between M5/M6 checks and the suite's multi-device test · Spec section 3

## Context

Every part was built by hand on the main computer: `go build` for `life` and
`lifed`, `wails3 build` for the desktop app, `wails3 task phone:release` for
the APK, then copied to each device. Testing the whole suite on several
machines (server, PC, phone, tablet), and letting other people install it,
needs builds that come from one commit, one place to download them and a
one-line install for each part.

The spec named GoReleaser for the CLI and the server (section 3). The desktop
app needs cgo and the platform's webview, so it cannot be cross-compiled like
them; the Forgejo CI (decision 0006) has linux/amd64 runners only.

## Decision

**GitHub builds and hosts the releases.** The repository is public on GitHub,
which has the arm64 and Windows runners and a registry. Forgejo stays the
main CI. A `vX.Y.Z` tag pushed to GitHub runs `.github/workflows/release.yml`:
`ci.yml` first, then GoReleaser for `life` and `lifed`, the desktop app on one
native runner per platform, the Android APK, and a `publish` job that adds the
install scripts and `SHA256SUMS`, records build provenance (GitHub artifact
attestations) and publishes the draft release. A smoke test then installs from
the published release on Linux and Windows.

**What a release has.** `life` and `lifed` for linux, darwin and windows on
amd64 and arm64 (pure Go, D10); `lifed` also as `.deb`, `.rpm` (the `lifed`
user, folders and systemd units, not started) and a multi-arch image
`ghcr.io/alexandrelamberty/lifed`; `life-desktop` as `.deb`, `.rpm` and
`.tar.gz` for linux amd64 and arm64, a per-user NSIS installer for Windows
x64 (no macOS app, see below); `life-android.apk`
for arm64. File names carry no version, so `releases/latest/download/<name>`
always works.

**One version for the whole suite**, the tag. Server and clients speak one
sync API, so they are released together. `scripts/release/version.sh` derives
every version field from the tag; `stamp.sh` writes it into the desktop
packaging files in CI (the committed files keep `0.0.0`). The Android version
code is 10 × the commits on `HEAD`, + 2 for a release, + 1 for a pre-release:
the plan computed it from the semver numbers, but a commit count grows along
`master` for releases, pre-releases and edge builds alike, so each installs
over the one before.

**Install scripts.** `install.sh` (Linux, macOS; POSIX `sh`, curl or wget)
installs `life`, `desktop` or `lifed`: the `.deb` or `.rpm` through apt or dnf
when present (dependencies come with them), else the `.tar.gz`. `install.ps1`
does the same on Windows without admin rights. Both check every download
against `SHA256SUMS`. The release workflow writes the tag into the copy it
publishes, so a release's script installs that release. openSUSE and other
distributions take the tarball: the desktop `.rpm` names Fedora's packages.

**Not signed by Microsoft yet.** Files fetched by the scripts carry no Mark of
the Web, so they open without a warning; setup.md says how to open a browser
download. The APK is signed with the owner's key from the repository secrets:
the same key as the installed app, or Android refuses the update.

**Edge builds.** `edge.yml` calls `release.yml` in edge mode on every push to
`master`: the same files in a moving `edge` pre-release and `lifed:edge`, to
try a commit on every device before a release.

**Also in this change.** The units start `lifed` and `lifed-backup` by bare
name (systemd 239 or newer searches `/usr/local/bin`, then `/usr/bin`), so the
same files serve a manual install and the packages. The desktop packages
install into `/usr/bin` instead of `/usr/local/bin`, and the Wails template
placeholders ("My Product", "My Company") are replaced in the packaging files.
Dependabot keeps the actions, which are pinned by commit, current.

## Consequences

- A release is a tag push; a failed job leaves an unpublished draft.
- The edge builds were the first runs on GitHub's Windows runners; the
  Windows installer was not tried on a real machine. Linux
  packages and `install.sh` were tested in Debian 13, Fedora, Arch and Alpine
  containers.
- The image on ghcr.io is private until it is made public once in the
  package settings.
- AppImage, Homebrew, winget, F-Droid, a signed Windows build and a macOS
  desktop build are *later*. Macs get `life` and `lifed`, compiled on Linux
  and not tested there.
- The suite is MIT-licensed (`LICENSE`); the archives and packages carry the
  file and the packages declare MIT.

## Update 2026-12-10: no macOS runners

The first edge builds waited for GitHub's macOS arm64 runners again and again
("not acquired … even after multiple attempts", capacity warnings): four jobs in
one day were cancelled after 15 minutes without starting, and each blocked the
whole build. Releases therefore use no macOS runner: no macOS desktop app, no
macOS test job, no macOS smoke test. `life` and `lifed` for darwin are still
built, by GoReleaser on Linux. `scripts/release/desktop.sh` keeps its darwin
branch for a build by hand on a Mac (docs/setup.md, "Desktop app").

## Update 2026-12-12: versioned copies

A release also carries every file a second time with its version in the name,
so a downloaded file says which release it is from: `life_0.1.0_linux_amd64.tar.gz`
beside `life_linux_amd64.tar.gz`, `life-android_0.1.0.apk` beside
`life-android.apk` (`scripts/release/versioned.sh`, in the publish job). The
plain names stay, so `releases/latest/download/<name>` and the install scripts
are unchanged. `SHA256SUMS` lists both. Edge builds keep the plain names only:
they are replaced on every push and their title carries the build number. The
workflow's own artifacts (between jobs) carry the version too.
