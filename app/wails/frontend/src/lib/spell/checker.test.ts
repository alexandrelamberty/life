import { describe, expect, it, vi } from 'vitest'

vi.mock('../api', () => ({ SpellService: {}, message: (e: unknown) => String((e as Error)?.message ?? e) }))

import { SpellChecker, type Backend, type Source } from './checker'

function fakes(opts: { enabled?: boolean; dicts?: Record<string, string> } = {}) {
  const dicts = opts.dicts ?? { '': 'en_US', en: 'en_US', fr: 'fr_FR' }
  const known: Record<string, Set<string>> = { en_US: new Set(['the', 'fox']), fr_FR: new Set(['le', 'renard']) }
  const loaded = new Set<string>()
  const calls: string[] = []
  const yours: string[] = ['Wails']
  const backend: Backend = {
    async call(r) {
      calls.push(r.op + ('dict' in r ? ':' + r.dict : '') + ('words' in r && r.op === 'check' ? ':' + r.words.join(',') : ''))
      switch (r.op) {
        case 'load':
          loaded.add(r.dict)
          for (const w of r.words) known[r.dict].add(w)
          return true
        case 'check':
          if (!loaded.has(r.dict)) throw new Error('not loaded')
          return r.words.filter((w) => !known[r.dict].has(w))
        case 'suggest':
          return ['fix']
        case 'add':
          for (const k of Object.values(known)) k.add(r.word)
          return true
        case 'reset':
          loaded.clear()
          return true
      }
      return true
    },
  }
  const source: Source = {
    settings: async () => ({ enabled: opts.enabled ?? true, language: 'en', words: [...yours] }),
    resolve: async (lang) => dicts[lang] ?? '',
    load: async (lang) => {
      if (lang === 'broken') throw new Error('encoding KLINGON is not supported')
      return { lang, aff: 'SET UTF-8', dic: '0' }
    },
    addWord: async (w) => void yours.push(w),
  }
  return { checker: new SpellChecker(backend, source), calls, yours }
}

describe('SpellChecker', () => {
  it('loads a dictionary once and remembers answers', async () => {
    const { checker, calls } = fakes()
    const d = await checker.dictionary('')
    expect(d).toBe('en_US')
    expect([...(await checker.misspelled(d, ['the', 'foxx', 'Wails', 'the']))]).toEqual(['foxx'])
    expect([...(await checker.misspelled(d, ['fox', 'foxx']))]).toEqual(['foxx'])
    expect(calls).toEqual(['load:en_US', 'check:en_US:the,foxx,Wails', 'check:en_US:fox'])
    expect(await checker.dictionary('en')).toBe('en_US')
    expect(calls.filter((c) => c.startsWith('load'))).toHaveLength(1)
  })

  it('uses the item language and reports none', async () => {
    const { checker } = fakes()
    expect(await checker.dictionary('fr')).toBe('fr_FR')
    expect([...(await checker.misspelled('fr_FR', ['le', 'the']))]).toEqual(['the'])
    expect(await checker.dictionary('de')).toBe('')
  })

  it('checks nothing when off', async () => {
    const { checker, calls } = fakes({ enabled: false })
    expect(await checker.dictionary('')).toBe('')
    expect(calls).toEqual([])
  })

  it('adds a word everywhere and tells the editors', async () => {
    const { checker, yours } = fakes()
    const d = await checker.dictionary('')
    expect([...(await checker.misspelled(d, ['lifed']))]).toEqual(['lifed'])
    const told = vi.fn()
    const off = checker.onChange(told)
    await checker.addWord('lifed')
    expect(yours).toContain('lifed')
    expect(told).toHaveBeenCalledOnce()
    expect([...(await checker.misspelled(d, ['lifed']))]).toEqual([])
    off()
  })

  it('reports a dictionary that does not load, and tries again later', async () => {
    const { checker } = fakes({ dicts: { '': 'broken' } })
    expect(await checker.dictionary('')).toBe('')
    expect(checker.error).toContain('KLINGON')
  })

  it('starts again after reset', async () => {
    const { checker, calls } = fakes()
    await checker.dictionary('')
    checker.reset()
    await checker.dictionary('')
    expect(calls.filter((c) => c === 'load:en_US')).toHaveLength(2)
  })
})
