#!/bin/sh
# Life Suite installer for Linux and macOS (decision 0050, docs/setup.md "Install").
#
#   curl -fsSL https://github.com/alexandrelamberty/life/releases/latest/download/install.sh | sh
#   curl -fsSL …/install.sh | sh -s -- desktop
#   curl -fsSL …/install.sh | sh -s -- lifed --version v0.1.0
#
# What it installs:
#   life     the CLI: /usr/local/bin as root, else ~/.local/bin
#   desktop  life-desktop: the .deb or .rpm with apt or dnf (pulls GTK 4 and
#            WebKitGTK 6), else the tar.gz into ~/.local; on macOS the app
#            into ~/Applications
#   lifed    the server: the .deb or .rpm with apt or dnf, else the binary,
#            the lifed user and the systemd units; the service is not started.
#            With --dir or --no-service: the binary only (also on macOS).
#
# Options: --version vX.Y.Z (default: the release this script comes from),
# --dir DIR (where binaries go), --no-service (lifed: binary only).
# Every download is checked against the release's SHA256SUMS.
# Windows: install.ps1.
set -eu

REPO=alexandrelamberty/life
# The release workflow writes the release's tag here.
DEFAULT_VERSION=latest

die() { echo "install.sh: $*" >&2; exit 1; }
say() { echo "==> $*"; }

component=life
version=${LIFE_VERSION:-$DEFAULT_VERSION}
dir=${LIFE_INSTALL_DIR:-}
service=yes
while [ $# -gt 0 ]; do
	case $1 in
	life | lifed | desktop) component=$1 ;;
	--version) [ $# -ge 2 ] || die "--version needs a value"; version=$2; shift ;;
	--version=*) version=${1#*=} ;;
	--dir) [ $# -ge 2 ] || die "--dir needs a value"; dir=$2; shift ;;
	--dir=*) dir=${1#*=} ;;
	--no-service) service=no ;;
	-h | --help) sed -n '2,24p' "$0" 2>/dev/null || echo "see docs/setup.md, Install"; exit 0 ;;
	*) die "unknown argument: $1 (want life, lifed or desktop, --version, --dir, --no-service)" ;;
	esac
	shift
done

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) die "unsupported system $(uname -s); on Windows use install.ps1" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) die "unsupported processor $(uname -m)" ;;
esac

# LIFE_INSTALL_BASE replaces the download location (tests: a local folder as file://…).
if [ -n "${LIFE_INSTALL_BASE:-}" ]; then
	base=$LIFE_INSTALL_BASE
elif [ "$version" = latest ]; then
	base=https://github.com/$REPO/releases/latest/download
else
	case $version in v* | edge) ;; *) version=v$version ;; esac
	base=https://github.com/$REPO/releases/download/$version
fi

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL --proto '=https,file' -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -q -O "$2" "$1"; }
else
	die "needs curl or wget"
fi
if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
	die "needs sha256sum or shasum"
fi

if [ "$(id -u)" -eq 0 ]; then
	as_root() { "$@"; }
elif command -v sudo >/dev/null 2>&1; then
	as_root() { sudo "$@"; }
else
	as_root() { die "needs root for: $* (run as root, or with sudo installed)"; }
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

# get <asset>: downloads it into $tmp and checks it against SHA256SUMS.
get() {
	[ -f "$tmp/SHA256SUMS" ] || fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" ||
		die "cannot download $base/SHA256SUMS (is $version a release?)"
	want=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
	[ -n "$want" ] || die "$1 is not in this release"
	say "downloading $1"
	fetch "$base/$1" "$tmp/$1" || die "cannot download $base/$1"
	[ "$(sha256 "$tmp/$1")" = "$want" ] || die "$1: checksum mismatch, not installed"
}

# bindir: --dir, else /usr/local/bin for root, else ~/.local/bin.
bindir() {
	if [ -n "$dir" ]; then
		echo "$dir"
	elif [ "$(id -u)" -eq 0 ]; then
		echo /usr/local/bin
	else
		echo "$HOME/.local/bin"
	fi
}

install_bin() { # file dir
	mkdir -p "$2"
	cp "$1" "$2/$(basename "$1").new"
	chmod 0755 "$2/$(basename "$1").new"
	mv "$2/$(basename "$1").new" "$2/$(basename "$1")" # also replaces a running binary
	say "installed $2/$(basename "$1")"
	case ":$PATH:" in
	*":$2:"*) ;;
	*) echo "    $2 is not in your PATH: add it to your shell's profile" ;;
	esac
}

