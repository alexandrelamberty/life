// The drawing pad's canvas (decision 0088): Excalidraw, a React component,
// mounted into an element of the Svelte pad. This module is imported only
// when the pad opens, so Excalidraw and React (about 2 MB) load then.

import { createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { Excalidraw, exportToSvg, getSceneVersion, loadFromBlob, restoreElements } from '@excalidraw/excalidraw'
import type { ExcalidrawImperativeAPI } from '@excalidraw/excalidraw/types'
import '@excalidraw/excalidraw/index.css'
import { fromSVG, isDrawingSVG, sketchElements, swapFonts } from './sketch'

export interface PadOptions {
  /** the drawing to edit: an SVG with an Excalidraw scene, or an old sketch */
  svg?: string
  theme: 'light' | 'dark'
}

export interface Pad {
  /** the drawing as an SVG that shows the picture and carries the scene; null when nothing is drawn */
  svg(): Promise<string | null>
  /** something was drawn, moved or deleted since it opened */
  changed(): boolean
  setTheme(theme: 'light' | 'dark'): void
  destroy(): void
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
  return {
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
