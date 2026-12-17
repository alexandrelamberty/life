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
  exportToBlob,
  exportToCanvas,
  exportToSvg,
  FONT_FAMILY,
  Footer,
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
import { CARD, canPreview, cardFileId, cardSVG, fileLink, fitPreview, linkedFile, linkedItem, PREVIEW_PIXELS, previewFileId, type BoardFile, type Placement } from './boardcard'
import { boardText, frameOrder, type SceneElement } from './boardscene'

export interface PadOptions {
  /** the drawing to edit: an SVG with an Excalidraw scene, or an old sketch */
  svg?: string
  theme: 'light' | 'dark'
  /** a whiteboard (decision 0089): a click on a file's card or preview opens the file */
  onOpenFile?: (id: string) => void
  /** the whiteboard screen (decision 0108): the board in the new style, see BoardOptions */
  board?: BoardOptions
}

/** The whiteboard screen's canvas (decision 0108). */
export interface BoardOptions {
  /** something on the board changed (not the view or the selection): the screen saves a little later */
  onChange(): void
  /** the view moved or zoomed: the screen moves its dotted grid */
  onScroll(scrollX: number, scrollY: number, zoom: number): void
  /** a click on an element linked to an item (Link to a note…) */
  onOpenItem(id: string): void
  /** the label of the footer's Fit button */
  fitLabel: string
}

/** A sticky note's colours: its fill, as Excalidraw's palette has them. */
export const STICKY_COLORS = ['#ffec99', '#ffc9c9', '#b2f2bb', '#a5d8ff'] as const

/** One picture of an export: a frame, or the whole board. */
export interface ExportPage {
  name: string
  canvas: HTMLCanvasElement
}

