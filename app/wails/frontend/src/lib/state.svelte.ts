// State shared by every screen: the route, the sync status, the settings,
// and a counter that moves when the data changes (the screens reload on it).

import { href, itemEditHref, parseRoute, type Route } from './route'
import { CollectionService, message, type Collection, type Settings, type SyncStatus } from './api'
import { chooseOf, type ChooseCollection } from './collections'
import { isMobile } from './platform'
import { ConfirmQueue, type ConfirmOptions, type ConfirmRequest } from './dialog'
import { clamp, hiddenKey, readWidths, storageKey, type ColumnKey, type Panel } from './columns'

/** A pending "which calendar?" question (see withCollection). */
export interface Chooser {
  request: ChooseCollection
  answer: (pick: { collection: Collection; makeDefault: boolean } | null) => void
}

const foldKey = 'life.sidebar.folded'

function readFolded(): boolean {
  try {
    return localStorage.getItem(foldKey) === '1'
  } catch {
    return false
  }
}

function readStored(k: string): string | null {
  try {
    return localStorage.getItem(k)
  } catch {
    return null
  }
}

function writeStored(k: string, v: string) {
  try {
    if (v) localStorage.setItem(k, v)
    else localStorage.removeItem(k)
  } catch {
    // storage unavailable: the choice lasts until the app closes
  }
}

class AppState {
  route: Route = $state(parseRoute(location.hash))
  /** Moves on data:changed and after the app's own writes. */
  version = $state(0)
  status: SyncStatus | null = $state(null)
  settings: Settings | null = $state(null)
  /** A short message at the bottom of the window. */
  notice = $state('')
  noticeError = $state(false)
  searchOpen = $state(false)
  /** The Add bookmark dialog, open with what it starts from (decision 0114). */
  addBookmark: { category?: string; notebook?: string; url?: string; via?: string } | null = $state(null)
  chooser: Chooser | null = $state(null)
  /** The confirmation dialog on screen (see confirmDialog). */
  confirm: ConfirmRequest | null = $state(null)
  /** The menu shows only its icons; kept in the web view's storage. */
  sidebarFolded = $state(readFolded())
  /** Widths of the side columns the user resized (decision 0060); the others keep the stylesheet's. */
  columnWidths: Partial<Record<ColumnKey, number>> = $state(readWidths(readStored))
  /** The list and details columns hidden on the desktop (decision 0060). */
  hiddenPanels: Record<Panel, boolean> = $state({
    list: readStored(hiddenKey('list')) === '1',
    details: readStored(hiddenKey('details')) === '1',
  })
  /** The phone's More sheet is open. */
  moreOpen = $state(false)
  /** The hash an edit was opened from: the editor goes back to it (see itemHref). */
  editFrom = ''
  /** The item being edited in the list and a way to insert at its cursor (the Insert of the Attachments and Links panels). */
  editor: {
    id: string
    insert(refs: string[]): void
    insertLink(ref: string): void
    /** opens the sketch pad; the sketch is attached and inserted at the cursor (decision 0059) */
    sketch(): void
    /** replaces text, such as an attachment ID after a sketch was edited */
    replace(from: string, to: string): void
    /** takes an attachment's references out of the text (it was deleted, decision 0127) */
    unref(attID: string): Promise<void>
  } | null = $state.raw(null)

  private timer: ReturnType<typeof setTimeout> | undefined

  /** mobile: the phone layout (tabs, sheets, the plain editor), decision 0034. */
  get mobile(): boolean {
    return isMobile(this.settings?.platform, navigator.userAgent)
  }

  foldSidebar(folded: boolean) {
    this.sidebarFolded = folded
    try {
      localStorage.setItem(foldKey, folded ? '1' : '')
    } catch {
      // storage unavailable: the choice lasts until the app closes
    }
  }

