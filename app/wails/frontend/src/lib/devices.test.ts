import { describe, expect, it } from 'vitest'
import { frameSize, sortDevices } from './devices'
import type { Device } from '../../bindings/life/core/syncapi/models'

const d = (name: string, o: Partial<Device> = {}): Device =>
  ({ id: name, name, scope: 'app', created: '', last_cursor: 0, revoked: false, admin: false, ...o }) as Device

describe('sortDevices', () => {
  it('puts this device first and revoked ones last', () => {
    const got = sortDevices([
      d('zeta', { revoked: true }),
      d('thunderbird', { scope: 'dav' }),
      d('phone'),
      d('desk', { self: true }),
      d('laptop'),
    ]).map((x) => x.name)
    expect(got).toEqual(['desk', 'laptop', 'phone', 'thunderbird', 'zeta'])
  })
})

describe('frameSize', () => {
  it.each([
    [1920, 1080, { w: 800, h: 450 }],
    [480, 640, { w: 480, h: 640 }],
    [1080, 1920, { w: 450, h: 800 }],
    [0, 100, { w: 0, h: 0 }],
  ])('%i×%i', (w, h, want) => {
    expect(frameSize(w, h)).toEqual(want)
  })
})
