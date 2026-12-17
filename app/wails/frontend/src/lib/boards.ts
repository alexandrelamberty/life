// Whiteboards (decisions 0089, 0108): notes marked board: true, drawn on
// the Whiteboards screen (#/boards/<id>) with their files. openBoard and
// newBoard go there; the screen reads the board's picture (the board.svg
// attachment, with the Excalidraw scene in it) and saves it in its place.
import { t } from './i18n.svelte'
import { ItemService, UI, message } from './api'
import { attachmentSrc } from './embeds/embed'
import { bytesBase64 } from './pdf'
import { href } from './route'
import { app, go } from './state.svelte'

/** openBoard shows a whiteboard on its screen. */
export function openBoard(id: string): void {
  go(href('boards', id))
}

/** newBoard makes a whiteboard in notebook ("" = the default) and opens it. */
export async function newBoard(notebook = ''): Promise<void> {
  try {
    const b = await ItemService.NewBoard('', notebook)
    if (!b) return
    app.changed()
    openBoard(b.id)
  } catch (e) {
    app.notify(message(e), true)
  }
}

/** boardSVG reads a whiteboard's picture, or undefined before its first save. */
export async function boardSVG(id: string): Promise<string | undefined> {
  const pic = await ItemService.BoardPicture(id)
  if (!pic) return undefined
  const r = await fetch(attachmentSrc(pic.id))
  if (!r.ok) throw new Error(t('err.read_board'))
  return r.text()
}

/**
 * saveExport hands a board's export to the user: a save dialog on the
 * desktop; on the phone, which has none, the file is attached to the board
 * (decision 0108). It reports what happened, or null when cancelled.
 */
export async function saveExport(boardId: string, name: string, data: Uint8Array): Promise<string | null> {
  const b64 = bytesBase64(data)
  if (app.mobile) {
    await ItemService.AttachData(boardId, name, b64, false)
    app.changed()
    return t('board.export.attached', { name })
  }
  return (await UI.SaveData(name, b64)) ? t('board.export.saved', { name }) : null
}
