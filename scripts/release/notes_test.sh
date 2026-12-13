#!/bin/sh
# Tests for notes.sh (run by CI, .github/workflows/ci.yml).
set -eu
n=$(cd "$(dirname "$0")" && pwd)/notes.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0

cat >"$tmp/CHANGELOG.md" <<'MD'
# Changelog

Intro.

## v0.5.0 — Devices

- QR pairing

- Backups

## v0.4.1-rc.1 — a pre-release of its own

- A fix

## v0.4.0 — Views

- Columns
MD

check() { # tag expected-output
	got=$(CHANGELOG=$tmp/CHANGELOG.md "$n" "$1" 2>&1) || true
	if [ "$got" != "$2" ]; then
		printf 'notes.sh %s\n  got:\n%s\n  want:\n%s\n' "$1" "$got" "$2" >&2
		fail=1
	fi
}

check v0.5.0 "- QR pairing

- Backups"
check v0.5.0-rc.2 "- QR pairing

- Backups"
check v0.4.1-rc.1 "- A fix"
check v0.4.0 "- Columns"
check v0.3.0 "notes.sh: CHANGELOG.md has no section \"## v0.3.0\" or \"## v0.3.0\""
check v0.4.0-rc.1 "- Columns"

# The repository's own CHANGELOG.md has a section for its newest version tag.
last=$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' 2>/dev/null || true)
if [ -n "$last" ] && ! "$n" "$last" >/dev/null; then
	fail=1
fi

[ $fail -eq 0 ] && echo "notes.sh: ok"
exit $fail
