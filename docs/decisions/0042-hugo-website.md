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
- A Life shortcode (decision 0037) stays the app's shortcode, by its kind
  (`{{< attachment … >}}` and `stl` become the kind they show):
  `{{< image src=… >}}`, `audio`, `video`, `pdf`, `sheet`, `text`, `model`,
  and `file` for what no viewer shows, with named arguments only, because
  Hugo refuses to mix positional and named ones. The app's arguments carry
  over, checked (lengths, a language, a colour, a view). The generator writes
  `layouts/shortcodes/<kind>.html` and the partial they share,
  `layouts/partials/life-embed.html`; a theme styles the classes
  `life-embed` and `life-embed--<kind>`. Image, audio, video and PDF are
  shown; a sheet (CSV or XLSX) is a table, read at build time by
  `core/sheet` with the app's limits into `<file>.json` next to the file;
  text is highlighted by Hugo (Markdown rendered); a 3D model is a download
  link, as the site has no viewer. A theme may ship the same files (lunar
  does) for pages written by hand; Life's copies in the site win.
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

### Page sections, a generated menu, and a site per domain

Added the same day, for themes such as lunar, which serve each part of a site
on its own subdomain and draw their menu from `params.navigation`.

- A section has a `kind`: `items` (the default) or `page`. A page section takes
  no items; the build writes its `_index.md` once, and it is the user's from
  then on. To keep that promise for every generated file, a build no longer
  overwrites or removes a file whose bytes differ from what it recorded.
- Each build writes the menu of the sections it builds, as `params.navigation`
  and `menus.main`, to `.life-site/hugo.yaml` and passes it to hugo
  before the user's config (`--config gen,…`): Hugo merges configs left to
  right and replaces lists, so a menu the user sets wins over the generated
  one. The user's `hugo.toml` is still never rewritten for it.
- `layout = "domains"` in `site.toml` makes each section a Hugo site in
  `sections/<name>/`, run with `--source sections/<name> --config
  gen,config.yaml,sections/<name>/config.yaml --themesDir themes` into
  `public/<name>/`. One `themes/` and one shared config serve all sections;
  each section's `config.yaml` sets its `baseURL` and `params.content: <name>`.
  The menu links to each section's `baseURL` (to `http://localhost:<port>/`
  when previewing), and wikilinks between sections use it too. Separate Hugo
  sites, not Hugo's multi-host languages, because the sections are different
  sites, not translations.
- The app's Website page chooses the layout when creating a site, adds page
  sections, edits the shared and per-section Hugo configs as text (checked to
  parse before saving), and shows one preview link per section.

### Two extra keys reach the page

An item's own type fields go into the page's `params`; its extra keys do not,
since they may hold anything and the site publishes what it is given. Two
named exceptions serve themes: `description` becomes the page's description
(summary and `<meta>`), and `cover` (true, or an image file name of the
bundle) becomes `params.cover`.

### The site's name, slogan and license are Life's

`site.toml` holds `title`, `description` (the slogan) and `license`, edited in
Settings → Website, and the generated `.life-site/hugo.yaml` (formerly
`navigation.yaml`) passes them to Hugo as `title`, `params.description` and
`params.license`. They used to be the user's Hugo config, where they had to
be written once per theme convention (`title`, `params.name`, …) and were
easy to put at the wrong level; now the app is the one place to set them.
`init` no longer writes a title into `hugo.toml` or `config.yaml`. A Hugo
config that sets one of the keys still wins (merge order); the app lists
such overrides so they can be removed. `license` is a short identifier
("MIT"); the lunar theme turns it into "Released under the MIT License."

The same generated config carries `params.build` (`type` dev or release,
a build `number`, the site folder's git `commit`), so a theme can show which
build a page comes from without the user typing version labels by hand.

### A page section is a folder of files the app manages

A page section's content is the user's, but writing it should not need a
file manager: Settings → Website lists its files and edits them
(`core/site/pagefiles.go`). A page under it is a leaf bundle,
`content/<page>/index.md`, so it has a folder for its files and the
shortcodes find them by name; data files go to `data/` for the theme's
shortcodes. Paths are confined to the section's `content/` and `data/`
(no `..`, hidden names, or links out). A CSV or XLSX added to a page gets
its table as `<file>.json`, as a build writes it for an item's sheet.

### An items section has an introduction

An items section's own page (`content/<name>/_index.md`) is written once
and is the user's, like a page section's page, so its text can introduce
the list: Settings → Website edits it as the section's *Introduction*.
With a site per section the domain's home is Hugo's home page, not the
section page, so the lunar theme shows the section page's text there too.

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

## Update 2026-12-12: the name, slogan and license are Hugo's again

*The site's name, slogan and license are Life's* above is reversed by
decision 0051: they are the Hugo config's `title`, `params.description` and
`params.license` again, and the generated config no longer carries them.

## Update 2026-12-12: home is always there

With `layout = "domains"`, the page section `home` that `init` adds first is
now required: decision 0052.

## Update 2026-12-13: the layout can change

A site's layout is no longer fixed at creation: `life site layout` and the
app switch it (decision 0053), and a site per section reads the folder's
Hugo config whatever its name.

## Update 2026-12-21: website types and the globe

Website types (the article in v0.11.0) are on the site by their status and
publish date, not by the globe, and a published item with a later date is
scheduled (decision 0127). The globe stays for the own types. Sections can
take whiteboards apart from notes; building and the preview moved to the
Website area (decision 0128).

Pages you wrote can be page items since v0.11 (decision 0129): `life site
import-pages` moves the files into Life.
