# 0133 — Sections out of the menu, the main URL, page templates

2026-12-21 · v0.11.0 · Builds on 0042, 0052, 0129 · Spec section 15

## Context

With a site per section (0052) the `home` section is the main domain's
site and always built. A theme such as lunar draws its home page itself
(an animation) and links the site's title there, so a "Home" entry in the
menu is one link too many. Lunar finds home through the menu entry
`home`, though, so dropping the entry alone would break the title link.

Pages moved into Life (0129) lost the theme template their file named
(`layout: about`): the import kept it as an extra key, which the site did
not publish, and the page fell back to the theme's default layout.

## Decision

- **`menu = false` on a section** leaves it out of the generated menu
  (`params.navigation`, `menus.main`); it is still built and published.
  Missing means in the menu, so existing `site.toml` files are unchanged.
  The app edits it as *In the site's menu* in the section dialog.
- **`params.mainURL`**: with layout domains the generated config gives the
  `home` section's address (its preview server's in a preview). Lunar links
  its title to `params.mainURL` first; other themes ignore it, and the
  user's Hugo config can set its own.
- **A page item's `layout` and `type`** extra keys go into its frontmatter
  when they name a template (letters, digits, `_`, `-`, `/` segments).
  The import no longer lists them among the keys the site drops.

## Consequences

- To hide Home: `menu = false` on `home`. The title still leads there.
- Pages imported before this change publish their `layout` at the next
  build, as the import kept the key.
