import { describe, expect, it } from 'vitest'
import { ConfirmQueue, type ConfirmRequest } from './dialog'

describe('ConfirmQueue', () => {
  it('resolves with the answer and clears the request', async () => {
    const shown: (string | null)[] = []
    const q = new ConfirmQueue((r) => shown.push(r ? r.title : null))
    for (const ok of [true, false]) {
      const p = q.ask({ title: 'Delete it?', danger: true })
      expect(q.current?.title).toBe('Delete it?')
      expect(q.current?.danger).toBe(true)
      q.current!.answer(ok)
      expect(await p).toBe(ok)
      expect(q.current).toBeNull()
    }
    expect(shown).toEqual(['Delete it?', null, 'Delete it?', null])
  })

  it('shows a second question after the first', async () => {
    const q = new ConfirmQueue()
    const first = q.ask({ title: 'One' })
    const second = q.ask({ title: 'Two' })
    expect(q.current?.title).toBe('One')
    q.current!.answer(false)
    expect(await first).toBe(false)
    expect(q.current?.title).toBe('Two')
    q.current!.answer(true)
    expect(await second).toBe(true)
    expect(q.current).toBeNull()
  })

  it('ignores a second answer', async () => {
    const q = new ConfirmQueue()
    const p = q.ask({ title: 'One' })
    const r = q.current as ConfirmRequest
    const next = q.ask({ title: 'Two' })
    r.answer(true)
    r.answer(false) // a double click: must not answer "Two"
    expect(await p).toBe(true)
    expect(q.current?.title).toBe('Two')
    q.current!.answer(false)
    expect(await next).toBe(false)
  })
})
