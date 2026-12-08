# 0041 — A category for notes, and importing a folder of Markdown notes

2026-12-08 · UI work on the desktop app, after decision 0040 · Spec sections 5, 10, 11, 12

## Context

The user's notes live in a git repository of Markdown files (`~/notes`, a Hugo
site): about 230 files, nearly all `README.md` in one folder per topic, most
with YAML frontmatter (`title`, `description`, `category`, `tags`, `author`,
dates). A sixth of that frontmatter is not valid YAML (multi-line values without
`|`, unindented continuation lines). Images sit next to the notes in `.readme/`
folders, PDFs in sub-folders, and some notes link to each other with relative
paths. The categories are a topic tree with uneven spelling (`Software`,
`software`, `Softwares`).

Life had no field for a topic; tags are flat and the folder tree had no place.
The only import read Life's own export format.

## Decision

**A `category` field on notes.**

- `NoteMeta` gains `category`, a string of levels joined by ` / `
  (`Software Engineering / Tools`). On input any `/` separates levels; spaces
  are collapsed and empty levels dropped (`model.NormalizeCategory`). At most
  200 bytes, no control characters. Only notes have it: memos, ideas, projects
  and articles have their own ways to group.
- It is a meta field like `source`, so frontmatter, `set category=…`, the
  merge and the properties panel handle it with no special code.
- Filtering by a category includes its lower levels, case ignored
  (`ItemFilter.Category`; `life note list --category`, the Notes list's
  category filter). `life note categories` and `ItemService.Categories` list the
  categories in use with their counts.

**`core/mdimport` imports a folder of Markdown files as notes.**

- Every `.md` file is a note; `.git`, `.github`, `.obsidian` and
  `node_modules` are skipped. All go to one notebook (default `notes`, created
  when missing).
- Frontmatter: `title`, `category` (or `categories`), `tags`, `source` (a URL;
  anything else is kept as `source_text`), `created`/`date`,
  `updated`/`lastmod`. Frontmatter that is not valid YAML is read leniently
  (`key: value` lines, continuation lines folded) and reported. Any other key
  (`description`, `author`, …) is kept as an extra key. Keys Life sets itself
  (`id`, `type`, `links`, …) are left out, with a note in the report.
- The title is the frontmatter's, else the first `# heading`, else the file or
  folder name; a first heading that repeats the title is removed from the body.
- **The folders give the category**, and win over the frontmatter: in the
  user's notes the folder tree is the correct one, while the frontmatter
  categories had drifted (one folder held twelve). The folders count without
  the top folder every note shares; a `README.md` or `index.md` stands for its
  folder, so that folder is not part of it
  (`inbox/web-services/firebase/README.md` → `Web Services`,
  `inbox/web-services/firebase/setup.md` → `Web Services / Firebase`). Folder
  names are humanised (`home-and-garden` → `Home and Garden`). A frontmatter
  category that differs is kept as the extra key `frontmatter_category`; a
  note with no folder of its own keeps its frontmatter category. Spellings that
  differ only in case or a plural `s` become the most-used one, and the report
  lists them.
- Times: the frontmatter's (a date without a time is midnight in the device's
  zone, a time with an offset keeps it), else the file's first and last commit when the
  folder is in a git repository (also found when the files moved to a new
  folder without a commit), else the file's modification time.
- Files: a file a note links to becomes its attachment (also in a dot folder,
  never a `.html` copy), and the link points at it (`attachment:<id>`). A file
  no note links to goes to the nearest folder's note, `README.md` first, with a
  shortcode at the end of the body.
- Links between notes (`../vim/README.md`) become wikilinks, `[[id|label]]`
  when the label is not the title. Links inside code blocks stay.
- Each note records its path in the extra key `imported_from`. A file imported
  before is skipped, so importing the folder again adds only new files; nothing
  is updated or overwritten.
- A new note's ID carries its creation time, one millisecond later when
  another note has the same time. IDs then sort as the notes were written, and
  the short refs tables show (the ID's time part) differ; IDs made in one
  millisecond would all show the same ref.
- Each note is written in its own transaction with its outbox row and its
  attachments; a note that fails is reported and the others go on.

**Where it runs.**

- `life import --markdown <dir> [--notebook n] [--dry-run]` prints a table of
  the notes (action, path, title, category, detail) and a summary; exit code 1
  if a note failed.
- Settings → Import, on the desktop only (`Platform.import_folder`): a folder
  (typed, `~` allowed, or `UIService.ChooseFolder`), a notebook, Preview (the
  dry run: counts, categories, merged spellings, notes to look at) and Import,
  with progress events (`import:progress`) and a summary that links to the
  notebook. `ImportService.Preview` and `Import`.
- The phone has no import: its files are not where the notes are.

## Consequences

- **Every client and the server need this build before a note has a category.**
  An older build refuses meta with an unknown key (`DecodeMeta`), so it cannot
  read such a note and `lifed` rejects its sync. Update `lifed`, the desktop,
  the phone and the CLI, then import. Notes pushed to an older server before
  that are rejected and kept; `life sync retry` sends them again once the
  server is updated (a rejected change is otherwise sent again only when the
  object changes).
- The desktop's text fields with suggestions (category, notebook, time zone)
  use `SuggestInput`: WebKitGTK shows no list for `<datalist>`.
- Markdown export is unchanged: notes export as Life Markdown with
  `category` in their frontmatter.
