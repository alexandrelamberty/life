// Spell checking in the CodeMirror editor (decision 0094): the visible
// part of the text is checked a moment after it changes or scrolls;
// unknown words get a wavy underline, and a right-click on one offers the
// dictionary's suggestions and "Add to your words".

import { RangeSetBuilder, StateEffect, StateField, type Extension } from '@codemirror/state'
import { Decoration, EditorView, ViewPlugin, type DecorationSet, type ViewUpdate } from '@codemirror/view'
import type { SpellChecker } from './checker'
import { skipRanges, wordsIn, type Word } from './words'

/** A right-click on an unknown word: what the editor shows a menu for. */
export interface SpellMenu {
  x: number
  y: number
  word: string
  suggestions: string[]
  /** replace puts s in place of the word. */
  replace: (s: string) => void
  /** add puts the word on your list. */
  add: () => void
}

const setBad = StateEffect.define<{ from: number; to: number }[]>()

const bad = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(set, tr) {
    set = set.map(tr.changes)
    for (const e of tr.effects) {
      if (!e.is(setBad)) continue
      const b = new RangeSetBuilder<Decoration>()
      for (const r of e.value) b.add(r.from, r.to, mark)
      set = b.finish()
    }
    return set
  },
  provide: (f) => EditorView.decorations.from(f),
})

const mark = Decoration.mark({ class: 'cm-misspelled' })

/** How long after a change the text is checked. */
const settle = 350

/**
 * spellcheck checks the editor's words with checker, in the dictionary of
 * lang ('' = the default language). menu shows the right-click menu.
 */
export function spellcheck(checker: SpellChecker, lang: string, menu: (m: SpellMenu) => void): Extension {
  let dict = ''

  const plugin = ViewPlugin.fromClass(
    class {
      timer: ReturnType<typeof setTimeout> | undefined
      run = 0
      off: () => void
      typedAt = -1 // the end of the word being typed: not underlined yet

      constructor(readonly view: EditorView) {
        this.off = checker.onChange(() => this.schedule(0))
        this.schedule(0)
      }

      update(u: ViewUpdate) {
        if (u.docChanged) {
          const head = u.state.selection.main.head
          this.typedAt = u.transactions.some((t) => t.isUserEvent('input.type')) ? head : -1
          this.schedule(settle)
        } else if (u.viewportChanged) {
          this.schedule(settle)
        }
      }

      schedule(ms: number) {
        clearTimeout(this.timer)
        this.timer = setTimeout(() => void this.check(), ms)
      }

      async check() {
        const run = ++this.run
        const view = this.view
        dict = await checker.dictionary(lang)
        if (run !== this.run) return
        if (!dict) {
          view.dispatch({ effects: setBad.of([]) })
          return
        }
        const doc = view.state.doc
        const text = doc.toString()
        const skip = skipRanges(text)
        const words: Word[] = []
        for (const r of view.visibleRanges) {
          const from = doc.lineAt(r.from).from
          const to = doc.lineAt(r.to).to
          for (const w of wordsIn(text, skip, from, to)) {
            if (w.to !== this.typedAt && (words.length === 0 || w.from >= words[words.length - 1].to)) words.push(w)
          }
        }
        let wrong: Set<string>
        try {
          wrong = await checker.misspelled(
            dict,
            words.map((w) => w.word),
          )
        } catch {
          return
        }
        // Text typed meanwhile: check again later rather than mark old places.
        if (run !== this.run || view.state.doc !== doc) return
        view.dispatch({ effects: setBad.of(words.filter((w) => wrong.has(w.word))) })
      }

      destroy() {
        clearTimeout(this.timer)
        this.run++
        this.off()
      }
    },
  )

  const contextmenu = EditorView.domEventHandlers({
    contextmenu(e, view) {
      const pos = view.posAtCoords({ x: e.clientX, y: e.clientY })
      if (pos == null || !dict) return false
      let hit: { from: number; to: number } | undefined
      view.state.field(bad).between(pos, pos, (from, to) => {
        hit = { from, to }
        return false
      })
      if (!hit) return false
      e.preventDefault()
      const { from, to } = hit
      const word = view.state.sliceDoc(from, to)
      const d = dict
      checker
        .suggest(d, word)
        .catch(() => [] as string[])
        .then((suggestions) =>
          menu({
            x: e.clientX,
            y: e.clientY,
            word,
            suggestions,
            replace: (s) => {
              // The text may have changed while the menu was open.
              if (view.state.sliceDoc(from, to) !== word) return
              view.dispatch({ changes: { from, to, insert: s }, selection: { anchor: from + s.length } })
              view.focus()
            },
            add: () => void checker.addWord(word),
          }),
        )
      return true
    },
  })

  return [bad, plugin, contextmenu, theme]
}

const theme = EditorView.baseTheme({
  '.cm-misspelled': {
    textDecoration: 'underline wavy #d33',
    textDecorationSkipInk: 'none',
    textUnderlineOffset: '3px',
  },
})
