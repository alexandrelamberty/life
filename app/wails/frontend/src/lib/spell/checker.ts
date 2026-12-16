// The spell checker the editors share (decision 0094): one worker for the
// app, dictionaries loaded once, and what each word gave remembered, so a
// text is checked again in a few milliseconds.

import { SpellService, message, type SpellSettings } from '../api'
import type { Op, Response } from './worker'

type Pending = { resolve: (v: unknown) => void; reject: (e: Error) => void }

/** What the worker does, apart from the worker: tests give a fake. */
export interface Backend {
  call(r: Op): Promise<unknown>
}

export function workerBackend(): Backend {
  let w: Worker | undefined
  let next = 1
  const pending = new Map<number, Pending>()
  return {
    call(r) {
      if (!w) {
        w = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' })
        w.onmessage = (e: MessageEvent<Response>) => {
          const p = pending.get(e.data.id)
          pending.delete(e.data.id)
          if (!p) return
          if (e.data.error) p.reject(new Error(e.data.error))
          else p.resolve(e.data.result)
        }
      }
      const id = next++
      return new Promise((resolve, reject) => {
        pending.set(id, { resolve, reject })
        w!.postMessage({ ...r, id })
      })
    },
  }
}

/** What the checker reads from the app: tests give a fake. */
/** The spelling settings, with a list of words always. */
export type Spelling = SpellSettings & { words: string[] }

export interface Source {
  settings(): Promise<Spelling>
  resolve(lang: string): Promise<string>
  load(lang: string): Promise<{ lang: string; aff: string; dic: string }>
  addWord(word: string): Promise<void>
}

export const appSource: Source = {
  settings: async () => {
    const st = (await SpellService.Settings())!
    return { ...st, words: st.words ?? [] }
  },
  resolve: (lang) => SpellService.Resolve(lang),
  load: async (lang) => (await SpellService.Load(lang))!,
  addWord: (word) => SpellService.AddWord(word),
}

export class SpellChecker {
  private settingsP?: Promise<Spelling>
  private resolved = new Map<string, Promise<string>>()
  private loaded = new Map<string, Promise<void>>()
  private known = new Map<string, Map<string, boolean>>() // dictionary → word → right
  private listeners = new Set<() => void>()
  /** The last error loading a dictionary, for the editor to show once. */
  error = ''

  constructor(
    private backend: Backend,
    private source: Source,
  ) {}

  settings(): Promise<Spelling> {
    this.settingsP ??= this.source.settings()
    return this.settingsP
  }

  /**
   * dictionary names the loaded dictionary that checks lang ('' = the
   * default language), or '' when spell checking is off (unless evenOff:
   * completion) or none fits.
   */
  async dictionary(lang: string, evenOff = false): Promise<string> {
    const st = await this.settings()
    if (!st.enabled && !evenOff) return ''
    let p = this.resolved.get(lang)
    if (!p) {
      p = this.source.resolve(lang).catch(() => '')
      this.resolved.set(lang, p)
    }
    const dict = await p
    if (!dict) return ''
    let l = this.loaded.get(dict)
    if (!l) {
      l = this.source.load(dict).then((f) =>
        this.backend.call({ op: 'load', dict, aff: f.aff, dic: f.dic, words: st.words }).then(() => undefined),
      )
      this.loaded.set(dict, l)
    }
    try {
      await l
    } catch (e) {
      this.loaded.delete(dict)
      this.error = `Spelling: ${message(e)}`
      return ''
    }
    return dict
  }

  /** misspelled returns the words of words that dict does not know. */
  async misspelled(dict: string, words: string[]): Promise<Set<string>> {
    let k = this.known.get(dict)
    if (!k) {
      k = new Map()
      this.known.set(dict, k)
    }
    const ask = [...new Set(words.filter((w) => !k.has(w)))]
    if (ask.length) {
      const bad = new Set((await this.backend.call({ op: 'check', dict, words: ask })) as string[])
      for (const w of ask) k.set(w, !bad.has(w))
      if (k.size > 50_000) k.clear() // a very long session: start again
    }
    return new Set(words.filter((w) => k.get(w) === false))
  }

  async suggest(dict: string, word: string): Promise<string[]> {
    return (await this.backend.call({ op: 'suggest', dict, word })) as string[]
  }

  /** complete returns dictionary words that start with prefix (decision 0095). */
  async complete(dict: string, prefix: string, limit: number): Promise<string[]> {
    return (await this.backend.call({ op: 'complete', dict, prefix, limit })) as string[]
  }

  /** addWord puts word on your list: right in every dictionary from now on. */
  async addWord(word: string): Promise<void> {
    await this.source.addWord(word)
    await this.backend.call({ op: 'add', word })
    const st = await this.settings()
    if (!st.words.includes(word)) st.words.push(word)
    for (const k of this.known.values()) k.delete(word)
    this.changed()
  }

  /** removeWord takes word off your list (Settings → Editor removed it from the file). */
  async removeWord(word: string): Promise<void> {
    await this.backend.call({ op: 'remove', word })
    const st = await this.settings()
    st.words = st.words.filter((w) => w !== word)
    for (const k of this.known.values()) k.delete(word)
    this.changed()
  }

  /**
   * reset forgets the settings, dictionaries and answers, the worker's
   * too: after a change in Settings → Editor.
   */
  reset(): void {
    void this.backend.call({ op: 'reset' }).catch(() => {})
    this.settingsP = undefined
    this.resolved.clear()
    this.known.clear()
    this.loaded.clear()
    this.error = ''
    this.changed()
  }

  /** onChange calls f when the editors must check again; it returns the unsubscribe. */
  onChange(f: () => void): () => void {
    this.listeners.add(f)
    return () => this.listeners.delete(f)
  }

  private changed() {
    for (const f of this.listeners) f()
  }
}

let shared: SpellChecker | undefined

/** spell is the app's checker. */
export function spell(): SpellChecker {
  shared ??= new SpellChecker(workerBackend(), appSource)
  return shared
}
