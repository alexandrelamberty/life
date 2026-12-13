#!/bin/sh
# Prints the release notes of a tag: its section of CHANGELOG.md, without the
# heading (decision 0069). A pre-release without a section of its own uses the
# section of its release (v0.5.0-rc.1 → "## v0.5.0 …").
#
#   scripts/release/notes.sh v0.5.0-rc.1 > notes.md
#
# Fails when CHANGELOG.md has no section for the tag: write it before tagging.
set -eu

die() { echo "notes.sh: $*" >&2; exit 1; }

[ $# -eq 1 ] || die "usage: notes.sh vX.Y.Z[-pre]"
tag=$1
changelog=${CHANGELOG:-$(dirname "$0")/../../CHANGELOG.md}
[ -f "$changelog" ] || die "no $changelog"

section() { # version: the lines under "## <version> …" up to the next "## "
	awk -v v="$1" '/^## /{ if (on) exit; on = ($2 == v); next } on' "$changelog" |
		sed -e '/./,$!d' | sed -e ':a' -e '/^\n*$/{$d;N;ba' -e '}'
}

out=$(section "$tag")
[ -n "$out" ] || out=$(section "${tag%%-*}")
[ -n "$out" ] || die "CHANGELOG.md has no section \"## $tag\" or \"## ${tag%%-*}\""
printf '%s\n' "$out"
