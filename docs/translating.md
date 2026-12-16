# Translating Life

The desktop and Android apps speak English and French. This guide is for
anyone who wants to add a language, or to fix a translation. You need a
checkout of the repository and Go; you need no other programming.

The `life` CLI and the `lifed` server stay in English: scripts read their
output.

## How the texts are kept

Each language is one file in `app/locales/`: `en.json`, `fr.json`. English
is the source. Every other file has the same keys.

```json
{
  "items.empty": "Nothing here yet.",
  "item.delete.title": "Delete “{title}”?",
  "notify.overdue": {
    "one": "{n} thing overdue",
    "other": "{n} things overdue"
  }
}
```

- **The key** (`items.empty`) says where the text shows. Do not change it.
- **The value** is the text you translate.
- **`{title}`, `{n}`** are placeholders. The app puts a value there: a
  name, a count, a date. Keep each placeholder, spelled the same, but move
  it where your language wants it. Some placeholders hold a link or a
  command (`{link}`, `{cmd}`); translate the sentence around them.
- **Counts** have one text per plural form of your language: `one`,
  `other`, and for some languages `zero`, `two`, `few` or `many`. Give the
  forms your language uses, as the
  [CLDR plural rules](https://www.unicode.org/cldr/charts/latest/supplemental/language_plural_rules.html)
  name them; `other` is always needed.
- **Typography:** use your language's quotes and apostrophes (French
  `« »` and `’`).

The app picks a language this way: the one chosen in Settings → Appearance →
*Language*, else the system's, else English. A key your file lacks shows in
English.

## Add a language

From the root of the repository, with the language's
[ISO 639 code](https://en.wikipedia.org/wiki/List_of_ISO_639_language_codes)
and its name in that language:

```sh
go run ./app/locales/i18n new de Deutsch
```

This writes `app/locales/de.json`, a copy of English to translate. Then:

1. Translate the values in `de.json`. Leave the keys as they are.
2. In `app/wails/frontend/src/lib/i18n.svelte.ts`, import the file and add
   it to the catalogues, as French is:

   ```ts
   import de from '../../../../locales/de.json'
   const catalogs: Record<string, Catalog> = { en, fr, de }
   ```

3. For Android, copy `app/wails/build/android/app/src/main/res/values-fr/`
   to `values-de/` and translate its two strings: the name and description
   of the reminders' notification channel.
4. Check your work (below), then open a pull request.

The Go side finds a new file on its own.

## See what is left

```sh
go run ./app/locales/i18n missing de    # or: task i18n:missing CODE=de
```

This lists the keys the file lacks, then the texts that are still the same
as in English. Some of those are right as they are (*Notes*, *Contacts*,
*Configuration* in French); the list is a reminder, not an error.

## Check your work

```sh
go run ./app/locales/i18n fmt   # sort and indent the files (task i18n:fmt)
go test ./app/locales           # every language against English
```

The test fails when a file:

- lacks a key, or has one English does not;
- has plain text where English counts (plural forms), or the reverse, or
  forms without `other`;
- lacks a placeholder of the English text, or adds one;
- is not sorted and indented (`fmt` fixes that).

To see the result, build and run the desktop app (`docs/setup.md`), then
pick the language in Settings → Appearance.

## When you change the code

Each text the apps show comes from a key:

- Svelte and TypeScript: `t('items.empty')`, or `t('item.delete.title',
  { title })`. The keys are typed: a key not in `en.json` fails
  `svelte-check`.
- A key built by the code (`tx(\`status.${s}\`)`) needs a comment that
  names its prefix, so the test knows the keys are used:
  `// i18n: status.*`.
- Go services: `a.t("key", "name", value)`, and `a.fail(err, "key", …)` for
  an error the user sees.

Add the key to `en.json` and to every other language. Copy the English
text if you cannot translate it; `missing` lists it for the translators.
The test also fails on a key no code uses. Decision 0097 has the details.
