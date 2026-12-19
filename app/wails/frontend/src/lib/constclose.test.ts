import { describe, expect, it } from 'vitest'

// A {@const x = y} follows y: once a handler sets y = null to close its
// dialog, x is null too, and x.answer throws in the click handler with no
// message (a folder added in Feeds was never saved). Handlers read what they
// need from x before closing; this keeps them doing so.
const sources = import.meta.glob('../**/*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

/** usesAfterClose lists the {@const} names a handler reads after setting their source to null. */
function usesAfterClose(src: string): string[] {
  const bad: string[] = []
  for (const m of src.matchAll(/\{@const (\w+) = (\w+)\}/g)) {
    const [, name, from] = m
    const rest = src.slice(m.index)
    const end = rest.indexOf('{/if}')
    const block = end < 0 ? rest : rest.slice(0, end)
    for (const c of block.matchAll(new RegExp(`\\b${from} = null\\b([\\s\\S]*?)\\}\\}`, 'g'))) {
      if (new RegExp(`\\b${name}\\b`).test(c[1])) bad.push(name)
    }
  }
  return bad
}

describe('dialogs read their {@const} before closing', () => {
  it('finds the mistake', () => {
    const wrong = `{#if prompt}{@const p = prompt}<D onanswer={(t) => {\n  prompt = null\n  if (t) p.answer(t)\n}} />{/if}`
    const right = `{#if prompt}{@const p = prompt}<D onanswer={(t) => {\n  const answer = p.answer\n  prompt = null\n  if (t) answer(t)\n}} />{/if}`
    expect(usesAfterClose(wrong)).toEqual(['p'])
    expect(usesAfterClose(right)).toEqual([])
  })

  it.each(Object.keys(sources))('%s', (path) => {
    expect(usesAfterClose(sources[path])).toEqual([])
  })
})
