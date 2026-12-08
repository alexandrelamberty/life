// What kind of file an attachment is, for its icon in the text, in the
// embed frames and in the Attachments panel. Pure: FileIcon.svelte maps a
// kind to its Lucide icon.

import { languageOf } from './embed'

export type FileKind = 'image' | 'audio' | 'video' | 'pdf' | 'sheet' | 'code' | 'text' | 'model' | 'archive' | 'document' | 'file'

const archives = new Set([
  'application/zip', 'application/x-zip-compressed', 'application/gzip', 'application/x-gzip', 'application/x-tar',
  'application/x-7z-compressed', 'application/x-rar-compressed', 'application/vnd.rar', 'application/x-bzip2',
  'application/x-xz', 'application/zstd',
])
const sheets = new Set([
  'text/csv', 'text/tab-separated-values', 'application/vnd.ms-excel',
  'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', 'application/vnd.oasis.opendocument.spreadsheet',
])
const documents = new Set([
  'application/msword', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
  'application/vnd.oasis.opendocument.text', 'application/rtf', 'text/rtf', 'application/epub+zip',
])
const models = new Set(['model/stl', 'model/x.stl-binary', 'model/x.stl-ascii', 'application/sla', 'application/vnd.ms-pki.stl'])
const codeTypes = new Set(['application/json', 'application/xml', 'application/yaml', 'application/x-yaml', 'application/toml', 'application/javascript'])

const byExt: Record<string, FileKind> = {
  stl: 'model', obj: 'model', '3mf': 'model', glb: 'model', gltf: 'model',
  zip: 'archive', gz: 'archive', tgz: 'archive', tar: 'archive', '7z': 'archive', rar: 'archive', bz2: 'archive', xz: 'archive', zst: 'archive',
  csv: 'sheet', tsv: 'sheet', xlsx: 'sheet', xls: 'sheet', ods: 'sheet',
  doc: 'document', docx: 'document', odt: 'document', rtf: 'document', epub: 'document',
  md: 'text', markdown: 'text', txt: 'text', pdf: 'pdf',
}

/** fileKind is the kind of a file from its media type, else its name. */
export function fileKind(mime: string, name: string): FileKind {
  const mt = mime.split(';')[0].trim().toLowerCase()
  const ext = name.includes('.') ? name.slice(name.lastIndexOf('.') + 1).toLowerCase() : ''
  const generic = mt === '' || mt === 'application/octet-stream' || mt === 'text/plain'
  if (generic && byExt[ext]) return byExt[ext]
  if (mt === 'image/svg+xml') return 'image'
  if (mt.startsWith('image/')) return 'image'
  if (mt.startsWith('audio/')) return 'audio'
  if (mt.startsWith('video/')) return 'video'
  if (mt === 'application/pdf') return 'pdf'
  if (sheets.has(mt)) return 'sheet'
  if (models.has(mt) || mt.startsWith('model/')) return 'model'
  if (archives.has(mt)) return 'archive'
  if (documents.has(mt)) return 'document'
  if (codeTypes.has(mt) || languageOf(name) !== '') return 'code'
  if (mt.startsWith('text/')) return 'text'
  return byExt[ext] ?? 'file'
}
