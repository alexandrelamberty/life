# 0069 — Versions follow the roadmap: edge names, release steps, changelog

2026-12-13 · after v0.4.0 (views) · Spec section 2 (build and release) · extends decision 0050

## Context

Decision 0050 built the release pipeline; one pre-release was tagged,
`v0.1.0-rc.1` (2026-12-12). The roadmap then went on as v0.2.0 (website),
v0.3.0 (editor) and v0.4.0 (views), all merged into `master` with no tag.
So the versions said nothing about what a build held:

- edge builds were named after the last tag's patch + 1: the v0.4.0 work
  came out as `0.1.1-edge.146`;
- local device builds used names set by hand (`0.4.0-dev.144`);
- a release's text was GoReleaser's list of commits.

## Decision

**Tags follow the roadmap.** The work of v0.2.0–v0.4.0 is released as
v0.4.0; the earlier roadmap versions get no tags of their own (tags on old
commits would only make stale builds). The first full release is v0.4.0;
v0.1.0 is not released.

**Release steps, for each roadmap version:**

1. Work on a branch `vX.Y-name`, merge it into `master` (each push builds
   edge).
2. Write the version's section of `CHANGELOG.md`.
3. Tag `vX.Y.0-rc.1`, install it on the server, desktop, tablet and phone,
   and go through the version's checks. A fix goes into `master` and a new
   pre-release, `rc.2`.
4. Tag `vX.Y.0`.

A fix between versions is a patch release, `vX.Y.1`, with its own section.

**Edge and dev names follow the next version** (`version.sh edge|dev`):
after a release `vX.Y.Z`, `X.(Y+1).0-edge.N`; after a pre-release
`vX.Y.Z-rc.K`, `X.Y.Z-rc.K.edge.N`. Each sorts after the last tag and
before the next one, for semver, dpkg and rpm alike, so an installed edge
package is never "newer" than the release that follows it. `dev` gives the
same name with `dev` for builds made outside CI (devices, local packages).
The Android version code is unchanged (10 × the commits on `HEAD`).

**The release's text is its section of `CHANGELOG.md`**, written for users
and printed by `scripts/release/notes.sh` (a pre-release uses its release's
section unless it has its own). The release job fails when the section is
missing, so it is written before the tag. GoReleaser's commit list is no
longer used for tags; edge builds keep their short fixed text.

## Consequences

- Without a newer tag, edge would now be named `0.1.0-rc.1.edge.N`: lower
  for dpkg than the `0.1.1-edge.N` packages already installed, and
  `install.sh` (`apt-get install -y`) refuses a downgrade. So `v0.4.0-rc.1`
  is pushed before the `master` that holds this change: its edge build is
  then `0.4.0-rc.1.edge.N`, higher than both.
- The v0.1.0 checks of the roadmap (cut-over from Radicale, the restore
  drill, the week offline on the phone, the desktop checklist) move to
  v1.0.0: they check daily use, which v1 promises.

## Update 2026-12-27

The steps are now checked and run by `scripts/release/release.sh`
([decision 0140](0140-one-way-to-release.md)).
