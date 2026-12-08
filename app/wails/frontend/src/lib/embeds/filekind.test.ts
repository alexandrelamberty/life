import { describe, expect, it } from 'vitest'
import { fileKind } from './filekind'

describe('fileKind', () => {
  it.each([
    ['image/png', 'map.png', 'image'],
    ['image/svg+xml', 'logo.svg', 'image'],
    ['audio/mpeg', 'talk.mp3', 'audio'],
    ['video/mp4', 'clip.mp4', 'video'],
    ['application/pdf', 'tickets.pdf', 'pdf'],
    ['text/csv; charset=utf-8', 'films.csv', 'sheet'],
    ['application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', 'budget.xlsx', 'sheet'],
    ['model/stl', 'bracket.stl', 'model'],
    ['application/octet-stream', 'gear.STL', 'model'],
    ['application/zip', 'old.zip', 'archive'],
    ['application/vnd.openxmlformats-officedocument.wordprocessingml.document', 'spec.docx', 'document'],
    ['text/plain; charset=utf-8', 'main.go', 'code'],
    ['application/json', 'data.json', 'code'],
    ['text/markdown; charset=utf-8', 'README.md', 'text'],
    ['text/plain; charset=utf-8', 'notes.txt', 'text'],
    ['application/octet-stream', 'backup.tar', 'archive'],
    ['application/octet-stream', 'blob.bin', 'file'],
    ['', 'noext', 'file'],
  ])('%s %s', (mime, name, want) => {
    expect(fileKind(mime, name)).toBe(want)
  })
})
