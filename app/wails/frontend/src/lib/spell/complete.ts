// Word completion in the editor (decision 0095): Ctrl+N or Ctrl+P (as in
// Vim's insert mode) or Ctrl+Space completes the word before the cursor
// from the text's own words, then the dictionary's.

import type { CompletionContext, CompletionResult } from '@codemirror/autocomplete'
import type { SpellChecker } from './checker'

const wordChars = /[\p{L}\p{M}'’-]/u

/** wordBefore is the word the cursor ends: where it starts and its text. */
export function wordBefore(line: string, at: number): { start: number; word: string } {
  let i = at
  while (i > 0 && wordChars.test(line[i - 1])) i--
  // An apostrophe or a hyphen does not start a word.
  while (i < at && /['’-]/.test(line[i])) i++
  return { start: i, word: line.slice(i, at) }
}

/**
 * textWords returns the words of text that start with prefix (case
 * ignored) and are longer, the most used first; the word at skip (the one
 * being typed) does not count.
 */
export function textWords(text: string, prefix: string, skip = -1): string[] {
  const p = prefix.toLowerCase()
  const count = new Map<string, number>()
  for (const m of text.matchAll(/[\p{L}\p{M}]+(?:['’-][\p{L}\p{M}]+)*/gu)) {
    const w = m[0]
    if (m.index === skip || w.length <= p.length || !w.toLowerCase().startsWith(p)) continue
    count.set(w, (count.get(w) ?? 0) + 1)
  }
  return [...count].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([w]) => w)
}

/** matchCase writes word as prefix is written: Capitalised or UPPER. */
export function matchCase(word: string, prefix: string): string {
  if (prefix.length > 1 && prefix === prefix.toUpperCase() && prefix !== prefix.toLowerCase()) return word.toUpperCase()
  const first = prefix[0] ?? ''
  if (first && first === first.toUpperCase() && first !== first.toLowerCase()) return word[0].toUpperCase() + word.slice(1)
  return word
}

/**
 * wordCompletion is a completion source that answers only when asked
 * (Ctrl+N, Ctrl+P, Ctrl+Space): typing alone does not open it. lang is the
 * item's language ('' = the default).
 */
export function wordCompletion(checker: SpellChecker, lang: () => string) {
  return async (ctx: CompletionContext): Promise<CompletionResult | null> => {
    if (!ctx.explicit) return null
    const line = ctx.state.doc.lineAt(ctx.pos)
    const { start, word } = wordBefore(line.text, ctx.pos - line.from)
    if (word.length < 2) return null
    const from = line.from + start
    const seen = new Set<string>()
    const options = []
    for (const w of textWords(ctx.state.doc.toString(), word, from).slice(0, 20)) {
      seen.add(w.toLowerCase())
      options.push({ label: w, type: 'text', boost: 1 })
    }
    const dict = await checker.dictionary(lang(), true).catch(() => '')
    if (dict) {
      for (const w of await checker.complete(dict, word, 30).catch(() => [] as string[])) {
        const c = matchCase(w, word)
        if (seen.has(c.toLowerCase())) continue
        seen.add(c.toLowerCase())
        options.push({ label: c, type: 'text', detail: 'dictionary' })
      }
    }
    if (options.length === 0) return null
    return { from, options, filter: false }
  }
}
