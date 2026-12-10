#!/usr/bin/env bash
# Builds and packages life-desktop for the machine it runs on, into <outdir>,
# with the release file names (decision 0050). Wails needs cgo and the
# platform's webview, so release.yml runs it on one runner per platform:
#
#   linux   life-desktop_linux_<arch>.deb, .rpm, .tar.gz
#   darwin  life-desktop_darwin_<arch>.dmg, .zip (the .app, ad-hoc signed; on a
#           Mac by hand: releases have no macOS build, decision 0050)
#   windows life-desktop_windows_<arch>_setup.exe (per-user NSIS installer)
#
# Needs the variables of version.sh, wails3, Node and, on Linux, the GTK 4 and
# WebKitGTK 6 headers; on Windows, makensis. It stamps the packaging files:
# run it on a clean checkout (git checkout -- app/wails/build restores them).
set -euo pipefail

: "${VERSION:?run version.sh first}"
out=${1:?usage: desktop.sh <outdir>}
mkdir -p "$out"
out=$(cd "$out" && pwd)

root=$(cd "$(dirname "$0")/../.." && pwd)
goos=$(go env GOOS)
goarch=$(go env GOARCH)
export VERSION # read by the Wails Taskfiles (-X buildinfo.Version)

"$root/scripts/release/stamp.sh"
cd "$root/app/wails"

case $goos in
linux)
	wails3 task linux:build
	GOARCH=$goarch wails3 task linux:generate:dotdesktop
	GOARCH=$goarch wails3 task linux:generate:deb
	GOARCH=$goarch wails3 task linux:generate:rpm
	mv bin/life-desktop.deb "$out/life-desktop_linux_$goarch.deb"
	mv bin/life-desktop.rpm "$out/life-desktop_linux_$goarch.rpm"
	# The tar.gz, for distributions without deb or rpm (install.sh).
	stage=$(mktemp -d)
	mkdir "$stage/life-desktop"
	install -m 0755 bin/life-desktop "$stage/life-desktop/life-desktop"
	install -m 0644 build/linux/life-desktop.desktop build/appicon.png ../../LICENSE "$stage/life-desktop/"
	tar --owner=0 --group=0 --numeric-owner -czf "$out/life-desktop_linux_$goarch.tar.gz" -C "$stage" life-desktop
	rm -rf "$stage"
	;;
darwin)
	wails3 task darwin:package # bin/life-desktop.app, ad-hoc signed
	wails3 task darwin:create:dmg
	ditto -c -k --keepParent bin/life-desktop.app "$out/life-desktop_darwin_$goarch.zip"
	mv bin/*.dmg "$out/life-desktop_darwin_$goarch.dmg"
	;;
windows)
	# Per-user: installs into %LOCALAPPDATA%\Programs without admin rights.
	INSTALL_SCOPE=user wails3 task windows:package
	mv "bin/life-desktop-$goarch-installer.exe" "$out/life-desktop_windows_${goarch}_setup.exe"
	;;
*)
	echo "desktop.sh: no desktop app for $goos" >&2
	exit 1
	;;
esac

ls -l "$out"
