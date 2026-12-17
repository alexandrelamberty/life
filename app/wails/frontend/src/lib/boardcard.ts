// Files on a whiteboard (decision 0089): each is an Excalidraw image
// element linked to the board's attachment (link attachment:<id>, as in
// the text). As a card, its image is a small SVG drawn here (an icon, the
// name, the size); as a preview, the picture itself, made smaller. The
// image is kept in the drawing, so the board shows anywhere as it was left.

import { humanSize } from './attach'

/** A card's size on the board, in scene units. */
export const CARD = { width: 260, height: 72 }

/** A preview's width on the board, in scene units; its height follows the picture. */
export const PREVIEW_WIDTH = 320

/** The longest side of a preview's picture, in pixels: sharp enough, small in the drawing. */
export const PREVIEW_PIXELS = 1600

export type Placement = 'card' | 'preview'

/** The file a card stands for. */
export interface BoardFile {
  id: string
  name: string
  size: number
  mime: string
}

/** fileLink is the link a file's element carries: the text's attachment link. */
export function fileLink(id: string): string {
  return 'attachment:' + id
}

/** linkedFile reads the attachment ID from an element's link; null for any other link. */
export function linkedFile(link: string | null | undefined): string | null {
  const m = /^attachment:([0-9A-HJKMNP-TV-Z]{26})$/.exec(link ?? '')
  return m ? m[1] : null
}

/** itemLink is the link an element carries to an item (Link to a note…, decision 0108). */
export function itemLink(id: string): string {
  return 'item:' + id
}

/** linkedItem reads the item ID from an element's link; null for any other link. */
export function linkedItem(link: string | null | undefined): string | null {
  const m = /^item:([0-9A-HJKMNP-TV-Z]{26})$/.exec(link ?? '')
  return m ? m[1] : null
}

/** canPreview: the file is a picture the board can show itself. */
export function canPreview(f: Pick<BoardFile, 'mime' | 'name'>): boolean {
  return /^image\/(png|jpeg|gif|webp|svg\+xml)$/.test(f.mime) && f.name !== 'board.svg'
}

/** placement is how a file goes on the board when added: pictures as previews, the rest as cards. */
export function placement(f: Pick<BoardFile, 'mime' | 'name'>): Placement {
  return canPreview(f) ? 'preview' : 'card'
}

/** fitPreview is a preview's size on the board for a picture width×height. */
export function fitPreview(width: number, height: number): { width: number; height: number } {
  const w = Math.max(1, width)
  return { width: PREVIEW_WIDTH, height: Math.max(1, Math.round((PREVIEW_WIDTH * Math.max(1, height)) / w)) }
}

function esc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

/** shorten keeps a name to n characters, with its extension when it can. */
export function shorten(name: string, n = 28): string {
  const chars = [...name]
  if (chars.length <= n) return name
  const dot = name.lastIndexOf('.')
  const ext = dot > 0 && name.length - dot <= 6 ? name.slice(dot) : ''
  return chars.slice(0, n - 1 - [...ext].length).join('') + '…' + ext
}

/** kindLabel is the short kind a card shows beside the size: PDF, PNG, ZIP… */
export function kindLabel(name: string, mime: string): string {
  const dot = name.lastIndexOf('.')
  if (dot > 0 && name.length - dot <= 6) return name.slice(dot + 1).toUpperCase()
  return (mime.split('/')[1] ?? 'file').toUpperCase().slice(0, 6)
}

/**
 * cardSVG draws a file's card: a document icon, the name and the size.
 * Text uses the system's sans-serif: an SVG drawn as an image loads no
 * fonts of the app's, and emoji would not draw.
 */
export function cardSVG(f: BoardFile): string {
  const { width: w, height: h } = CARD
  const facts = `${kindLabel(f.name, f.mime)} · ${humanSize(f.size)}`
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">` +
    `<rect x="1" y="1" width="${w - 2}" height="${h - 2}" rx="10" fill="#ffffff" stroke="#c9c6bd" stroke-width="2"/>` +
    `<path d="M18 14h20l10 10v34a2 2 0 0 1-2 2H18a2 2 0 0 1-2-2V16a2 2 0 0 1 2-2z" fill="#eef3f1" stroke="#2f6f5e" stroke-width="2" stroke-linejoin="round"/>` +
    `<path d="M38 14v10h10" fill="none" stroke="#2f6f5e" stroke-width="2" stroke-linejoin="round"/>` +
    `<text x="62" y="32" font-family="sans-serif" font-size="15" font-weight="600" fill="#1f1f1d">${esc(shorten(f.name))}</text>` +
    `<text x="62" y="53" font-family="sans-serif" font-size="12.5" fill="#6b6a64">${esc(facts)}</text>` +
    `</svg>`
  )
}

/** cardFileId and previewFileId name a file's two images in the drawing. */
export const cardFileId = (id: string) => 'card-' + id
export const previewFileId = (id: string) => 'preview-' + id
