# 0012 — M1 CLI choices

2026-11-23 · M1 · Spec sections 4, 10, 11

## Decision

- **Unknown notebook.** A `collection` value that names no notebook is a
  validation error (exit code 5) with a hint to run `life collections new`. The
  default notebook (`defaults.notebook`, normally `inbox`) is created on first
  use, with its own outbox row.
- **`show --render`** uses a small goldmark-based ANSI renderer in `cmd/life`
  (headings, emphasis, lists, quotes, code, links) instead of glamour.
- **Dependencies added.** `go.yaml.in/yaml/v3` (the maintained continuation of
  the archived `gopkg.in/yaml.v3`), `github.com/yuin/goldmark`,
  `golang.org/x/term` (terminal detection), `golang.org/x/text` (accent removal
  in file-name slugs).
- **Property tests** use `pgregory.net/rapid`.
- **`life config`** offers `get`, `path` and `edit` (validated on save). `set` is
  postponed: go-toml v2 cannot rewrite a file without dropping its comments.
- **Lists in frontmatter** use flow style (`[a, b]`) when the whole line fits in
  80 characters, block style otherwise.
- **Body.** The stored body has no trailing newline; the renderer adds exactly
  one. Line endings are normalised to LF on parse.
- **Piped input.** `life <type> new` reads the body from stdin only when stdin
  is a pipe or a file. A terminal, or `/dev/null` (cron), opens the editor.
- **Strings with control characters** (newlines, tabs) in frontmatter are always
  written double-quoted with escapes: the YAML encoder's block styles cannot
  represent every such string (found by the round-trip property test).
- **`list --archived`** lists only archived items; `--all` lists both.
  **`show --raw`** prints only the body.
- **Search filters** add `is:pinned` and `after:`; `before:`/`after:` compare the
  creation date; `tag:dev` also matches `dev/go`; archived items are hidden
  unless `is:archived`.
- **Convert never loses a field:** a value the new type cannot take goes to extra
  as `<field>`, or `<oldtype>_<field>` when the new type has a field of that
  name; converting back looks for `<newtype>_<field>` first. Values equal to the
  old type's default are dropped. A memo without a title gets its first line, or
  "Untitled".
- **Promote** copies the idea's title, tags and notebook to the new project,
  links both ways and sets `promoted_to`; the idea's status is left as it is.
- **Notebook slugs** can be reused after `rm`: creating a notebook whose slug
  belongs to a deleted one revives that tombstone row (same ID).
- **`--git` export** makes no commit when only `exported_at` changed.
