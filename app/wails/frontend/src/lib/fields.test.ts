import { describe, expect, it } from 'vitest'
import { choices, setExpr, splitFields, tagList } from './fields'

describe('fields', () => {
  it('offers statuses by type', () => {
    expect(choices('project', 'status')).toContain('active')
    expect(choices('idea', 'status')).toContain('seed')
    expect(choices('note', 'status')).toBeNull()
    expect(choices('project', 'due')).toBeNull()
  })
  it('builds set expressions', () => {
    expect(setExpr('due', ' 2027-03-31 ')).toBe('due=2027-03-31')
    expect(setExpr('due', '')).toBe('due=')
  })
  it('splits tags', () => {
    expect(tagList('#go, rust  web,,')).toEqual(['go', 'rust', 'web'])
    expect(tagList('  ')).toEqual([])
  })
})

describe('splitFields', () => {
  it('puts status on top and keeps the order of the rest', () => {
    const f = [{ name: 'start' }, { name: 'status' }, { name: 'due' }, { name: 'area' }]
    expect(splitFields(f)).toEqual({ top: [{ name: 'status' }], side: [{ name: 'start' }, { name: 'due' }, { name: 'area' }] })
  })
  it('handles items without fields', () => {
    expect(splitFields([])).toEqual({ top: [], side: [] })
  })
})
