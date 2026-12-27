#!/bin/sh
# Tags master as a pre-release or a release and pushes it (decision 0140).
# This is the only way a version tag is made:
#
#   scripts/release/release.sh v0.12.0-rc.1         check, ask, tag, push
#   scripts/release/release.sh --check v0.12.0-rc.1 only check
#   scripts/release/release.sh --yes v0.12.0-rc.1   do not ask
#
# The tag and master go to GitHub in one atomic push: both arrive or neither
# does, and the edge build of the same push already sees the tag, so it is
# named after it. Every other remote (Forgejo) gets the same afterwards.
#
# The GitHub remote is found by its address; RELEASE_REMOTE=<name> names
# another one.
set -eu

die() { echo "release.sh: $*" >&2; exit 1; }

mode=ask
case ${1:-} in
--check) mode=check; shift ;;
--yes) mode=yes; shift ;;
esac
[ $# -eq 1 ] || die "usage: release.sh [--check | --yes] vX.Y.Z[-rc.N]"
tag=$1

here=$(cd "$(dirname "$0")" && pwd)
cd "$(git rev-parse --show-toplevel)"

remote=${RELEASE_REMOTE:-}
if [ -z "$remote" ]; then
	for r in $(git remote); do
		case $(git remote get-url "$r") in
		*github.com[:/]alexandrelamberty/life | *github.com[:/]alexandrelamberty/life.git) remote=$r; break ;;
		esac
	done
fi
[ -n "$remote" ] || die "no remote points to github.com/alexandrelamberty/life (set RELEASE_REMOTE)"

# Without --tags: the edge tag moves with every build.
git fetch -q --prune --no-tags "$remote" "+refs/heads/*:refs/remotes/$remote/*" || die "cannot fetch $remote"
git fetch -q --no-tags "$remote" 'refs/tags/v*:refs/tags/v*' ||
	die "a version tag here differs from the one on $remote (git ls-remote --tags $remote)"

[ "$(git symbolic-ref -q --short HEAD || true)" = master ] || die "not on master: releases are tagged there"
[ -z "$(git status --porcelain --untracked-files=no)" ] || die "uncommitted changes: commit them first"
git merge-base --is-ancestor "refs/remotes/$remote/master" HEAD ||
	die "$remote/master has commits that master lacks: git pull $remote master"

"$here/check.sh" "$tag"

# Work that may have been forgotten: branches touched since the last release.
last=$(git tag --merged HEAD --sort=-v:refname | grep -Ex 'v[0-9]+\.[0-9]+\.[0-9]+' | head -n 1 || true)
since=0
[ -z "$last" ] || since=$(git log -1 --format=%ct "$last")
left=$(git for-each-ref --no-merged HEAD --format='%(committerdate:unix) %(refname:short) (%(committerdate:short))' \
	refs/heads "refs/remotes/$remote" | awk -v s="$since" '$1 > s { $1 = ""; print " " $0 }' | grep -v "$remote/dependabot/" || true)

echo
echo "$tag on $(git log -1 --format='%h %s')"
echo "to $remote ($(git remote get-url "$remote"))"
if [ -n "$left" ]; then
	echo
	echo "Not in it, these newer branches:"
	printf '%s\n' "$left"
fi
# A branch is merged once, then deleted; the next work takes a new one.
merged=$(git for-each-ref --merged HEAD --format='%(refname)' refs/heads "refs/remotes/$remote" |
	sed -e 's,^refs/heads/,,' -e 's,^refs/remotes/,,' | grep -Evx "master|$remote/(master|HEAD)" || true)
if [ -n "$merged" ]; then
	echo
	echo "Merged, can be deleted:"
	printf '%s\n' "$merged" | sed 's/^/  /'
fi
[ "$mode" != check ] || exit 0
if [ "$mode" = ask ]; then
	echo
	printf 'Tag and push? This starts the public build. [y/N] '
	read -r answer || answer=
	case $answer in y | Y | yes) ;; *) die "stopped, nothing was tagged" ;; esac
fi

git tag -a "$tag" -m "Life Suite $tag"
if ! git push --atomic "$remote" refs/heads/master "refs/tags/$tag"; then
	git tag -d "$tag" >/dev/null
	die "the push failed, nothing was released and the local tag is gone"
fi

for r in $(git remote); do
	[ "$r" != "$remote" ] || continue
	git push "$r" refs/heads/master "refs/tags/$tag" ||
		echo "release.sh: $r did not take it, push it later: git push $r master $tag" >&2
done

cat <<TXT

$tag is pushed. The build takes a while:
  https://github.com/alexandrelamberty/life/actions/workflows/release.yml
Then install it on the server first, and after it on every device.
TXT
