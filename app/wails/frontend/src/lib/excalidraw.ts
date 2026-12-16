// The drawing pad's canvas (decision 0088): Excalidraw, a React component,
// mounted into an element of the Svelte pad. This module is imported only
// when the pad opens, so Excalidraw and React (about 2 MB) load then.

import { t } from './i18n.svelte'
import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import {
  CaptureUpdateAction,
  convertToExcalidrawElements,
  Excalidraw,
  exportToSvg,
  getSceneVersion,
  loadFromBlob,
  restoreElements,
  viewportCoordsToSceneCoords,
} from '@excalidraw/excalidraw'
import type { ExcalidrawImperativeAPI } from '@excalidraw/excalidraw/types'
import '@excalidraw/excalidraw/index.css'
import { fromSVG, isDrawingSVG, sketchElements, swapFonts } from './sketch'
import { utf8Base64 } from './sketchpad.svelte'
import { attachmentSrc } from './embeds/embed'
import { CARD, canPreview, cardFileId, cardSVG, fileLink, fitPreview, linkedFile, PREVIEW_PIXELS, previewFileId, type BoardFile, type Placement } from './boardcard'

export interface PadOptions {
  /** the drawing to edit: an SVG with an Excalidraw scene, or an old sketch */
  svg?: string
  theme: 'light' | 'dark'
  /** a whiteboard (decision 0089): a click on a file's card or preview opens the file */
  onOpenFile?: (id: string) => void
}

export interface Pad {
  /** the drawing as an SVG that shows the picture and carries the scene; null when nothing is drawn */
  svg(): Promise<string | null>
  /** something was drawn, moved or deleted since it opened */
  changed(): boolean
  setTheme(theme: 'light' | 'dark'): void
  /** places a file of the board in the middle of the view, as a card or a preview */
  place(f: BoardFile, how: Placement): Promise<void>
  /** switches the selected files between card and preview; the files of the board by ID */
  switchSelected(files: Map<string, BoardFile>): Promise<number>
  /** the board's files the selection holds */
  selectedFiles(): string[]
  destroy(): void
}

type Element = { id: string; type: string; x: number; y: number; width: number; height: number; link?: string | null; fileId?: string | null; isDeleted?: boolean; customData?: Record<string, unknown> }

/** previewData is a picture made smaller for the board, as a data URL. */
async function previewData(f: BoardFile): Promise<{ url: string; mime: string; width: number; height: number }> {
  const res = await fetch(attachmentSrc(f.id))
  if (!res.ok) throw new Error(t('err.read_name', { name: f.name }))
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  try {
    const img = new Image()
    img.src = url
    await img.decode()
    const w = img.naturalWidth || 800
    const h = img.naturalHeight || 600
    const k = Math.min(1, PREVIEW_PIXELS / Math.max(w, h))
    const c = document.createElement('canvas')
    c.width = Math.max(1, Math.round(w * k))
    c.height = Math.max(1, Math.round(h * k))
    const ctx = c.getContext('2d')
    if (!ctx) throw new Error(t('err.draw_picture'))
    // PNG keeps transparency; a photo is smaller as JPEG.
    const mime = f.mime === 'image/jpeg' ? 'image/jpeg' : 'image/png'
    if (mime === 'image/jpeg') {
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, c.width, c.height)
    }
    ctx.drawImage(img, 0, 0, c.width, c.height)
    return { url: c.toDataURL(mime, 0.85), mime, width: w, height: h }
  } finally {
    URL.revokeObjectURL(url)
  }
}

// The fonts come from the app (vite.config.ts), never from a CDN.
;(window as unknown as { EXCALIDRAW_ASSET_PATH: string }).EXCALIDRAW_ASSET_PATH = '/'

type Scene = { elements: readonly unknown[]; appState?: Record<string, unknown>; files?: Record<string, unknown> }

/** scene reads what the pad opens with. */
async function scene(svg: string | undefined): Promise<Scene> {
  if (svg && isDrawingSVG(svg)) {
    const d = await loadFromBlob(new Blob([svg], { type: 'image/svg+xml' }), null, null)
    return { elements: d.elements, appState: { viewBackgroundColor: d.appState.viewBackgroundColor }, files: d.files }
  }
  const sk = svg ? fromSVG(svg) : null
  if (sk) {
    return { elements: restoreElements(sketchElements(sk) as never, null), appState: { viewBackgroundColor: sk.background } }
  }
  return { elements: [], appState: { viewBackgroundColor: '#ffffff' } }
}

