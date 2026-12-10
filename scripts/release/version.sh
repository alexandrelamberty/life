#!/bin/sh
# Prints the version variables of a release build, one KEY=VALUE per line
# (append them to $GITHUB_ENV). Decision 0050.
#
#   scripts/release/version.sh v0.1.0        a release
#   scripts/release/version.sh v0.1.0-rc.1   a pre-release
#   scripts/release/version.sh edge          a build of master between releases
#
# VERSION              the tag, with its v: life/internal/buildinfo.Version
# LIFE_VERSION_NAME    without the v: packages and Android versionName
# LIFE_VERSION_NUMERIC x.y.z only: Windows and macOS version fields
# LIFE_VERSION_CODE    Android versionCode: 10 × the commits on HEAD, + 1 for
#                      a pre-release, + 2 for a release; edge builds add 0.
#                      It only grows along master, so every build installs
#                      over the one before. Needs the full history.
# LIFE_PRERELEASE      true for -rc, -beta, … and edge builds
set -eu

die() { echo "version.sh: $*" >&2; exit 1; }

[ $# -eq 1 ] || die "usage: version.sh vX.Y.Z[-pre] | edge"
arg=$1

commits=$(git rev-list --count HEAD) || die "not in a git repository"
if [ "$(git rev-parse --is-shallow-repository)" = true ]; then
	die "shallow clone: the version code needs the full history (fetch-depth: 0)"
fi

semver='^v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*(-[0-9A-Za-z.-]+)?$'

if [ "$arg" = edge ]; then
	# The last release tag reachable from HEAD, its patch number + 1.
	last=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || echo v0.0.0)
	base=${last#v}
	base=${base%%-*}
	major=${base%%.*}
	rest=${base#*.}
	minor=${rest%%.*}
	patch=${rest#*.}
	numeric="$major.$minor.$((patch + 1))"
	name="$numeric-edge.$commits"
	code=$((commits * 10))
	pre=true
else
	echo "$arg" | grep -Eq "$semver" || die "not a version tag: $arg (want vX.Y.Z or vX.Y.Z-pre)"
	name=${arg#v}
	numeric=${name%%-*}
	if [ "$name" = "$numeric" ]; then
		code=$((commits * 10 + 2))
		pre=false
	else
		code=$((commits * 10 + 1))
		pre=true
	fi
fi

echo "VERSION=v$name"
echo "LIFE_VERSION_NAME=$name"
echo "LIFE_VERSION_NUMERIC=$numeric"
echo "LIFE_VERSION_CODE=$code"
echo "LIFE_PRERELEASE=$pre"
