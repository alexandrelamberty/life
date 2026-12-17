// A small PDF writer for a whiteboard's export (decision 0108): one page
// per picture, each page the picture's size, the pictures JPEG
// (DCTDecode), so no library is needed and nothing is redrawn.

export interface PdfPage {
  /** the JPEG file's bytes */
  jpeg: Uint8Array
  /** the picture's size in pixels */
  width: number
  height: number
  /** the page's size in points (1/72 inch) */
  pageWidth: number
  pageHeight: number
}

/** pdfOf makes a PDF of pages, in order. */
export function pdfOf(pages: PdfPage[]): Uint8Array {
  const enc = new TextEncoder()
  const chunks: Uint8Array[] = []
  const offsets: number[] = []
  let length = 0
  const put = (b: Uint8Array | string) => {
    const u = typeof b === 'string' ? enc.encode(b) : b
    chunks.push(u)
    length += u.length
  }
  const obj = (n: number, body: () => void) => {
    offsets[n] = length
    put(`${n} 0 obj\n`)
    body()
    put('\nendobj\n')
  }
  const num = (v: number) => String(Math.round(v * 100) / 100)

  put('%PDF-1.4\n%âãÏÓ\n')
  // 1 catalog, 2 pages, then per page: page, image, content.
  const kids = pages.map((_, i) => `${3 + i * 3} 0 R`).join(' ')
  obj(1, () => put('<< /Type /Catalog /Pages 2 0 R >>'))
  obj(2, () => put(`<< /Type /Pages /Kids [${kids}] /Count ${pages.length} >>`))
  pages.forEach((p, i) => {
    const page = 3 + i * 3
    const w = num(p.pageWidth)
    const h = num(p.pageHeight)
    obj(page, () =>
      put(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${w} ${h}] /Resources << /XObject << /Im${i} ${page + 1} 0 R >> >> /Contents ${page + 2} 0 R >>`),
    )
    obj(page + 1, () => {
      put(`<< /Type /XObject /Subtype /Image /Width ${p.width} /Height ${p.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${p.jpeg.length} >>\nstream\n`)
      put(p.jpeg)
      put('\nendstream')
    })
    const draw = `q ${w} 0 0 ${h} 0 0 cm /Im${i} Do Q`
    obj(page + 2, () => put(`<< /Length ${draw.length} >>\nstream\n${draw}\nendstream`))
  })
  const xref = length
  const count = 3 + pages.length * 3
  put(`xref\n0 ${count}\n0000000000 65535 f \n`)
  for (let n = 1; n < count; n++) put(`${String(offsets[n]).padStart(10, '0')} 00000 n \n`)
  put(`trailer\n<< /Size ${count} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`)

  const out = new Uint8Array(length)
  let at = 0
  for (const c of chunks) {
    out.set(c, at)
    at += c.length
  }
  return out
}

/** fitPage is a page size in points for a picture: its longer side A4's longer side (842 pt). */
export function fitPage(width: number, height: number): { pageWidth: number; pageHeight: number } {
  const k = 842 / Math.max(width, height, 1)
  return { pageWidth: width * k, pageHeight: height * k }
}

/** bytesBase64 encodes bytes for the shell's SaveData and ItemService.AttachData. */
export function bytesBase64(b: Uint8Array): string {
  let out = ''
  for (let i = 0; i < b.length; i += 0x8000) out += String.fromCharCode(...b.subarray(i, i + 0x8000))
  return btoa(out)
}
