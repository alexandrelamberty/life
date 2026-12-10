#!/bin/sh
# shellcheck disable=SC2016 # the $ENV{…} below are perl, not shell
# Writes the release version into the desktop app's packaging files, before
# a release build (decision 0050). Run it in CI only: the committed files keep
# 0.0.0 so a local build never looks like a release.
#
#   eval "$(scripts/release/version.sh v0.1.0)"; scripts/release/stamp.sh
#
# Needs LIFE_VERSION_NAME and LIFE_VERSION_NUMERIC (from version.sh) and perl,
# which the Linux, macOS and Windows (Git Bash) runners all have.
set -eu

: "${LIFE_VERSION_NAME:?run version.sh first}"
: "${LIFE_VERSION_NUMERIC:?run version.sh first}"

build=$(cd "$(dirname "$0")/../../app/wails/build" && pwd)
export LIFE_VERSION_NAME LIFE_VERSION_NUMERIC

stamp() { # file perl-expression
	before=$(cksum <"$1")
	perl -pi -e "$2" "$1"
	[ "$before" != "$(cksum <"$1")" ] || { echo "stamp.sh: nothing changed in $1" >&2; exit 1; }
}

# macOS: both bundle versions must be numbers (x.y.z).
stamp "$build/darwin/Info.plist" 's{<string>0\.0\.0</string>}{<string>$ENV{LIFE_VERSION_NUMERIC}</string>}g'
# Windows: the version resource and the installer (VIProductVersion adds .0).
stamp "$build/windows/info.json" 's{"0\.0\.0"}{"$ENV{LIFE_VERSION_NUMERIC}"}g'
stamp "$build/windows/nsis/wails_tools.nsh" \
	's{(define INFO_PRODUCTVERSION )"0\.0\.0"}{$1"$ENV{LIFE_VERSION_NUMERIC}"}'
# Linux packages: nfpm turns a semver pre-release into ~rc.1 for deb and rpm.
stamp "$build/linux/nfpm/nfpm.yaml" 's{^version: "0\.0\.0"}{version: "$ENV{LIFE_VERSION_NAME}"}'

echo "stamped $LIFE_VERSION_NAME ($LIFE_VERSION_NUMERIC) into $build"
