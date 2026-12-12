# 0052 — With a site per section, "home" is the main domain's site

2026-12-12 · after decision 0051 · Spec section 10 · extends decision 0042

## Context

With `layout = "domains"` (decision 0042) every section is a Hugo site of its
own, published on its own subdomain (`notes.example.org`). `init` added a page
section `home` first for the main domain (`example.org`), but nothing kept it
there: once removed from `site.toml`, the main domain's site was no longer
built, while its folder `sections/home/` stayed. Themes such as lunar show
their home page, and its animation, only for that site (`params.content:
home`), and link their logo and breadcrumbs to the menu's `home` entry.

## Decision

- With `layout = "domains"`, the page section `home` (`site.HomeSection`) is
  always present and first. Reading `site.toml` adds it, or moves it first,
  when it is missing or elsewhere; the next build or preview saves that to
  `site.toml`, makes `sections/home/` when it does not exist (an existing one,
  with its `config.yaml` and page, is kept as it is) and says so. Saving
  `site.toml` does the same, so the app's sections cannot lose it.
- `home` may only be a page section in that layout; one that takes items is
  an error. With one site (`layout = "single"`) `home` is an ordinary name.
- It builds into `public/home/`, for the main domain; its `baseURL` (in
  `sections/home/config.yaml`) is the main domain's address, and the
  generated menu's `home` entry links to it, as before.
- The app shows it as the main domain's site: its name cannot be changed and
  it has no remove button.

## Consequences

- Sections after `home` move one preview port up when `home` is added
  (`home` takes 1313), unless they set `port`.
- Switching layouts (planned) adds `home` when going to a site per section
  and drops it when going back to one site.
