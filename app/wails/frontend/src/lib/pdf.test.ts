import { describe, expect, it } from 'vitest'
import { bytesBase64, fitPage, pdfOf } from './pdf'

const latin1 = (b: Uint8Array) => Array.from(b, (c) => String.fromCharCode(c)).join('')

describe('pdfOf', () => {
  const jpeg = new Uint8Array([0xff, 0xd8, 0xff, 0xd9])
  const pdf = latin1(pdfOf([
    { jpeg, width: 200, height: 100, pageWidth: 842, pageHeight: 421 },
    { jpeg, width: 50, height: 50, pageWidth: 842, pageHeight: 842 },
  ]))

  it('has a page per picture', () => {
    expect(pdf.startsWith('%PDF-1.4')).toBe(true)
    expect(pdf).toContain('/Count 2')
    expect(pdf).toContain('/MediaBox [0 0 842 421]')
    expect(pdf).toContain('/Width 200 /Height 100')
    expect(pdf.trimEnd().endsWith('%%EOF')).toBe(true)
  })

  it('points the cross-reference table at each object', () => {
    const xref = Number(/startxref\n(\d+)/.exec(pdf)![1])
    expect(pdf.slice(xref, xref + 4)).toBe('xref')
    const rows = pdf.slice(xref).split('\n').slice(3, 11)
    rows.forEach((row, i) => {
      const at = Number(row.slice(0, 10))
      expect(pdf.slice(at, at + `${i + 1} 0 obj`.length)).toBe(`${i + 1} 0 obj`)
    })
  })

  it('keeps the JPEG bytes as they are', () => {
    expect(pdf).toContain('stream\n\xff\xd8\xff\xd9\nendstream')
  })
})

describe('fitPage', () => {
  it('gives the longer side 842 points', () => {
    expect(fitPage(2000, 1000)).toEqual({ pageWidth: 842, pageHeight: 421 })
    expect(fitPage(500, 1000)).toEqual({ pageWidth: 421, pageHeight: 842 })
  })
})

describe('bytesBase64', () => {
  it('encodes bytes', () => expect(bytesBase64(new Uint8Array([104, 105]))).toBe('aGk='))
})
