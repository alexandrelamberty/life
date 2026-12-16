// The spell checker's worker (decision 0094): Hunspell in WebAssembly
// (hunspell-wasm, MPL 1.1), one instance per loaded dictionary, so typing
// never waits on it.

import { createHunspellFromStrings, type Hunspell } from 'hunspell-wasm'
import { completeFrom, stemsOf, type Stems } from './stems'

/** An operation of the worker. */
export type Op =
  | { op: 'load'; dict: string; aff: string; dic: string; words: string[] }
  | { op: 'check'; dict: string; words: string[] }
  | { op: 'suggest'; dict: string; word: string }
  | { op: 'add' | 'remove'; word: string }
  | { op: 'complete'; dict: string; prefix: string; limit: number }
  | { op: 'reset' }

export type Request = Op & { id: number }

export type Response = { id: number; result?: unknown; error?: string }

const dicts = new Map<string, Hunspell>()
const stems = new Map<string, { dic: string; list?: Stems }>() // made when first asked

function get(dict: string): Hunspell {
  const h = dicts.get(dict)
  if (!h) throw new Error(`dictionary ${dict} is not loaded`)
  return h
}

async function handle(r: Request): Promise<unknown> {
  switch (r.op) {
    case 'load': {
      if (dicts.has(r.dict)) return true
      const h = await createHunspellFromStrings(r.aff, r.dic)
      for (const w of r.words) h.addWord(w)
      dicts.set(r.dict, h)
      stems.set(r.dict, { dic: r.dic })
      return true
    }
    case 'check': {
      const h = get(r.dict)
      return r.words.filter((w) => !h.testSpelling(w))
    }
    case 'suggest':
      return get(r.dict).getSpellingSuggestions(r.word).slice(0, 8)
    case 'add':
      for (const h of dicts.values()) h.addWord(r.word)
      return true
    case 'remove':
      for (const h of dicts.values()) h.removeWord(r.word)
      return true
    case 'complete': {
      const st = stems.get(r.dict)
      if (!st) throw new Error(`dictionary ${r.dict} is not loaded`)
      st.list ??= stemsOf(st.dic)
      return completeFrom(st.list, r.prefix, r.limit)
    }
    case 'reset':
      for (const h of dicts.values()) h.dispose()
      dicts.clear()
      stems.clear()
      return true
  }
}

self.onmessage = async (e: MessageEvent<Request>) => {
  const r = e.data
  try {
    const result = await handle(r)
    ;(self as unknown as Worker).postMessage({ id: r.id, result } satisfies Response)
  } catch (err) {
    ;(self as unknown as Worker).postMessage({ id: r.id, error: String(err) } satisfies Response)
  }
}
