// Whiteboards (decision 0089): notes marked board: true, drawn in the
// drawing pad with their files. openBoard opens one: its picture (the
// board.svg attachment, with the Excalidraw scene in it) is read and handed
// to the pad, and saving stores the new picture in its place.
import { t } from './i18n.svelte'
import { ItemService, message } from './api'
import { itemHref } from './route'
import { attachmentSrc } from './embeds/embed'
import { openSketch, utf8Base64 } from './sketchpad.svelte'
import { app, go } from './state.svelte'

export async function openBoard(id: string): Promise<void> {
  const pic = await ItemService.BoardPicture(id)
  let svg: string | undefined
  if (pic) {
    const r = await fetch(attachmentSrc(pic.id))
    if (!r.ok) throw new Error(t('err.read_board'))
    svg = await r.text()
  }
  openSketch({
    svg,
    board: { id },
    save: async (out) => {
      await ItemService.SaveBoard(id, utf8Base64(out))
      app.changed()
    },
  })
}

/** newBoard makes a whiteboard in notebook ("" = the default), shows it in the Whiteboards list and opens it. */
export async function newBoard(notebook = ''): Promise<void> {
  try {
    const b = await ItemService.NewBoard('', notebook)
    if (!b) return
    app.changed()
    go(itemHref('board', b.id))
    await openBoard(b.id)
  } catch (e) {
    app.notify(message(e), true)
  }
}