export async function mountPad(el: HTMLElement, opts: PadOptions): Promise<Pad> {
  const initial = await scene(opts.svg)
  const start = getSceneVersion(initial.elements as never)
  let api: ExcalidrawImperativeAPI | null = null
  let theme = opts.theme
  let resolveReady = () => {}
  const ready = new Promise<void>((resolve) => (resolveReady = resolve))
  const root = createRoot(el)
  const render = () =>
    root.render(
      createElement(Excalidraw, {
        initialData: { ...initial, scrollToContent: true } as never,
        excalidrawAPI: (a: ExcalidrawImperativeAPI) => {
          api = a
          resolveReady()
        },
        theme,
        langCode: 'en',
        aiEnabled: false,
        autoFocus: true,
        handleKeyboardGlobally: false,
        // A file's link opens the file here, not as a web address.
        onLinkOpen: (element: { link?: string | null }, event: { preventDefault(): void }) => {
          const id = linkedFile(element.link)
          if (!id || !opts.onOpenFile) return
          event.preventDefault()
          opts.onOpenFile(id)
        },
        UIOptions: {
          canvasActions: {
            loadScene: false,
            saveToActiveFile: false,
            saveAsImage: false,
            export: false,
            toggleTheme: null,
            changeViewBackgroundColor: true,
            clearCanvas: true,
          },
        },
      }),
    )
  render()
  await ready

  const elements = () => (api ? (api.getSceneElementsIncludingDeleted() as unknown as Element[]) : [])

  /** images makes a file's card or preview image, added to the drawing's files; its size on the board */
  async function image(f: BoardFile, how: Placement): Promise<{ fileId: string; width: number; height: number }> {
    if (how === 'preview' && canPreview(f)) {
      const p = await previewData(f)
      api?.addFiles([{ id: previewFileId(f.id), dataURL: p.url, mimeType: p.mime, created: Date.now() } as never])
      return { fileId: previewFileId(f.id), ...fitPreview(p.width, p.height) }
    }
    const url = 'data:image/svg+xml;base64,' + utf8Base64(cardSVG(f))
    api?.addFiles([{ id: cardFileId(f.id), dataURL: url, mimeType: 'image/svg+xml', created: Date.now() } as never])
    return { fileId: cardFileId(f.id), ...CARD }
  }

  function commit(next: Element[], select?: string) {
    api?.updateScene({
      elements: next as never,
      ...(select ? { appState: { selectedElementIds: { [select]: true } } as never } : {}),
      captureUpdate: CaptureUpdateAction.IMMEDIATELY,
    })
  }

  return {
    async place(f, how) {
      if (!api) return
      const st = api.getAppState()
      const mid = viewportCoordsToSceneCoords({ clientX: st.offsetLeft + st.width / 2, clientY: st.offsetTop + st.height / 2 }, st)
      const img = await image(f, how)
      // Each new file a little lower and to the right of the one before, so they do not hide each other.
      const n = elements().filter((e) => !e.isDeleted && linkedFile(e.link)).length % 6
      const [el] = convertToExcalidrawElements([
        { type: 'image', fileId: img.fileId, x: mid.x - img.width / 2 + n * 24, y: mid.y - img.height / 2 + n * 24, width: img.width, height: img.height } as never,
      ]) as unknown as Element[]
      const placed = { ...el, status: 'saved', link: fileLink(f.id), customData: { placement: how === 'preview' && canPreview(f) ? 'preview' : 'card' } }
      commit([...elements(), placed], placed.id)
    },
    async switchSelected(files) {
      if (!api) return 0
      const chosen = api.getAppState().selectedElementIds as Record<string, boolean>
      let n = 0
      const next: Element[] = []
      for (const e of elements()) {
        const id = linkedFile(e.link)
        const f = id ? files.get(id) : undefined
        if (!chosen[e.id] || !f || e.isDeleted || e.type !== 'image') {
          next.push(e)
          continue
        }
        const now: Placement = e.customData?.placement === 'preview' ? 'preview' : 'card'
        const want: Placement = now === 'preview' ? 'card' : 'preview'
        if (want === 'preview' && !canPreview(f)) {
          next.push(e)
          continue
        }
        const img = await image(f, want)
        // Keep the middle where it was.
        const x = e.x + e.width / 2 - img.width / 2
        const y = e.y + e.height / 2 - img.height / 2
        next.push({ ...e, fileId: img.fileId, x, y, width: img.width, height: img.height, customData: { ...e.customData, placement: want } })
        n++
      }
      if (n) commit(next.map((e) => ({ ...e, version: ((e as { version?: number }).version ?? 1) + 1 }) as Element))
      return n
    },
    selectedFiles() {
      if (!api) return []
      const chosen = api.getAppState().selectedElementIds as Record<string, boolean>
      return elements()
        .filter((e) => chosen[e.id] && !e.isDeleted)
        .map((e) => linkedFile(e.link))
        .filter((id): id is string => !!id)
    },
    async svg() {
      if (!api) return null
      const elements = api.getSceneElements()
      if (!elements.length) return null
      const svg = await exportToSvg({
        elements,
        appState: { ...api.getAppState(), exportBackground: true, exportEmbedScene: true, exportWithDarkMode: false },
        files: api.getFiles(),
        exportPadding: 16,
      })
      return swapFonts(new XMLSerializer().serializeToString(svg))
    },
    changed() {
      return !!api && getSceneVersion(api.getSceneElementsIncludingDeleted()) !== start
    },
    setTheme(t) {
      theme = t
      render()
    },
    destroy() {
      root.unmount()
    },
  }
}
