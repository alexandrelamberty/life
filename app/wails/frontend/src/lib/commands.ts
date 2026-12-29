// The palette's commands (decision 0048): what Ctrl+K and the command
// palette window can do besides search. Each runs through a Ctx, which
// hides where the palette is: in the main window a route is a page here; in
// the palette window it shows the main window there.
import { t, typeName, typesName, type Key } from './i18n.svelte'
import { ItemService, JournalService, SettingsService, SyncService, UI, type Settings } from './api'
import { newBoard } from './boards'
import { isoDate } from './dates'
import { href, itemTypes } from './route'
import { app, withCollection } from './state.svelte'
import { applyTheme } from './theme'

export interface Ctx {
  /** in the command palette window, not the main window's Ctrl+K */
  quick: boolean
  /** the desktop app (quick windows); false on the phone */
  desktop: boolean
  settings: Settings | null
  /** show a page (a hash route) */
  open(route: string): Promise<unknown> | void
  /** open an edit buffer in the editor */
  draft(p: Promise<{ id: string; type?: string; kind?: string; new?: boolean } | null>): Promise<unknown>
}

export interface Command {
  id: string
  title: string
  /** the group's name, translated: Go to, New, Sync, Window, View */
  group: string
  /** other words it is found by */
  keywords?: string
  /** whether it is offered (default: always) */
  when?: (c: Ctx) => boolean
  run: (c: Ctx) => unknown
}

const desktop = (c: Ctx) => c.desktop
const mainWindow = (c: Ctx) => !c.quick

async function setTheme(c: Ctx, theme: string) {
  const s = c.settings ?? (await SettingsService.Get())
  if (!s) return
  await SettingsService.SetPrefs({ ...s.prefs, theme })
  s.prefs.theme = theme
  applyTheme(theme)
}

