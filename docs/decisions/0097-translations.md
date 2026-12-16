# 0097 — Translations, French first

2026-12-16 · v0.8.0 (desktop and writing), phase H · Spec section 12

## Context

The apps were written in English only. The user asked for the next phase to
"add French to start, make it easy to translate for a futur language"
(2026-12-16). Three choices were theirs:

- **Language:** the system's, with an override, kept per device.
- **Scope:** the apps only: the desktop and Android apps, with their
  notifications, tray and error messages. `life` and `lifed` stay in
  English, because scripts read their output.
- **Format:** JSON files with keys, a tool for translators, and a check
  that lists what a language still lacks.

## Decision

- **One catalogue per language: `app/locales/<code>.json`.**
  - `en.json` is the source. Each other language has the same keys.
  - A key names a text by where it shows: `settings.appearance.language`,
    `tasks.status.needs_action`.
  - A value is the text, with `{name}` placeholders. A text that counts
    something is an object of CLDR plural forms (`zero`, `one`, `two`,
    `few`, `many`, `other`, with `other` required); the `n` value picks the
    form: `{"one": "{n} task", "other": "{n} tasks"}`.
  - Files are sorted by key with an indent of 2, so a diff shows only what
    changed.
- **The Go services and the frontend read the same files.**
  - Go: package `app/locales` embeds them. `locales.T(lang, key, name,
    value, …)` gives a text, with plural forms from `golang.org/x/text`.
    The services use `App.t` and `App.fail`. The desktop shell uses `T` for
    the tray, window titles and the notifications' buttons.
  - Frontend: `src/lib/i18n.svelte.ts` imports the JSON. `t('key', {name:
    value})` gives a text, typed against the keys of `en.json`, so a wrong
    key fails `svelte-check`. Plurals come from `Intl.PluralRules`, and
    number values are written the language's way (12,480 or 12 480).
  - `tx(key)` is for keys the code builds (`status.${s}`). A comment
    `// i18n: status.*` next to it tells the tests the prefix is used.
  - A key a language lacks shows in English.
- **Errors.**
  - The services' errors that reach the user are translated:
    `App.fail(err, key, …)` returns a `userError` with the translated text,
    which still wraps the sentinel (`errors.Is` works).
  - Errors that come from `core/` stay in English: the CLI shares them, and
    they are details rather than sentences.
  - So do the bug report that About → *Copy details* builds and the app's
    log.
- **Text with markup.** A text holding a link or `<code>` takes the markup
  as a placeholder value (`{cmd}`, `{link}`) and is shown with `{@html}`.
  Values from data go through `esc()` first. The translator moves the
  placeholder; the markup stays in the code.
- **Dates and numbers.** Dates come from `Intl` in the language's locale
  (`locale()`: the web view's own tag when it speaks the apps' language,
  `fr-BE`, else the language). A heading that starts with a date is
  capitalised with `upperFirst`, since French writes "mercredi"
  lowercase. File sizes take their units from the catalogue (`1.5 KB`,
  `1,5 Ko`). Notifications, written by Go, build their day words from
  `date.*` keys.
- **Which language.**
  - Settings → Appearance → *Language*: *System (…)* or a language, in its
    own name. The choice is saved as `language` in `desktop.json` (on the
    phone, the same file in the app's state folder), so each device keeps
    its own. It applies at once; the tray menu follows at the next start.
  - The system's language is the first one the apps speak among `LC_ALL`,
    `LC_MESSAGES` or `LANG`, then the web view's languages. The
    environment comes first because on Linux WebKitGTK reports `en-US`
    when the locale named in `LANG` is not installed. Android, Windows and
    macOS have no such variable for apps, so the web view's languages
    decide there.
  - The frontend sends the web view's languages to Go at start
    (`SetSystemLanguages`). That way the Android notifications, written
    while no page runs, are in the same language.
  - English when the apps speak none of them.
  - The frontend keeps the last language in `localStorage`, so the first
    paint is already in it.
- **Android's own texts.** The notification channel's name and description
  are Android resources (`res/values/strings.xml`, `res/values-fr/`). The
  notifications' buttons are sent from Go with the reminder (`labels`), and
  `Reminders.java` falls back to English.
- **Tests (`app/locales`).**
  - Every language has the keys of English, plural forms where English
    has them (always with `other`), and the same placeholders. Which forms
    a language needs beyond `other` is left to its translator.
  - Every key in `en.json` is used in the code, and every key the code
    uses exists. The test reads `t('…')`, `tx('…')`, `T("…")`, `fail(…)`
    and the `// i18n:` comments.
  - The files are in their sorted form.
- **A tool for translators:** `go run ./app/locales/i18n`.
  - `new <code> <name>` copies English into a new file.
  - `missing <code>` lists the keys a language lacks, then those still the
    same as English.
  - `fmt` sorts and indents the files.
  - `docs/translating.md` is the guide.
- **French.**
  - All of `fr.json` is translated: about 1,450 texts.
  - The terms: *associer* (pair), *synchronisation*, *élément* (item),
    *carnet* (notebook), *étiquette* (tag), *tableau blanc* (whiteboard),
    *visionneuse* (viewer).
  - Typographic apostrophes (’), and « » around names.

## Consequences

- A new language is a JSON file, one import line in `i18n.svelte.ts`, and
  for Android an optional `res/values-<code>/strings.xml`. No code changes.
- A new text in the code needs its key in `en.json` (or `svelte-check` and
  the tests fail) and in every other language (or the test fails). A text
  not yet translated can be copied from English; `missing` lists it.
- `life` and `lifed` remain English-only.
- Item types, statuses and the like are translated for display. Their
  stored values (`note`, `needs-action`) do not change.
