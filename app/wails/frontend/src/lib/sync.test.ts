import { describe, expect, it } from 'vitest'
import { syncLabel } from './sync'

describe('syncLabel', () => {
  it.each([
    ['idle', 'Synced'],
    ['syncing', 'Syncing…'],
    ['locked', 'Waiting: the CLI is syncing'],
    ['error', 'Sync failed'],
    ['not-paired', 'Not paired'],
    ['local', 'This device only'],
    ['new-state', 'new-state'],
  ])('%s', (state, want) => {
    expect(syncLabel(state)).toBe(want)
  })
})
