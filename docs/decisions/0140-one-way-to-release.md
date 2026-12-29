# 0140 — One way to release

2026-12-27 · after v0.11.0-rc.2 · Spec section 2 (build and release) · extends decisions 0050 and 0069

## Context

Decision 0069 wrote the release steps down, but nothing held a release to them:

- v0.10.0 stopped at rc.4 and was never released; its work ships in v0.11.0.
- v0.11 stayed on one computer, unpushed, while devices already ran it.
- A second branch, `ui-fixes`, was nearly left out of v0.11.
- Five decisions on two branches took the same numbers.
- The first v0.11.0-rc.1 tag was put on the old `master`, after a merge that had
  failed. The build was cancelled by hand and the tag deleted, so v0.11 starts
  at rc.2.
- The tag had to be pushed before `master`, or the edge build took the old name.
- Forgejo's `master` lagged behind GitHub's.

## Decision

**One command tags a version**, `scripts/release/release.sh vX.Y.Z[-rc.N]`, on
`master`. It checks, asks, and pushes the tag and `master` in one atomic push, so
there is no order to remember and no half-done release; the other remotes follow.

**The rules are a script**, `scripts/release/check.sh`, that `release.sh` runs
before tagging and `release.yml` before building. The list is in
docs/development.md, "Releases". Those that are new:

- Pre-releases are `rc.N` only, counted from 1.
- A version cannot be tagged while a branch named `vX.Y-…` is not merged.
- A `vX.Y.0` is its last pre-release: only Markdown files, `docs/` and `website/`
  may differ. All releases since v0.6.0 were made that way.
- A version is released, or the section of the version that ships it says so.
- The changelog heading says `(unreleased)` until the release and has its date
  after; the website reads the same words.
- A published tag is never moved or reused.

**A branch is merged once, then deleted.** Later work takes a new branch.
`release.sh` lists the merged ones; it deletes nothing.

**Decision numbers are unique**, checked by CI.

## Consequences

- A fix release (`vX.Y.1`) is tagged on `master`, before the next version's work
  is merged. There are no maintenance branches: one person uses and releases the
  suite, and every device moves to the newest version.
- A branch with another name is not refused, only listed when it is newer than the
  last release: it may well be meant for later.
- Installing stays by hand, the server first.
