import { describe, expect, it } from 'vitest'
import { guessMobile, isMobile, safeAreaVars, keyboardHeight } from './platform'

const android = 'Mozilla/5.0 (Linux; Android 15; 24115RA8EG Build/AQ3A; wv) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36'
const linux = 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko)'

describe('platform', () => {
  it('guesses from the web view until the services answer', () => {
    expect(guessMobile(android)).toBe(true)
    expect(guessMobile(linux)).toBe(false)
    expect(isMobile(null, android)).toBe(true)
  })
  it('follows the services once known', () => {
    const p = { name: 'android', mobile: true, external_editor: false, open_files: false, run_code: false, import_folder: false, website: false, apps: false, browsers: false, link_checks: false, player: false }
    expect(isMobile(p, linux)).toBe(true)
    expect(isMobile({ ...p, name: 'desktop', mobile: false }, android)).toBe(false)
  })
  it('turns device pixels into CSS pixels', () => {
    expect(safeAreaVars({ top: 104, bottom: 66, left: 0, right: 0 }, 2.625)).toEqual({
      '--safe-top': '40px',
      '--safe-bottom': '25px',
      '--safe-left': '0px',
      '--safe-right': '0px',
    })
    expect(safeAreaVars(null, 2)['--safe-top']).toBe('0px')
    expect(safeAreaVars({ top: 10, bottom: -4, left: 0, right: 0 }, 0)['--safe-bottom']).toBe('0px')
  })
})

describe('keyboardHeight', () => {
  it.each([
    ['hidden', { visible: false, height: 900 }, 3, 0, 0],
    ['shown', { visible: true, height: 900 }, 3, 300, 0],
    ['no ratio', { visible: true, height: 900 }, 0, 900, 0],
    ['no height', { visible: true }, 2, 0, 0],
    ['nothing', null, 2, 0, 0],
    ['page resized for it', { visible: true, height: 900 }, 3, 0, 300],
    ['page partly resized', { visible: true, height: 900 }, 3, 100, 200],
  ] as const)('%s', (_, k, ratio, want, shrunk) => expect(keyboardHeight(k, ratio, shrunk)).toBe(want))
})