/** commands lists every command, in the order the palette shows them with no query. */
export function commands(): Command[] {
  const today = () => isoDate(new Date())
  const go = t('commands.group.go')
  const nu = t('commands.group.new')
  const sync = t('commands.group.sync')
  const win = t('commands.group.window')
  const view = t('commands.group.view')
  const settingsPages: [string, string, ((c: Ctx) => boolean)?][] = [
    ['sync', t('settings.page.sync')],
    ['appearance', t('settings.page.appearance')],
    ['notifications', t('settings.page.notifications')],
    ['editor', t('settings.page.editor'), (c) => !c.settings?.platform?.mobile],
    ['collections', t('settings.page.collections')],
    ['tasks', t('settings.page.tasks')],
    ['import', t('settings.page.import'), (c) => !!c.settings?.platform?.import_folder],
    ['website', t('settings.page.website'), (c) => !!c.settings?.platform?.website],
    ['config', t('settings.page.config')],
    ['logs', t('settings.page.logs')],
    ['about', t('settings.page.about')],
  ]
  return [
    { id: 'go.today', title: t('commands.today'), group: go, keywords: t('commands.today.keywords'), run: (c) => c.open(href('today')) },
    // In the palette window a type's list is the quick list (decision 0047).
    ...itemTypes.map(
      (ty): Command => ({
        id: `go.${ty}`,
        title: typesName(ty),
        group: go,
        keywords: t('commands.list.keywords'),
        run: (c) => (c.quick ? UI.Quick('list', ty) : c.open(href('items', ty))),
      }),
    ),
    { id: 'go.boards', title: typesName('board'), group: go, keywords: t('commands.boards.keywords'), run: (c) => c.open(href('boards')) },
    { id: 'go.items', title: t('commands.all_items'), group: go, run: (c) => c.open(href('items')) },
    { id: 'go.tasks', title: typesName('task'), group: go, keywords: t('commands.tasks.keywords'), run: (c) => c.open(href('tasks')) },
    { id: 'go.calendar.day', title: t('commands.calendar.day'), group: go, keywords: t('commands.calendar.keywords'), run: (c) => c.open(href('calendar', 'day')) },
    { id: 'go.calendar.week', title: t('commands.calendar.week'), group: go, keywords: t('commands.calendar.keywords'), run: (c) => c.open(href('calendar', 'week')) },
    { id: 'go.calendar.month', title: t('commands.calendar.month'), group: go, keywords: t('commands.calendar.keywords'), run: (c) => c.open(href('calendar', 'month')) },
    { id: 'go.journal', title: t('commands.journal'), group: go, keywords: t('commands.journal.keywords'), run: (c) => c.open(href('journal')) },
    { id: 'go.contacts', title: typesName('contact'), group: go, keywords: t('commands.contacts.keywords'), run: (c) => c.open(href('contacts')) },
    { id: 'go.conflicts', title: t('commands.conflicts'), group: go, keywords: t('commands.conflicts.keywords'), run: (c) => c.open(href('conflicts')) },
    ...settingsPages.map(
      ([id, label, when]): Command => ({
        id: `go.settings.${id}`,
        title: t('commands.settings', { page: label }),
        group: go,
        keywords: t('commands.settings.keywords'),
        when,
        run: (c) => c.open(href('settings', id)),
      }),
    ),

    // A memo and a task are quick to write: quick capture on the desktop.
    {
      id: 'new.memo',
      title: typeName('memo'),
      group: nu,
      keywords: t('commands.new.memo.keywords'),
      run: (c) => (c.desktop ? UI.Quick('capture', 'memo') : c.draft(ItemService.New('memo', ''))),
    },
    {
      id: 'new.task',
      title: typeName('task'),
      group: nu,
      keywords: t('commands.new.task.keywords'),
      run: (c) => (c.desktop ? UI.Quick('capture', 'task') : c.open(href('tasks'))),
    },
    // While an item is edited in this window: a drawing at the cursor (decision 0059).
    {
      id: 'new.sketch',
      title: t('commands.sketch'),
      group: nu,
      keywords: t('commands.sketch.keywords'),
      when: (c) => !c.quick && !!app.editor,
      run: () => app.editor?.sketch(),
    },
    ...itemTypes
      .filter((ty) => ty !== 'memo')
      .map((ty): Command => ({
        id: `new.${ty}`,
        title: typeName(ty),
        group: nu,
        keywords: t('commands.new.keywords'),
        run: (c) => c.draft(ItemService.New(ty, '')),
      })),
    // A whiteboard opens on this window's Whiteboards screen (decision 0108).
    { id: 'new.board', title: typeName('board'), group: nu, keywords: t('commands.new.board.keywords'), when: mainWindow, run: () => newBoard() },
    {
      id: 'new.event',
      title: typeName('event'),
      group: nu,
      keywords: t('commands.new.event.keywords'),
      run: (c) => c.open(href('event', 'new') + `?date=${today()}`),
    },
    {
      id: 'new.journal',
      title: t('commands.new.journal'),
      group: nu,
      keywords: t('commands.new.journal.keywords'),
      run: (c) => c.draft(withCollection((j) => JournalService.New(today(), j))),
    },
    { id: 'new.contact', title: typeName('contact'), group: nu, keywords: t('commands.new.contact.keywords'), run: (c) => c.open(href('contacts', 'new')) },

    { id: 'sync.now', title: t('commands.sync.now'), group: sync, run: () => void SyncService.SyncNow(false) },
    { id: 'sync.full', title: t('commands.sync.full'), group: sync, keywords: t('commands.sync.full.keywords'), run: () => void SyncService.SyncNow(true) },

    { id: 'win.capture', title: t('commands.capture'), group: win, keywords: t('commands.capture.keywords'), when: desktop, run: () => UI.Quick('capture', '') },
    // Go to → Memos… is the quick list already in the palette window.
    ...itemTypes.map(
      (ty): Command => ({
        id: `win.list.${ty}`,
        title: t('commands.quick_list', { type: typesName(ty) }),
        group: win,
        when: (c) => c.desktop && mainWindow(c),
        run: () => UI.Quick('list', ty),
      }),
    ),
    { id: 'win.main', title: t('commands.open_life'), group: win, keywords: t('commands.open_life.keywords'), when: (c) => c.quick, run: (c) => c.open('') },
    // Closing the window leaves Life running (decision 0142).
    { id: 'win.quit', title: t('commands.quit'), group: win, keywords: t('commands.quit.keywords'), when: desktop, run: () => UI.Quit() },

    ...['system', 'light', 'dark'].map(
      // The main window's only: it applies the theme to the window it runs in.
      // i18n: theme.*
      (th): Command => ({
        id: `view.theme.${th}`,
        title: t('commands.theme', { theme: t(`theme.${th}` as Key) }),
        group: view,
        keywords: t('commands.theme.keywords'),
        when: mainWindow,
        run: (c) => setTheme(c, th),
      }),
    ),
    {
      id: 'view.fold',
      title: t('commands.fold'),
      group: view,
      keywords: t('commands.fold.keywords'),
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.foldSidebar(!app.sidebarFolded),
    },
    // The side columns of the list screens (decision 0060).
    {
      id: 'view.panel.list',
      title: t('commands.panel.list'),
      group: view,
      keywords: t('commands.panel.list.keywords'),
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.togglePanel('list'),
    },
    {
      id: 'view.panel.details',
      title: t('commands.panel.details'),
      group: view,
      keywords: t('commands.panel.details.keywords'),
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.togglePanel('details'),
    },
  ]
}

/** offered is the commands that apply where the palette runs. */
export function offered(c: Ctx): Command[] {
  return commands().filter((x) => !x.when || x.when(c))
}
