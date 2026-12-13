// Where the viewers that need Go get a file read (sheets, office documents,
// rendered Markdown, HTML and SVG): an attachment by its ID, or a file of a
// network share by its path (Files, decision 0076).

import { FileService, ItemService } from '../api'
import type { Embed } from './embed'

export function readSheet(e: Embed, name: string) {
  return e.share ? FileService.Sheet(e.share.share, e.share.path, name) : ItemService.Sheet(e.id, name)
}

export function readDocument(e: Embed) {
  return e.share ? FileService.Document(e.share.share, e.share.path) : ItemService.Document(e.id)
}

export function readRendered(e: Embed) {
  return e.share ? FileService.RenderFile(e.share.share, e.share.path) : ItemService.RenderFile(e.id)
}
