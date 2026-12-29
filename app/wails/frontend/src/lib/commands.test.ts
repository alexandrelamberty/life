import { describe, expect, it, vi } from 'vitest'

vi.mock('./api', () => ({ ItemService: {}, JournalService: {}, SettingsService: {}, SyncService: {}, UI: {} }))
vi.mock('./state.svelte', () => ({ app: {}, withCollection: vi.fn() }))
vi.mock('./theme', () => ({ applyTheme: vi.fn() }))

const { commands, offered } = await import('./commands')
const { rank } = await import('./palette')

const ctx = (over: object = {}) => ({ quick: false, desktop: true, settings: null, open: vi.fn(), draft: vi.fn(), ...over })

describe('commands', () => {
  it('"new item" lists a New command for every item type', () => {
    const ids = rank(offered(ctx()), 'new item', []).map((c) => c.id)
    for (const t of ['memo', 'note', 'project', 'idea', 'article']) expect(ids).toContain(`new.${t}`)
  })
  it('have unique ids', () => {
    const ids = commands().map((c) => c.id)
    expect(new Set(ids).size).toBe(ids.length)
  })
  it('offer the windows on the desktop only', () => {
    expect(offered(ctx()).some((c) => c.id === 'win.list.memo')).toBe(true)
    expect(offered(ctx({ desktop: false })).some((c) => c.id.startsWith('win.'))).toBe(false)
  })
  it('offer Open Life in the palette window only, folding the menu in the main window only', () => {
    expect(offered(ctx({ quick: true })).some((c) => c.id === 'win.main')).toBe(true)
    expect(offered(ctx()).some((c) => c.id === 'win.main')).toBe(false)
    expect(offered(ctx({ quick: true })).some((c) => c.id === 'view.fold')).toBe(false)
    expect(offered(ctx({ quick: true })).some((c) => c.id === 'view.theme.dark')).toBe(false)
  })
  it('offer Quit in both windows of the desktop', () => {
    const has = (o: Parameters<typeof ctx>[0]) => offered(ctx(o)).some((c) => c.id === 'win.quit')
    expect(has({})).toBe(true)
    expect(has({ quick: true })).toBe(true)
    expect(has({ desktop: false })).toBe(false)
  })
  it('offer the side columns in the desktop main window only', () => {
    const has = (o: Parameters<typeof ctx>[0]) => offered(ctx(o)).filter((c) => c.id.startsWith('view.panel.')).length
    expect(has({})).toBe(2)
    expect(has({ quick: true })).toBe(0)
    expect(has({ desktop: false })).toBe(0)
  })
  it('offer Settings pages the platform has', () => {
    const has = (s: object | null) => offered(ctx({ settings: s })).some((c) => c.id === 'go.settings.website')
    expect(has(null)).toBe(false)
    expect(has({ platform: { website: true } })).toBe(true)
  })
  it('open a type as the quick list in the palette window', () => {
    const quick = { Quick: vi.fn() }
    return import('./api').then(({ UI }) => {
      Object.assign(UI, quick)
      const c = ctx({ quick: true })
      commands()
        .find((x) => x.id === 'go.project')!
        .run(c)
      expect(quick.Quick).toHaveBeenCalledWith('list', 'project')
      expect(c.open).not.toHaveBeenCalled()
      expect(offered(c).some((x) => x.id === 'win.list.project')).toBe(false)
    })
  })
  it('open pages through the context', () => {
    const c = ctx()
    commands()
      .find((x) => x.id === 'go.note')!
      .run(c)
    expect(c.open).toHaveBeenCalledWith('#/items/note')
  })
})