# pkg <name>: installs <name>_linux_<arch>.deb or .rpm when apt or dnf is here
# (the .rpm names Fedora's packages; other distributions take the tar.gz).
pkg() {
	if command -v apt-get >/dev/null 2>&1; then
		get "$1_linux_$arch.deb"
		cp "$tmp/$1_linux_$arch.deb" "$tmp/pkg.deb"
		chmod 0644 "$tmp/pkg.deb"
		chmod 0755 "$tmp"   # apt reads the file as _apt
		as_root apt-get install -y "$tmp/pkg.deb"
	elif command -v dnf >/dev/null 2>&1; then
		get "$1_linux_$arch.rpm"
		as_root dnf install -y "$tmp/$1_linux_$arch.rpm"
	else
		return 1
	fi
}

install_life() {
	get "life_${os}_$arch.tar.gz"
	tar -xzf "$tmp/life_${os}_$arch.tar.gz" -C "$tmp" life
	install_bin "$tmp/life" "$(bindir)"
	echo "    next: life login https://<your server> (docs/setup.md)"
}

install_lifed() {
	if [ "$os" = darwin ] || [ -n "$dir" ] || [ "$service" = no ]; then
		get "lifed_${os}_$arch.tar.gz"
		tar -xzf "$tmp/lifed_${os}_$arch.tar.gz" -C "$tmp" lifed
		install_bin "$tmp/lifed" "$(bindir)"
		return
	fi
	if pkg lifed; then
		return
	fi
	# Another distribution: what the packages do, by hand.
	command -v systemctl >/dev/null 2>&1 || die "no apt, dnf or systemd here: use --no-service for the binary only"
	get "lifed_linux_$arch.tar.gz"
	mkdir "$tmp/lifed"
	tar -xzf "$tmp/lifed_linux_$arch.tar.gz" -C "$tmp/lifed"
	cd "$tmp/lifed"
	as_root install -m 0755 lifed /usr/local/bin/lifed
	as_root install -m 0755 deploy/lifed-backup.sh /usr/local/bin/lifed-backup
	as_root sh deploy/packaging/preinstall.sh
	as_root install -m 0644 deploy/lifed.service deploy/lifed-backup.service deploy/lifed-backup.timer /etc/systemd/system/
	as_root sh deploy/packaging/postinstall.sh
	cd - >/dev/null
	say "installed /usr/local/bin/lifed and its systemd units"
}

install_desktop() {
	if [ "$os" = darwin ]; then
		[ "$arch" = arm64 ] || die "life-desktop for macOS is built for Apple silicon only"
		get life-desktop_darwin_arm64.zip
		apps=${dir:-$HOME/Applications}
		mkdir -p "$apps"
		ditto -x -k "$tmp/life-desktop_darwin_arm64.zip" "$tmp/app"
		rm -rf "$apps/life-desktop.app"
		mv "$tmp/app/life-desktop.app" "$apps/"
		# Not signed by Apple: a file downloaded by curl has no quarantine
		# flag, but clear it in case.
		xattr -dr com.apple.quarantine "$apps/life-desktop.app" 2>/dev/null || true
		say "installed $apps/life-desktop.app"
		return
	fi
	if [ -z "$dir" ] && pkg life-desktop; then
		return
	fi
	# No apt or dnf: the tar.gz into ~/.local (or --dir).
	get "life-desktop_linux_$arch.tar.gz"
	tar -xzf "$tmp/life-desktop_linux_$arch.tar.gz" -C "$tmp"
	install_bin "$tmp/life-desktop/life-desktop" "$(bindir)"
	if [ "$(id -u)" -ne 0 ] && [ -z "$dir" ]; then
		data=${XDG_DATA_HOME:-$HOME/.local/share}
		mkdir -p "$data/applications" "$data/icons/hicolor/128x128/apps"
		sed "s|^Exec=.*|Exec=$(bindir)/life-desktop|" "$tmp/life-desktop/life-desktop.desktop" >"$data/applications/life-desktop.desktop"
		cp "$tmp/life-desktop/appicon.png" "$data/icons/hicolor/128x128/apps/life-desktop.png"
	fi
	echo "    life-desktop needs GTK 4 and WebKitGTK 6 (libgtk-4-1, libwebkitgtk-6.0-4 or your distribution's names)"
}

say "Life Suite $version: $component for $os/$arch"
case $component in
life) install_life ;;
lifed) install_lifed ;;
desktop) install_desktop ;;
esac
