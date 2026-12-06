// State shared by every screen: the route, the sync status, the settings,
// and a counter that moves when the data changes (the screens reload on it).

import { href, parseRoute, type Route } from './route'
import { message, type Settings, type SyncStatus } from './api'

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

  private timer: ReturnType<typeof setTimeout> | undefined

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
    if (d) go(href('edit', d.id))
  } catch (e) {
    app.notify(message(e), true)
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
    app.notify(message(e), true)
    return undefined
  }
}
