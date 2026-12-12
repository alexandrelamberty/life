# 0051 — The site's name, slogan and license live in the Hugo config

2026-12-12 · after decision 0050 · Spec section 10 · reverses part of decision 0042

## Context

Decision 0042 moved the site's name, slogan and license into `site.toml`,
edited in Settings → Website, and passed them to Hugo as `title`,
`params.description` and `params.license` in the generated config. That ties
Life to one theme's conventions: other themes name these settings differently
(`params.name`, `params.subtitle`, `copyright`, …) or not at all, and a key
set in the user's Hugo config silently won, which the app had to detect and
warn about. Life should stay theme-agnostic (v0.2.0 roadmap).

## Decision

- The name, slogan and license are ordinary Hugo settings in the user's Hugo
  config (`hugo.toml`, or the shared `config.yaml` of a site per section),
  where the user sets whatever keys the theme reads. The generated
  `.life-site/hugo.yaml` holds only what Life computes: the menu and
  `params.build`.
- `life site init --title --description --license` and the app's "Create
  site" write `title`, `params.description` and `params.license` into the Hugo
  config they create (the title defaults to "My site"; an existing Hugo site
  gets only the values given, where it does not set them).
- A `site.toml` of before keeps working: the next build or preview
  (`site.Targets`) moves its `title`, `description` and `license` into the
  Hugo config, then removes them from `site.toml`, and reports it (`life site
  build` on stderr, the app under the build). A key the Hugo config sets
  already keeps its value (it was the one in use); the old head comment Life
  wrote in a shared `config.yaml` is updated. The move adds lines to the file
  (top-level keys after the existing ones, the two params at the end of a
  `params` block, or a new block), so the rest of the file and its comments
  stay; the result is parsed and checked before it is written. A config it
  cannot add to (unparsable, `params` as an inline table or dotted keys)
  stops the build with a message, and `site.toml` keeps the values.
- Settings → Website loses its *Name, slogan and license* panel and the
  overrides warning; the Hugo config editor says where the three keys go.

## Consequences

- Life writes into the user's Hugo config in two cases only: the `theme`
  line (`life site theme`) and this one-time move.
- `site.toml` still reads the three keys, for the move; they are never
  written again.
