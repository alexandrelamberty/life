#!/bin/sh
# Tests for version.sh (run by CI, .github/workflows/ci.yml): the names, and
# Android version codes that grow from edge to pre-release to release.
set -eu
v=$(dirname "$0")/version.sh
n=$(git rev-list --count HEAD)
fail=0

check() { # args… expected-output
	want=$(printf '%s\n' "$2")
	got=$("$v" "$1" 2>&1) || true
	if [ "$got" != "$want" ]; then
		printf 'version.sh %s\n  got:\n%s\n  want:\n%s\n' "$1" "$got" "$want" >&2
		fail=1
	fi
}

check v0.1.0 "VERSION=v0.1.0
LIFE_VERSION_NAME=0.1.0
LIFE_VERSION_NUMERIC=0.1.0
LIFE_VERSION_CODE=$((n * 10 + 2))
LIFE_PRERELEASE=false"
check v1.20.3-rc.2 "VERSION=v1.20.3-rc.2
LIFE_VERSION_NAME=1.20.3-rc.2
LIFE_VERSION_NUMERIC=1.20.3
LIFE_VERSION_CODE=$((n * 10 + 1))
LIFE_PRERELEASE=true"
check v1.2 "version.sh: not a version tag: v1.2 (want vX.Y.Z or vX.Y.Z-pre)"
check 1.2.3 "version.sh: not a version tag: 1.2.3 (want vX.Y.Z or vX.Y.Z-pre)"
check v1.2.3-bad_suffix "version.sh: not a version tag: v1.2.3-bad_suffix (want vX.Y.Z or vX.Y.Z-pre)"

edge=$("$v" edge)
echo "$edge" | grep -qx "LIFE_VERSION_CODE=$((n * 10))" || { echo "edge code: $edge" >&2; fail=1; }
echo "$edge" | grep -qx "LIFE_PRERELEASE=true" || { echo "edge pre-release: $edge" >&2; fail=1; }
echo "$edge" | grep -Eqx "LIFE_VERSION_NAME=[0-9]+\.[0-9]+\.[0-9]+-edge\.$n" || { echo "edge name: $edge" >&2; fail=1; }

[ $fail -eq 0 ] && echo "version.sh: ok"
exit $fail
