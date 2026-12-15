# 0084 — Import Markdown as any item type

2026-12-15 · v0.7.0 (capture and attachments), phase B · Spec section 10

## Context

`life import --markdown` (decision 0041) and Settings → Import bring a
folder of Markdown files in as notes. A folder of project write-ups, saved
articles or loose ideas then has to be retyped by hand. The user's choice
(2026-12-15): choose the type at import; the folders become the category on
notes, projects and articles, and tags on memos and ideas, which have no
category (decision 0080).

## Decision

- `mdimport.Options.Type` (`""` = note) and `Report.Type`; the CLI takes
  `life import --markdown <dir> --type memo|note|project|idea|article`
  (default `note`), the app has an "Import as" picker in Settings → Import,
  and `ImportService.Preview`/`Import` take the type. An unknown type is a
  usage error (exit code 2) in the CLI and an error in the app.
- Reading the folder is the same for every type: title, tags, dates,
  attachments, links between the files, `imported_from`, the folder
  category with its merged spellings.
- **Fields of the type.** A frontmatter key named as a field of the type
  fills it: a project's `status`, `start`, `due`, `area`; an article's
  `url`, `author`, `site`, `published`, `read_status`, `rating`; an idea's
  `status`; a memo's `due`. A value the field refuses (`status: someday` on
  a project) stays an extra key, and the file's line in the report says
  so. Fields the type does not have stay extra keys, as before.
- **Category.** Notes, projects and articles get the category. Memos and
  ideas get it as one tag: each level lower-cased, spaces as `-`, levels
  joined with `/` (`Home / Garden` → `home/garden`). The report's category
  column and counts are empty for them.
- **Source.** A note's `source` field; an extra key on the other types.
- **Memos.** A memo has no title: its first line is the title
  (section 5), so the title found goes on the first line of the body.
- The import goes into a notebook as before (items of every type live in
  notebooks).

## Consequences

The same folder can be imported once only, whatever the type: `imported_from`
does not record the type, so importing it again as another type adds
nothing. To change the type, delete the items first (or import a copy of the
folder elsewhere).
