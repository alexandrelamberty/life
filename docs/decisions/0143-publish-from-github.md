# 0143 — A site is published from its own GitHub repository, as images

2026-12-28 · v0.12.0 · Builds on 0042, 0052, 0053 · Spec section 10

## Context

Putting a built site online was the user's own step (decision 0042). The user
wants each website under source control in a GitHub repository of its own, and
its Docker images built there: one with the content of `public/` for a site in
one piece, one per folder of `public/` with a site per section.

## Decision

- **GitHub runs Hugo, not Life.** What a Life build writes in the site folder
  is all Hugo needs, so the workflow needs neither the database nor a Life
  account. `public/` stays out of Git.
- **`.life-site/sites.json`** lists the Hugo sites of the last build with
  their configs and output folders, and the versions of Hugo and Dart Sass
  used. The folder alone does not say which sections are built, and another
  Hugo version may break the theme.
- **`life site github`** makes the folder a Git repository and writes the
  workflow, the image (nginx on port 80, `/healthz`), and for the server a
  `compose.yaml` and a systemd timer. It creates nothing on GitHub. Life
  updates these files until the user changes them (their SHA-256 is in
  `.life-site/github.json`).
- **`life site push`** builds first, so a site that does not build is not
  pushed; refuses a `localhost` address and files over GitHub's 100 MB; and
  makes no commit when only the build's number changed.
- **Image names and tags** follow the images the user ran before: one name per
  section under the site's (`…/main`, `…/notes`), the publish's version as tag,
  from a Git tag that `push` makes, and `latest`. The registry is GitHub's or,
  with `--image`, the user's own (Forgejo). A first version named them
  `<repo>-home` on port 8080 and broke a stack written for the old ones.
- **The server pulls** every five minutes. GitHub holds no key to the server
  and needs no way in. The user chose this over a deployment by SSH.
- **A site keeps its port** in `compose.yaml` when sections come and go, as
  the reverse proxy points at it.

## Consequences

- A scheduled item needs a push on or after its day.
- An unpublished page stays in the repository's history: the docs say to make
  the repository private.
- A new section changes `compose.yaml`, which the user copies to the server.
- The images are only for `linux/amd64` and `linux/arm64`.
