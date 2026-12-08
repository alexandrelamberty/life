# 0042 — A Hugo website from published items

2026-12-08 · after decision 0041 · Spec sections 5, 10, 11

## Context

The user wants to publish some memos, notes and ideas as a website, with a
Hugo theme of their choice (from git, an archive or a folder). Only items the
user chooses should go on the site, chosen with one action per item (a button
in the apps later). The first step is a site that builds and works locally.

## Decision

### The mark: the extra key `publish: true`

An item is on the site when its frontmatter has `publish: true`. It is an
`extra` key, not a new common field: extra keys already sync, merge key by key
(section 9) and survive every client, so no schema, sync or merge change is
needed, and an older build keeps the mark untouched. `life <type> publish|unpublish
<ref>` sets and removes it (unpublishing removes the key); `set publish=true`
and the editor work too. The apps' button will do the same.

### A site is a folder; sections group by type

`life site init <dir>` writes `site.toml` (Life's settings for the site) and,
unless the folder already is a Hugo site, `hugo.toml` plus Hugo's folders.
`hugo.toml` is the user's: Life only writes its `theme =` line.

`site.toml` lists sections; each publishes at `/<name>/` the marked items of
its `types` and its `notebooks`. An empty list does not filter, and a section
sets at least one of the two. An item goes to the first section it matches, so
a narrow section (`types = ["article"]`, `notebooks = ["garden"]`) placed
before a broad one takes its items first. A marked item no section takes is
reported by every build and not published. Archived items are left out unless
the section has `include_archived = true`.

A new site gets one section per type, `/memos/`, `/notes/`, `/ideas/`,
`/projects/`, `/articles/`, whatever notebook the items are in: the user
chooses what to publish item by item, and groups the site by what the items
are. A section with no published item gets no section page and no folder, so
publishing two notes, two projects and ten articles gives a site with exactly
those three sections. `life site init --notebook <slug>` (or ticking notebooks
in the app) makes a section per notebook instead.

A first version chose sections by notebook only, one section per notebook; it
changed the same day to types first, at the user's request. Its `site.toml`
files still work unchanged.

### Pages are page bundles; the generator owns only what it wrote

`life site build` writes each item as `content/<section>/<slug>/index.md` with
the attachments its body uses next to it, so every link is relative and the site
works under any `baseURL`. The slug is the title's (`doc.Slug`), or the extra
key `slug`; a clash in a section adds the ID's last six characters.

Frontmatter is Hugo's: `title`, `date` (created), `lastmod` (updated), `weight:
1` for pinned items, `tags`, `categories` (a note's category), and `params`
with `life_id`, `life_type` and the type's fields.

The body is rewritten line by line, code blocks and code spans excepted:

- `[[id]]` to a published item becomes a relative link to its page, titled
  with the target's title or the link's label. A link to anything else becomes
  its label, or nothing: an unpublished item's title never reaches the site.
- `attachment:<id>` in links and images points at the copied file. Only
  attachments a published body refers to are copied.
- A Life shortcode (decision 0037) becomes `{{< life-embed kind=… src=… >}}`
  with named arguments only, because Hugo refuses to mix positional and named
  ones. The generator writes `layouts/shortcodes/life-embed.html`: image, audio,
  video and PDF are shown; sheet, text and model are download links for now.
  Width and height pass only as plain CSS lengths.
- Any other `{{< … >}}` or `{{% … %}}`, in code too, is escaped
  (`{{</* … */>}}`) so Hugo prints it instead of failing the build.
- An attachment whose extension Hugo reads as content inside a bundle (`.md`,
  `.html`, …) gets `.txt` added, or Hugo would not publish the file.

`.life-site/generated.json` lists every file a build wrote, with its hash. The
next build removes the ones no longer published and rewrites only the changed
ones. A path that exists but is not in the list is the user's: a page that
would overwrite it stops the build before anything is written; the user's own
`_index.md` wins over the generated one.

### Themes

`life site theme <dir> <source>` installs a theme into `themes/<name>`: a git
URL is cloned (depth 1, `.git` removed); a `.zip`, `.tar.gz` or `.tgz` (path or
URL) is unpacked, refusing entries outside the folder and skipping links, with
a 512 MB limit, and a single top folder removed; a local folder is copied. The
new theme replaces the old one only once it is complete. The name comes from
the source (`…/repo/archive/v1.tar.gz` gives `repo`). Life does not support
themes that are Hugo modules only.

A theme's stated minimum Hugo version (`min_version` or `[module.hugoVersion]`
in `theme.toml`, or `[module.hugoVersion]` in its config; the highest wins) is
compared with the `hugo` found. A mismatch is a warning at install and at each
build, and a failed build ends with it as the likely cause, since hugo's own
error is a template error that hides it. Most themes on themes.gohugo.io need
Hugo 0.146 or newer; Debian 13 ships 0.131. The need for the extended edition
is not checked: recent hugo prints the same version line for every edition.

### Hugo stays an external program

`life site build` runs `hugo` (from `site.toml`'s `hugo`, else `PATH`);
`life site serve` runs `hugo server` on 127.0.0.1 after writing the content.
Embedding Hugo as a Go library would add a large dependency tree to every
client for one command. The Android app has no `hugo`, so building a site is a
desktop and CLI feature.

## Consequences

- The site is a projection, like an export (D1): nothing is read back from it.
- The app's item view has a publish toggle (a globe button, `ItemService.Publish`,
  which uses `site.SetPublished`), on the desktop and the phone; lists show a
  globe on published items.
- Settings → Website (desktop only, `SiteService`) does what `life site` does:
  the site folder is kept per device in `desktop.json` (`site_dir`), not in
  `config.toml`, because it is a path on this computer. Creating the site,
  installing a theme, editing the sections, building and previewing all call
  `core/site`. The preview is `hugo server` on 127.0.0.1, started by the app
  and stopped with it.
- Deploying elsewhere than a local folder (`--dest`, rsync, a server) is the
  user's step for now.
