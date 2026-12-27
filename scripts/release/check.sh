#!/bin/sh
# Checks that HEAD may carry a version tag, before release.sh makes it and
# again in release.yml before anything is built (decision 0140). It prints
# every problem it finds and changes nothing.
#
#   scripts/release/check.sh v0.12.0-rc.1        before tagging
#   scripts/release/check.sh --ci v0.12.0-rc.1   the tag is made: also check
#                                                that master holds its commit
#
# What it refuses:
#   - a name that is not vX.Y.Z or vX.Y.Z-rc.N, or a tag that exists;
#   - a version that does not follow the last one, an rc out of order;
#   - a vX.Y-… branch that is not merged into HEAD;
#   - a vX.Y.0 without a pre-release, or with more than docs changed since;
#   - a missing CHANGELOG.md section, or a heading that says "unreleased" for
#     a release (or does not for a pre-release);
#   - a version skipped without a word in the notes of the one that ships it.
set -eu

die() { echo "check.sh: $*" >&2; exit 1; }
problems=0
bad() { echo "check.sh: $*" >&2; problems=$((problems + 1)); }

ci=false
if [ "${1:-}" = --ci ]; then ci=true; shift; fi
[ $# -eq 1 ] || die "usage: check.sh [--ci] vX.Y.Z[-rc.N]"
tag=$1
num='(0|[1-9][0-9]*)'
echo "$tag" | grep -Eqx "v$num\.$num\.$num(-rc\.[1-9][0-9]*)?" ||
	die "not a version: $tag (want vX.Y.Z or vX.Y.Z-rc.N)"

here=$(cd "$(dirname "$0")" && pwd)
cd "$(git rev-parse --show-toplevel)"
[ "$(git rev-parse --is-shallow-repository)" = false ] || die "shallow clone: fetch the full history"

base=${tag%%-*} # vX.Y.Z
rc=
[ "$tag" = "$base" ] || rc=${tag##*-rc.}
plain=${base#v}
major=${plain%%.*}
patch=${plain##*.}
minor=${plain#*.}
minor=${minor%.*}

exists() { git rev-parse -q --verify "refs/tags/$1" >/dev/null; }
in_head() { git merge-base --is-ancestor "$1" HEAD; }

if $ci; then
	in_head "refs/tags/$tag" && [ "$(git rev-parse "refs/tags/$tag^{commit}")" = "$(git rev-parse HEAD)" ] ||
		bad "$tag is not on this commit"
	git merge-base --is-ancestor HEAD refs/remotes/origin/master ||
		bad "master does not hold this commit: push the tag and master together (scripts/release/release.sh)"
elif exists "$tag"; then
	bad "$tag exists already: a version tag is never moved, take the next number"
fi

# The version tags HEAD holds, without the one being checked.
tags=$(git tag --merged HEAD | grep -Ex "v$num\.$num\.$num(-rc\.[1-9][0-9]*)?" | grep -Fxv "$tag" || true)
has() { printf '%s\n' "$tags" | grep -Fqx "$1"; }

# Order: the version follows the last one, one step at a time.
prev=$(printf '%s\n' "$tags" | sed 's/-.*//' | grep -Fxv "$base" | sort -uV | tail -n 1)
order=true
if [ -n "$prev" ]; then
	p=${prev#v}
	pmajor=${p%%.*}
	ppatch=${p##*.}
	pminor=${p#*.}
	pminor=${pminor%.*}
	case $plain in
	"$pmajor.$pminor.$((ppatch + 1))" | "$pmajor.$((pminor + 1)).0" | "$((pmajor + 1)).0.0") ;;
	*) order=false; bad "$base does not follow $prev: want v$pmajor.$pminor.$((ppatch + 1)), v$pmajor.$((pminor + 1)).0 or v$((pmajor + 1)).0.0" ;;
	esac
fi
if [ -n "$rc" ]; then
	has "$base" && bad "$base is released already: $tag comes too late"
	if [ "$rc" -gt 1 ] && ! has "$base-rc.$((rc - 1))"; then
		bad "$base-rc.$((rc - 1)) is not in this history: pre-releases count up from rc.1"
	elif [ "$rc" -gt 1 ] && [ "$(git rev-parse "$base-rc.$((rc - 1))^{commit}")" = "$(git rev-parse HEAD)" ]; then
		bad "nothing changed since $base-rc.$((rc - 1))"
	fi
fi

# Everything of this version is merged: branches are named vX.Y-….
for ref in $(git for-each-ref --format='%(refname)' refs/heads refs/remotes); do
	case $ref in
	refs/heads/*) name=${ref#refs/heads/} ;;
	*) name=${ref#refs/remotes/*/} ;;
	esac
	case $name in
	"v$major.$minor-"*)
		in_head "$ref" || bad "${ref#refs/*/} is not merged: $(git rev-list --count "HEAD..$ref") commits would be left out"
		;;
	esac
done

# A release is its last pre-release, with at most its docs changed since.
if [ -z "$rc" ]; then
	last=$(printf '%s\n' "$tags" | grep -E "^v$major\.$minor\.$patch-rc\." | sort -V | tail -n 1 || true)
	if [ -n "$last" ]; then
		changed=$(git diff --name-only "$last" HEAD -- . ':(exclude,glob)**/*.md' ':(exclude)docs' ':(exclude)website')
		if [ -n "$changed" ]; then
			bad "more than docs changed since $last, tag $base-rc.$((${last##*-rc.} + 1)) and try that first:"
			printf '%s\n' "$changed" | head -n 10 | sed 's/^/  /' >&2
		fi
	elif [ "$patch" = 0 ]; then
		bad "$base has no pre-release: tag $base-rc.1 and try it first"
	fi
fi

# The changelog.
changelog=CHANGELOG.md
heading=$(awk -v v="$base" '/^## / && $2 == v { print; exit }' "$changelog")
if notes=$("$here/notes.sh" "$tag" 2>&1) && [ -n "$heading" ]; then
	if [ -n "$rc" ]; then
		case $heading in
		*"(unreleased)") ;;
		*) bad "CHANGELOG.md: \"$heading\" must end with (unreleased) until the release" ;;
		esac
	else
		echo "$heading" | grep -Eq '\([0-9]{4}-[0-9]{2}-[0-9]{2}\)$' ||
			bad "CHANGELOG.md: \"$heading\" must end with the release's date, (YYYY-MM-DD)"
	fi
	if $order && [ -n "$prev" ] && ! has "$prev"; then
		printf '%s\n' "$notes" | grep -Fq "$prev" ||
			bad "$prev never got a release: release it first, or say in the section of $base that it holds $prev"
	fi
else
	bad "CHANGELOG.md has no section \"## $base — <theme>\""
fi

[ $problems -eq 0 ] || exit 1
echo "check.sh: $tag may go on $(git rev-parse --short HEAD)"
