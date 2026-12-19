import { describe, expect, it } from 'vitest'
import { oneLine } from './autosize'

describe('oneLine', () => {
  it.each([
    ['Configure homelab backups', 'Configure homelab backups'],
    ['Configure\nhomelab', 'Configure homelab'],
    ['Configure \r\n  homelab\n\nbackups', 'Configure homelab backups'],
    ['', ''],
  ])('%j → %j', (input, want) => {
    expect(oneLine(input)).toBe(want)
  })
})