export interface Pad {
  /** the drawing as an SVG that shows the picture and carries the scene; null when nothing is drawn (a board always has one) */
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
  /** the words on the board, for search (decision 0108) */
  text(): string
  /** the scene's current version: saving remembers it, so changed() asks about what came after */
  markSaved(): void
  /** the board's frames in Present's order */
  frames(): SceneElement[]
  /** presenting: view mode, no tools, frames clipped without their names */
  present(on: boolean): void
  /** shows a frame filling the view, or the whole board when null */
  show(frame: SceneElement | null): void
  /** fits the whole board in the view */
  fit(): void
  /** reads the canvas's place and size again, after its box moved (Present) */
  refresh(): void
  /** adds a sticky note of fill colour in the middle of the view and selects it */
  addSticky(color: string, text: string): void
  /** how many elements are selected */
  selectedCount(): number
  /** links the selected elements to link; how many it linked */
  linkSelected(link: string): number
  /** the board as a PNG, twice its size */
  png(): Promise<Blob | null>
  /** a picture per frame, or of the whole board without frames, for a PDF */
  pages(): Promise<ExportPage[]>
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

/** A board's look in the new style (decision 0108): clean lines, Nunito, round corners, dark ink. */
const boardStyle = {
  currentItemRoughness: 0,
  currentItemFontFamily: FONT_FAMILY.Nunito,
  currentItemRoundness: 'round',
  currentItemStrokeColor: '#1e1e1e',
}

/** What exports and the saved picture draw the board on: white, as the picture in the text. */
const PAPER = '#ffffff'

export async function mountPad(el: HTMLElement, opts: PadOptions): Promise<Pad> {
  const initial = await scene(opts.svg)
  const board = opts.board
  // The board's own background goes: the screen draws its dotted grid under the canvas.
  if (board) initial.appState = { ...initial.appState, ...boardStyle, viewBackgroundColor: 'transparent' }
  let start = getSceneVersion(initial.elements as never)
  let api: ExcalidrawImperativeAPI | null = null
  let theme = opts.theme
  let presenting = false
  let before: { scrollX: number; scrollY: number; zoom: unknown } | null = null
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
          const item = linkedItem(element.link)
          if (item && board) {
            event.preventDefault()
            board.onOpenItem(item)
            return
          }
          const id = linkedFile(element.link)
          if (!id || !opts.onOpenFile) return
          event.preventDefault()
          opts.onOpenFile(id)
        },
        ...(board
          ? {
              viewModeEnabled: presenting,
              zenModeEnabled: presenting,
              onScrollChange: (x: number, y: number, zoom: { value: number }) => board.onScroll(x, y, zoom.value),
            }
          : {}),
        UIOptions: {
          canvasActions: {
            loadScene: false,
            saveToActiveFile: false,
            saveAsImage: false,
            export: false,
            toggleTheme: null,
            changeViewBackgroundColor: !board,
            clearCanvas: true,
          },
        },
      },
      // The footer's Fit sits by zoom and undo (decision 0108).
      board && !presenting
        ? createElement(
            Footer,
            null,
            createElement(
              'button',
              { className: 'life-fit', type: 'button', title: board.fitLabel, 'aria-label': board.fitLabel, onClick: () => fit() },
              createElement('svg', { width: 16, height: 16, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 2, strokeLinecap: 'round', strokeLinejoin: 'round' },
                createElement('path', { d: 'M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3' }),
              ),
            ),
          )
        : null,
      ),
    )
  render()
  await ready
  /** settled runs then once Excalidraw knows the canvas's size: after Present
   *  moves the board over the window, it learns the new size a few frames later. */
  const settled = (then: () => void, tries = 20) => {
    const st = api?.getAppState()
    if (!st) return
    if (tries > 0 && (Math.abs(st.width - el.clientWidth) > 1 || Math.abs(st.height - el.clientHeight) > 1)) {
      api?.refresh()
      requestAnimationFrame(() => settled(then, tries - 1))
      return
    }
    then()
  }
  const fit = () => settled(() => api?.scrollToContent(undefined, { fitToContent: true, animate: true }))
  // Only what changes the drawing counts, not the view or the selection.
  let seen = start
  const offChange = board
    ? api!.onChange((els) => {
        const v = getSceneVersion(els)
        if (v === seen) return
        seen = v
        board.onChange()
      })
    : () => {}
  if (board) {
    // The board's font loads now, not at the first sticky note (whose
    // label would show in a fallback font until the next redraw).
    document.fonts?.load('20px Nunito').catch(() => {})
    const st = api!.getAppState()
    board.onScroll(st.scrollX, st.scrollY, st.zoom.value)
  }

  /** exportState is the app state an export draws with: on paper, light. */
  const exportState = () => ({ ...api!.getAppState(), exportBackground: true, exportWithDarkMode: false, viewBackgroundColor: board ? PAPER : api!.getAppState().viewBackgroundColor })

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
      // A board saves even when emptied, so its picture follows.
      if (!elements.length && !board) return null
      const svg = await exportToSvg({
        elements,
        appState: { ...exportState(), exportEmbedScene: true },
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
    text() {
      return api ? boardText(api.getSceneElements() as unknown as SceneElement[]) : ''
    },
    markSaved() {
      if (api) start = getSceneVersion(api.getSceneElementsIncludingDeleted())
    },
    frames() {
      return api ? frameOrder(api.getSceneElements() as unknown as SceneElement[]) : []
    },
    present(on) {
      // Leaving gives back the view from before.
      if (on && api) {
        const st = api.getAppState()
        before = { scrollX: st.scrollX, scrollY: st.scrollY, zoom: st.zoom }
      } else if (!on && before) {
        const view = before
        before = null
        setTimeout(() => settled(() => api?.updateScene({ appState: view as never, captureUpdate: CaptureUpdateAction.NEVER })), 0)
      }
      presenting = on
      api?.updateScene({
        appState: { frameRendering: { enabled: true, clip: true, name: !on, outline: !on }, selectedElementIds: {} } as never,
        captureUpdate: CaptureUpdateAction.NEVER,
      })
      render()
    },
    show(frame) {
      if (!api) return
      const target = frame ? (api.getSceneElements().find((e) => e.id === frame.id) ?? undefined) : undefined
      settled(() => api?.scrollToContent(target, { fitToViewport: true, viewportZoomFactor: 0.92, animate: true, duration: 300 }))
    },
    fit() {
      fit()
    },
    refresh() {
      api?.refresh()
    },
    addSticky(color, text) {
      if (!api) return
      const st = api.getAppState()
      const mid = viewportCoordsToSceneCoords({ clientX: st.offsetLeft + st.width / 2, clientY: st.offsetTop + st.height / 2 }, st)
      const made = convertToExcalidrawElements([
        {
          type: 'rectangle',
          x: mid.x - 100,
          y: mid.y - 80,
          width: 200,
          height: 160,
          backgroundColor: color,
          fillStyle: 'solid',
          strokeColor: 'transparent',
          roughness: 0,
          roundness: { type: 3 },
          label: { text, fontFamily: FONT_FAMILY.Nunito, fontSize: 20, textAlign: 'left', verticalAlign: 'top', strokeColor: '#1e1e1e' },
        } as never,
      ]) as unknown as Element[]
      commit([...elements(), ...made], made[0].id)
    },
    selectedCount() {
      if (!api) return 0
      return Object.values(api.getAppState().selectedElementIds as Record<string, boolean>).filter(Boolean).length
    },
    linkSelected(link) {
      if (!api) return 0
      const chosen = api.getAppState().selectedElementIds as Record<string, boolean>
      let n = 0
      const next = elements().map((e) => {
        if (!chosen[e.id] || e.isDeleted) return e
        n++
        return { ...e, link, version: ((e as { version?: number }).version ?? 1) + 1 } as Element
      })
      if (n) commit(next)
      return n
    },
    async png() {
      if (!api || !api.getSceneElements().length) return null
      return exportToBlob({
        elements: api.getSceneElements(),
        appState: exportState(),
        files: api.getFiles(),
        mimeType: 'image/png',
        exportPadding: 24,
        getDimensions: (w: number, h: number) => ({ width: w * 2, height: h * 2, scale: 2 }),
      })
    },
    async pages() {
      if (!api || !api.getSceneElements().length) return []
      const all = api.getSceneElements()
      const frames = frameOrder(all as unknown as SceneElement[])
      const draw = (frame: unknown) =>
        exportToCanvas({ elements: all, appState: exportState(), files: api!.getFiles(), exportPadding: frame ? 0 : 24, exportingFrame: frame as never, maxWidthOrHeight: 2400 })
      if (!frames.length) return [{ name: '', canvas: await draw(null) }]
      const out: ExportPage[] = []
      for (const f of frames) {
        out.push({ name: f.name ?? '', canvas: await draw(all.find((e) => e.id === f.id)) })
      }
      return out
    },
    destroy() {
      offChange()
      root.unmount()
    },
  }
}
