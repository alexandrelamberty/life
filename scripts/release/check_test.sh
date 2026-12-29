#!/bin/sh
# Tests for check.sh and release.sh (run by CI, .github/workflows/ci.yml), in
# throwaway repositories with local folders for GitHub and Forgejo.
set -eu
src=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_NOSYSTEM=1
git config --global user.name t
git config --global user.email t@t
git config --global init.defaultBranch master
git config --global advice.detachedHead false
fail=0

commit() { # message [file]: a commit that changes file
	echo "$1" >>"${2:-code.go}"
	git add -A
	git commit -q -m "$1"
}
changelog() { # heading [notes]: a new first section
	{ printf '## %s\n\n%s\n\n' "$1" "${2:-- Something}"; cat CHANGELOG.md; } >new
	mv new CHANGELOG.md
	git add -A
	git commit -q -m "changelog: $1"
}
tag() { git tag -a "$1" -m "$1"; }
expect() { # name expected-text command…: the output must have the text
	name=$1 want=$2
	shift 2
	got=$("$@" 2>&1 </dev/null) || true
	if ! printf '%s\n' "$got" | grep -Fq -- "$want"; then
		printf '%s\n  got:\n%s\n  want: %s\n' "$name" "$got" "$want" >&2
		fail=1
	fi
}
check() { name=$1 want=$2; shift 2; expect "$name" "$want" scripts/release/check.sh "$@"; }

# v0.1.0 is released, v0.2 is merged with its section written.
git init -q "$tmp/repo"
cd "$tmp/repo"
mkdir -p scripts/release docs
cp "$src/check.sh" "$src/release.sh" "$src/notes.sh" scripts/release/
echo "# Changelog" >CHANGELOG.md
changelog "v0.1.0 — First (2026-01-01)"
tag v0.1.0-rc.1
commit docs docs/a.md
tag v0.1.0
git checkout -q -b v0.2-things
commit two
git checkout -q master

check "branch not merged" "v0.2-things is not merged: 1 commits" v0.2.0-rc.1
git merge -q --no-ff -m merge v0.2-things
check "no section" 'no section "## v0.2.0' v0.2.0-rc.1
changelog "v0.2.0 — Second (unreleased)"
check "first rc" "v0.2.0-rc.1 may go on" v0.2.0-rc.1
check "bad name" "not a version" v0.2.0-beta.1
check "bad number" "not a version" v0.2.0-rc.01
check "no v" "not a version" 0.2.0
check "existing tag" "v0.1.0 exists already" v0.1.0
check "rc after its release" "v0.1.0 is released already" v0.1.0-rc.2
check "skipped version" "v0.3.0 does not follow v0.1.0" v0.3.0-rc.1
check "skipped rc" "v0.2.0-rc.1 is not in this history" v0.2.0-rc.2
check "release without rc" "v0.2.0 has no pre-release" v0.2.0

tag v0.2.0-rc.1
check "same commit" "nothing changed since v0.2.0-rc.1" v0.2.0-rc.2
check "unreleased heading" "must end with the release's date" v0.2.0
sed -i.bak 's/(unreleased)/(2026-02-01)/' CHANGELOG.md && rm CHANGELOG.md.bak
git commit -q -am "changelog: date"
check "release" "v0.2.0 may go on" v0.2.0
check "dated heading for an rc" "must end with (unreleased)" v0.2.0-rc.2
commit fix
check "code after the rc" "tag v0.2.0-rc.2 and try that first" v0.2.0
check "code after the rc, listed" "  code.go" v0.2.0

# v0.2.0 is never released: v0.3.0 must say that it holds it.
changelog "v0.3.0 — Third (unreleased)"
check "silent skip" "v0.2.0 never got a release" v0.3.0-rc.1
changelog "v0.3.0 — Third (unreleased)" "Also holds v0.2.0."
check "said skip" "v0.3.0-rc.1 may go on" v0.3.0-rc.1

# release.sh, with a folder for each remote.
git init -q --bare "$tmp/hub"
git init -q --bare "$tmp/forge"
git remote add github "$tmp/hub"
git remote add origin "$tmp/forge"
git push -q github master
git push -q github --tags
export RELEASE_REMOTE=github
r=scripts/release/release.sh
at() { git --git-dir="$1" rev-parse -q --verify "$2^{commit}" || echo none; }
same() { # name got want
	[ "$2" = "$3" ] || { echo "$1: got $2, want $3" >&2; fail=1; }
}

git branch ui-fixes
git checkout -q ui-fixes
GIT_COMMITTER_DATE="2099-01-01T00:00:00Z" commit ui
git checkout -q master
expect "forgotten branch" "ui-fixes (2099-01-01)" $r --check v0.3.0-rc.1
expect "merged branch" "  v0.2-things" $r --check v0.3.0-rc.1
expect "no answer" "nothing was tagged" $r v0.3.0-rc.1
same "nothing tagged" "$(at .git v0.3.0-rc.1)" none
echo x >>code.go
expect "dirty" "uncommitted changes" $r --yes v0.3.0-rc.1
git checkout -q code.go
git checkout -q ui-fixes
expect "other branch" "not on master" $r --yes v0.3.0-rc.1
git checkout -q master

# A refused push leaves neither the tag nor master behind.
# shellcheck disable=SC2016 # $1 is for the hook
printf '#!/bin/sh\ncase $1 in refs/tags/*) exit 1 ;; esac\n' >"$tmp/hub/hooks/update"
chmod +x "$tmp/hub/hooks/update"
commit more
before=$(at "$tmp/hub" master)
expect "refused push" "nothing was released" $r --yes v0.3.0-rc.1
same "master after a refused push" "$(at "$tmp/hub" master)" "$before"
same "tag after a refused push" "$(at .git v0.3.0-rc.1)" none
rm "$tmp/hub/hooks/update"

expect "released" "v0.3.0-rc.1 is pushed" $r --yes v0.3.0-rc.1
head=$(git rev-parse HEAD)
for d in hub forge; do
	same "$d master" "$(at "$tmp/$d" master)" "$head"
	same "$d tag" "$(at "$tmp/$d" v0.3.0-rc.1)" "$head"
done

# In CI: a clone of GitHub on the tag.
git clone -q "$tmp/hub" "$tmp/ci"
cd "$tmp/ci"
git checkout -q v0.3.0-rc.1
check "ci" "v0.3.0-rc.1 may go on" --ci v0.3.0-rc.1
git checkout -q -b side
commit side
tag v0.3.0-rc.2
check "ci, not on master" "master does not hold this commit" --ci v0.3.0-rc.2

# Behind GitHub.
git --git-dir="$tmp/hub" update-ref refs/heads/master "$(git rev-parse side~1)"
git push -q origin side:master
cd "$tmp/repo"
expect "behind" "github/master has commits that master lacks" $r --yes v0.3.0-rc.2

[ $fail -eq 0 ] && echo "check.sh, release.sh: ok"
exit $fail
