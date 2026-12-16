# 0094 — Spell checking in the desktop app's editor

2026-12-16 · v0.8.0 (desktop and writing), phase E · Spec sections 3, 12 · builds on 0090

## Context

The user chose spell checking with open-source dictionaries that works the
same everywhere: a JavaScript engine with LibreOffice/Hunspell
dictionaries, not WebKitGTK's checker (2026-12-16). The spike (decision
0090) chose Hunspell compiled to WebAssembly (`hunspell-wasm` 0.3.0), run in
a Web Worker. nspell was too slow and too large for French.

## Decision

- **Where.** The desktop app's CodeMirror editor checks the item's body.
  The frontmatter editor is not checked. The Android app uses a plain
  `textarea`, where the phone's keyboard checks spelling. Settings →
  Spelling is hidden there.
- **The engine.** One Web Worker for the app runs Hunspell with one
  instance per loaded dictionary. A dictionary loads the first time an
  editor needs it, in about 0.5 s. The checker remembers each word's
  answer, so checking again takes a few milliseconds.
- **What is checked.**
  - Only the visible part of the text, plus the start and end of its
    lines. The check runs 350 ms after a change or a scroll.
  - Left out (`lib/spell/words.ts`, table-tested):
    - frontmatter, fenced and inline code, math;
    - wikilinks, shortcodes, link targets and reference definitions;
    - HTML tags, URLs, e-mail addresses, `#tags`;
    - words with digits or `_`, acronyms (`NASA`), camelCase (`iPhone`),
      and names stuck to a dot (`main.go`).
  - The word being typed is not underlined until the cursor leaves it.
  - Apostrophes stay inside a word (`don't`, `l'été`): Hunspell knows
    these.
- **Underline and menu.** An unknown word gets a red wavy underline. A
  right-click on it shows up to eight suggestions and *Add “word” to your
  words*, in the app's context menu.
- **Dictionaries.** The app's Go side (`SpellService`) finds them and
  hands them to the frontend in UTF-8. It converts the `.aff`'s `SET`
  encoding (ISO 8859-x, KOI8-R, Microsoft cp1251…) and writes `SET UTF-8`.
  The sources, in the order they win for one name:
  1. yours: `<config dir>/dictionaries/<name>.aff` and `.dic`. Settings →
     Spelling → *Add a dictionary…* copies a picked pair there. Files put
     there by hand count too.
  2. the system's: `/usr/share/hunspell`, `/usr/share/myspell` and
     `/usr/share/myspell/dicts` (Linux).
  3. bundled: English, SCOWL `en_US` from the `dictionary-en` package,
     gzipped in the Go binary (190 KB).
- **Language.**
  - `[app.spell]` in `config.toml` has `enabled` (default `true`) and
    `language` (default `en`).
  - An item's `lang:` frontmatter field wins. It is an ordinary extra key,
    kept and synced like any other.
  - A language picks its dictionary in this order:
    - the same name (`en_GB`; `-` and `_` count as the same);
    - else the language's main country (`fr` → `fr_FR`, `de` → `de_DE`,
      `en` → `en_US`);
    - else the first dictionary of that language.
  - No dictionary: nothing is underlined.
- **Your words** live in `<config dir>/words.txt`, one per line, with `#`
  comments. They are right in every dictionary. The app rewrites the file
  sorted when it adds or removes a word, so comments are not kept.
  Settings → Spelling lists them, adds and removes. The file is per
  device, as `config.toml` is.
- **Licences.**
  - `hunspell-wasm` is MPL 1.1 / LGPL 2 / GPL 2; the app takes it under
    MPL 1.1, unmodified. Its source is the npm package's.
  - SCOWL is under MIT- and BSD-style licences. Its text is embedded in
    the app and shown under Settings → About → Included.
- **Build.** hunspell-wasm imports `fs/promises` and `module` on its Node
  path only. A Vite plugin replaces them with empty modules for that
  package, so the build has no warnings.

## Consequences

- The app grows by about 0.8 MB (the wasm), 56 KB (the worker) and 190 KB
  (the English dictionary).
- More languages need their Hunspell files. LibreOffice's are free; an
  `.oxt` extension is a zip that holds them.
- Your words do not sync. A synced word list is *later*.
- Word completion from the dictionary is phase F (decision 0095).
