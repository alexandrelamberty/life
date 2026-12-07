// State shared by every screen: the route, the sync status, the settings,
// and a counter that moves when the data changes (the screens reload on it).

import { href, parseRoute, type Route } from './route'
import { CollectionService, message, type Collection, type Settings, type SyncStatus } from './api'
import { chooseOf, type ChooseCollection } from './collections'
import { isMobile } from './platform'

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
  chooser: Chooser | null = $state(null)
  /** The menu shows only its icons; kept in the web view's storage. */
  sidebarFolded = $state(readFolded())
  /** The phone's More sheet is open. */
  moreOpen = $state(false)
  /** The hash an edit was opened from: the editor goes back to it (see itemHref). */
  editFrom = ''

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

/**
 * openDraft opens an edit buffer (from Edit, New, EditEvent…) in the
 * editor. An edit open in another program is refused with its name.
 */
export async function openDraft(p: Promise<{ id: string } | null>) {
  try {
    const d = await p
    if (d) {
      if (!location.hash.startsWith('#/edit/')) app.editFrom = location.hash
      go(href('edit', d.id))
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
