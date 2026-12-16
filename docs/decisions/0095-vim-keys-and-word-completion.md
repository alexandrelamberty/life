# 0095 — Vim keys and word completion in the editor

2026-12-16 · v0.8.0 (desktop and writing), phase F · Spec section 12 · builds on 0090, 0094

## Context

The user asked for "Vim motions, plus completions with the dictionaries
for spelling" (2026-12-16). The spike (decision 0090) chose
`@replit/codemirror-vim` 6.4 (MIT), a CodeMirror 6 extension. Hunspell
cannot list words, so completions come from the dictionary's `.dic` file.

## Decision

- **Vim keys are opt-in.** `app.vim` in `config.toml` turns them on (off by
  default). Settings → Editor → *Vim keys* sets it.
  - The editor then has Vim's modes (normal, insert, visual) and a status
    line, `--NORMAL--`, under the text.
  - Only the body's editor has them. Title fields and other inputs keep
    the usual keys.
- **Ex commands.**
  - `:w`, `:wq` and `:x` save as Ctrl+S does. In Life, saving ends the
    editing, so `:w` returns to the item; there is no save-and-stay.
  - `:q` leaves an unchanged text. On a changed one it says "No write since
    last change" and stays.
  - `:q!` drops the changes without asking, as Discard does after its
    question.
- **Word completion.** Ctrl+N, Ctrl+P or Ctrl+Space completes the word
  before the cursor, as Vim's insert-mode completion does.
  - The list starts with words of the text itself, the most used first.
    Words from the item's dictionary come after them (decision 0094),
    shortest first, written in the case of what was typed (`Doc` →
    `Documentation`).
  - Typing alone never opens it. With the list open, Ctrl+N and Ctrl+P
    move in it; in Vim's normal mode they stay Vim's.
  - It works with spell checking off too.
  - The worker reads the stems from the `.dic` (the words before `/`) the
    first time completion is asked, and finds a prefix by binary search.
- **Settings → Spelling becomes Settings → Editor**, with *Keys*
  (Vim, the completion keys) and *Spelling*.
- **Found while checking `:w`.**
  - Saving within 0.8 s of typing made the edit buffer's delayed "keep"
    run after Submit had removed the buffer. The app then showed an error;
    the save itself was fine.
  - Save and Discard now cancel the pending keep. A refused or failed save
    keeps the text again.

## Consequences

- Vim users get the keys and ex commands they expect, except that `:w`
  closes the editor.
- Completion quality depends on the dictionary's stems. Inflected forms
  (plurals, conjugations) come from the text, not from the dictionary.