  /** setColumnWidth keeps a resized column's width on this device; null goes back to the default. */
  setColumnWidth(key: ColumnKey, width: number | null) {
    if (width === null) delete this.columnWidths[key]
    else this.columnWidths[key] = clamp(key, width)
    writeStored(storageKey(key), width === null ? '' : String(this.columnWidths[key]))
  }

  /** togglePanel hides or shows every list (or details) column at once. */
  togglePanel(p: Panel, hidden = !this.hiddenPanels[p]) {
    this.hiddenPanels[p] = hidden
    writeStored(hiddenKey(p), hidden ? '1' : '')
  }

  changed() {
    this.version++
  }

  notify(text: string, error = false) {
    this.notice = text
    this.noticeError = error
    clearTimeout(this.timer)
    this.timer = setTimeout(() => (this.notice = ''), error ? 8000 : 4000)
  }
}

export const app = new AppState()

window.addEventListener('hashchange', () => {
  app.route = parseRoute(location.hash)
})

export function go(hash: string) {
  if (location.hash !== hash) location.hash = hash
  else app.route = parseRoute(hash)
}

/** goReplace shows hash in place of the current page: Back skips the page
 *  left (a shared link's ?add=…, decision 0114). */
export function goReplace(hash: string) {
  history.replaceState(history.state, '', hash)
  app.route = parseRoute(hash)
}

/**
 * openDraft opens an edit buffer (from Edit, New, EditEvent…) in the
 * editor: an item's in the list of its type (decision 0036), an event's,
 * task's, journal entry's or contact's on its own page. An edit open in
 * another program is refused with its name.
 */
export async function openDraft(p: Promise<{ id: string; type?: string; kind?: string; new?: boolean } | null>) {
  try {
    const d = await p
    if (d) {
      if (!location.hash.startsWith('#/edit/')) app.editFrom = location.hash
      go(draftHref(d, app.editFrom))
    }
  } catch (e) {
    if (!(e instanceof Cancelled)) app.notify(message(e), true)
  }
}

/** attempt runs a write, reports its error, and marks the data changed. */
export async function attempt<T>(p: Promise<T>, done?: string): Promise<T | undefined> {
  try {
    const v = await p
    app.changed()
    if (done) app.notify(done)
    return v
  } catch (e) {
    if (!(e instanceof Cancelled)) app.notify(message(e), true)
    return undefined
  }
}

const confirms = new ConfirmQueue((r) => (app.confirm = r))

/**
 * confirmDialog asks a yes/no question in the app's theme and resolves with
 * the answer: true for the confirm button, false for Cancel, Escape or a
 * click beside the dialog. Use it instead of window.confirm (decision 0045).
 */
export function confirmDialog(o: ConfirmOptions): Promise<boolean> {
  return confirms.ask(o)
}

/** Thrown by withCollection when the user closes the chooser. */
export class Cancelled extends Error {
  constructor() {
    super('cancelled')
  }
}

/**
 * withCollection runs a call that creates an event, task, journal entry or
 * contact, first with the slug given ("" = the default). When several
 * collections fit and none is the default, it asks which one (the
 * ChooseCollection dialog), optionally makes it the default, and calls again
 * with its slug. Closing the dialog throws Cancelled.
 */
export async function withCollection<T>(call: (slug: string) => Promise<T>, slug = ''): Promise<T> {
  try {
    return await call(slug)
  } catch (e) {
    const request = chooseOf(e)
    if (!request) throw e
    const pick = await new Promise<{ collection: Collection; makeDefault: boolean } | null>((answer) => {
      app.chooser = { request, answer }
    })
    app.chooser = null
    if (!pick) throw new Cancelled()
    if (pick.makeDefault) await CollectionService.SetDefault(request.purpose, pick.collection.id)
    return call(pick.collection.slug)
  }
}

/** draftHref is where an edit buffer opens; from is the page the edit started on. */
export function draftHref(d: { id: string; type?: string; kind?: string; new?: boolean }, from = ''): string {
  if (!d.kind && d.type) return itemEditHref(d.type, d.id, !!d.new, from)
  return href('edit', d.id)
}
