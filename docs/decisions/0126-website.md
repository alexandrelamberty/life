# 0126 — A website, and pictures drawn from the app

2026-12-19 · v0.10.0 · Builds on 0050, 0125

## Context

Life Suite was presented only by its README: text, a banner and, since
0125, screenshots. The docs were Markdown files on GitHub, without search
or a page to start from. Nothing showed the phone app or how the parts fit
together, and the screenshots had to be retaken by hand after each change
to the screens.

## Decision

- **Screenshots by script.** `scripts/screenshots/run.sh` builds `life`,
  `lifed` and the app from a copy of the checkout (a second time with the
  phone layout forced on, the frontend Android shows), seeds a throwaway
  profile with invented data dated around today, pairs it with a scratch
  `lifed` on loopback that reads four public blogs, and shoots the screens
  on a virtual screen, in a private D-Bus session with its own keyring.
  It never touches a real database, app or keyring. Light and dark,
  desktop at 2× and phone at 3×, into `docs/screenshots`.
- **Pictures drawn, not edited.** `docs/brand/compose.py` draws the
  README's banner (the desktop app with a generic phone in front), the
  same without text, an ecosystem diagram and a sync diagram, light and
  dark, from the screenshots; the social preview is the light banner.
  Every arrow of the diagrams follows the spec (sections 3, 8 and 9).
  `docs/brand/README.md` is the style guide they follow.
- **A website on GitHub Pages**, `website/`, built with Astro Starlight
  (Astro 5 and Starlight 0.37: they run on Node 20, which the desktop app
  already needs; Astro 6 needs Node 22). A landing page (the hero, four
  reasons, the screens in tabs, the phone, the diagrams, install tabs) and
  the user and development docs with search, light and dark themes. The
  spec and the decisions stay on GitHub, linked from the sidebar. Every
  page sits in a centred frame (the whole window up to 96rem, then a 2rem
  margin each side, up to 150rem; two lines from the top bar down, a
  dotted background outside; on docs pages "On this page" keeps the
  sidebar's width and the text takes the rest, up to 72rem), the header's items included; the landing
  page has a hero of its own and bands that run across the frame. Text in
  Inter, code in JetBrains Mono, both self-hosted (fontsource).
- **The docs keep one copy.** `website/scripts/sync-docs.mjs` copies
  `docs/*.md` and `CHANGELOG.md` into the site at each build, turns each
  page's title into front matter, and points links at the site or, for
  files it does not publish, at GitHub.
- `.github/workflows/pages.yml` publishes the site on each push to
  `master` that changes `website/`, `docs/` or `CHANGELOG.md`; the edge
  build skips website-only pushes. Pages has to be switched to "GitHub
  Actions" once in the repository's settings. The site is served at
  `life.alexandrelamberty.com` (custom domain set in Settings → Pages, a
  DNS-only CNAME to `alexandrelamberty.github.io` at Cloudflare), so it
  builds with no base path; `alexandrelamberty.github.io/life/` redirects
  there.

## Consequences

- After a change to the screens, `scripts/screenshots/run.sh` retakes
  every picture; its clicks follow the menu and the screens' layout, so a
  moved menu item means a new coordinate in it.
- The README describes the site only once it is published.
