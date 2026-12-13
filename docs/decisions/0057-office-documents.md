# 0057 — ODS sheets and DOCX/ODT documents

2026-12-13 · v0.3.0 (editor and preview), phase D · Spec sections 12, 13 · extends decisions 0037, 0042

## Context

Decision 0037 showed CSV and XLSX sheets and left ODS, DOCX and ODT as
links: to read a report or a LibreOffice budget attached to a note, you
opened another program. Life reads files offline, the same on every
client, and must not run what a file holds.

## Decision

### ODS: one more sheet format

`core/sheet` reads ODS by hand (content.xml, streamed): each cell's text as
the file shows it (formulas as last computed, as for XLSX), paragraphs
joined by newlines, `text:s`, tabs and line breaks kept, comments left out.
Runs of repeated rows and cells, which LibreOffice writes for the empty
rest of a sheet, are expanded only up to the limits (500 rows, 50
columns), and trailing empty ones are dropped. ODS is a `sheet` like CSV
and XLSX: the same viewer, tabs, arguments and website table.

### DOCX and ODT: a new viewer, `doc`

`core/office` reads Word's `word/document.xml` (with its relationships,
styles and numbering) and Writer's `content.xml` (with its automatic and
named styles) into simple HTML:

- headings (Word: by the style's built-in name, `heading N` or `Title`, or
  its outline level, so a localised style ID such as `Titre1` works;
  Writer: `text:h` and its outline level), paragraphs, line breaks;
- bold, italic, underline, strike-through, super- and subscript, from run
  properties or text styles (with their parents);
- links to http, https and mailto addresses; internal anchors are text;
- lists, bulleted or numbered as the numbering or list style says, nested
  by level;
- tables, with column spans;
- pictures as `data:` URLs: PNG, JPEG, GIF, WebP and BMP, at most 4 MB each
  and 12 MB in all; Word's EMF and WMF drawings and anything past the
  limits show "(an image is left out)".

Left out: layout, fonts, colours, page breaks, headers, footers, footnotes,
comments, tracked deletions (insertions are kept), fields' codes. The HTML
is cut at 4 MB (`cut`), and the word count comes with it.

The HTML goes through `render.SanitizeDocument`: the policy of bodies plus
images from `data:` URLs (since decision 0058, part of the body policy). A link the document
holds to `javascript:` or another scheme is dropped there.

- **The app**: `{{< doc <id> >}}` (or `attachment`, by type) shows the
  document in the usual frame with its word count; `ItemService.Document`
  reads it, downloading the file first when needed. `height` and `caption`
  apply. `items.Reference` now writes a shortcode for these files.
- **The website**: the build reads the document when it builds, as it does
  sheets, and writes the sanitised HTML into a JSON file in the page
  bundle (a `.html` file there would be a page of its own to Hugo); the
  `doc` shortcode shows it in a scroll box.

### XLS (added the same day)

Excel 97–2003 workbooks are sheets too. `core/sheet` reads them by hand:
`cfb.go` reads the compound file (its allocation tables, directory and
mini stream, every index checked, a loop in a chain ends it) and `xls.go`
the `Workbook` stream's BIFF8 records: sheets, shared strings (also when
split across CONTINUE records), number formats, XFs, the 1904 date mode,
and the cells (strings, numbers, RK and MULRK numbers, booleans, errors,
and formulas' saved results). The cells go, with their number formats,
into an in-memory excelize workbook, so numbers, dates and times are
formatted exactly as for XLSX. Excel 95 and older files (a `Book` stream,
BIFF5) are refused with a message. `.xls` attaches as
`application/vnd.ms-excel`, and `sheet.MediaType` reads a sheet attached
earlier with a generic type by its extension (also for CSV, XLSX, ODS).

Two libraries were tried first: `shakinm/xlsReader` is GPL-3.0, which
would put the MIT suite under the GPL; `extrame/xls` (Apache-2.0, last
changed 2020) shows format codes in place of values and misreads numbers
(231848476.76 as `0.42_ `), with no way to get the raw values. Reading by
hand is about 500 lines and no dependency. The library's sample files,
with the XLSX each was saved as, are the tests: an XLS reads as its twin
(one cell's format differs between the two files and is noted), and
damaged copies read or fail without a crash.

Old Word `.doc` files stay links.

## Why

Reading the XML in Go keeps it offline, pure Go and the same on every
client and the website, as for sheets; the libraries that convert office
files fully are large, or not Go. A reading view is what a note needs: the
Open button is there for the real layout. Pictures as `data:` URLs keep the
document one sanitised string, with no URL that could reach anything.

## Consequences

- The bounds on unpacked parts (64 MB of XML) and on images keep a crafted
  file from exhausting memory.
- Documents from Word and LibreOffice use far more of their formats than
  the tests cover; what is not understood is left out, not shown wrongly.
