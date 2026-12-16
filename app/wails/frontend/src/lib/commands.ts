// The palette's commands (decision 0048): what Ctrl+K and the command
// palette window can do besides search. Each runs through a Ctx, which
// hides where the palette is: in the main window a route is a page here; in
// the palette window it shows the main window there.
import { ItemService, JournalService, SettingsService, SyncService, UI, type Settings } from './api'
import { newBoard } from './boards'
import { isoDate } from './dates'
import { href, itemTypes } from './route'
import { app, withCollection } from './state.svelte'
import { applyTheme } from './theme'

export interface Ctx {
  /** in the command palette window, not the main window's Ctrl+K */
  quick: boolean
  /** the desktop app (quick windows, tray); false on the phone */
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
  group: 'Go to' | 'New' | 'Sync' | 'Window' | 'View'
  /** other words it is found by */
  keywords?: string
  /** whether it is offered (default: always) */
  when?: (c: Ctx) => boolean
  run: (c: Ctx) => unknown
}

const plural: Record<string, string> = { memo: 'Memos', note: 'Notes', project: 'Projects', idea: 'Ideas', article: 'Articles' }
const single = (t: string) => t[0].toUpperCase() + t.slice(1)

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
  const settingsPages: [string, string, ((c: Ctx) => boolean)?][] = [
    ['sync', 'Sync'],
    ['appearance', 'Appearance'],
    ['notifications', 'Notifications'],
    ['spelling', 'Spelling', (c) => !c.settings?.platform?.mobile],
    ['collections', 'Collections'],
    ['tasks', 'Tasks'],
    ['import', 'Import', (c) => !!c.settings?.platform?.import_folder],
    ['website', 'Website', (c) => !!c.settings?.platform?.website],
    ['config', 'Configuration'],
    ['logs', 'Logs'],
    ['about', 'About'],
  ]
  return [
    { id: 'go.today', title: 'Today', group: 'Go to', keywords: 'home agenda', run: (c) => c.open(href('today')) },
    // In the palette window a type's list is the quick list (decision 0047).
    ...itemTypes.map(
      (t): Command => ({
        id: `go.${t}`,
        title: plural[t],
        group: 'Go to',
        keywords: 'list',
        run: (c) => (c.quick ? UI.Quick('list', t) : c.open(href('items', t))),
      }),
    ),
    { id: 'go.boards', title: 'Whiteboards', group: 'Go to', keywords: 'list board drawing', run: (c) => c.open(href('items', 'board')) },
    { id: 'go.items', title: 'All items', group: 'Go to', run: (c) => c.open(href('items')) },
    { id: 'go.tasks', title: 'Tasks', group: 'Go to', keywords: 'todo', run: (c) => c.open(href('tasks')) },
    { id: 'go.calendar.day', title: 'Calendar: day', group: 'Go to', keywords: 'agenda events', run: (c) => c.open(href('calendar', 'day')) },
    { id: 'go.calendar.week', title: 'Calendar: week', group: 'Go to', keywords: 'agenda events', run: (c) => c.open(href('calendar', 'week')) },
    { id: 'go.calendar.month', title: 'Calendar: month', group: 'Go to', keywords: 'agenda events', run: (c) => c.open(href('calendar', 'month')) },
    { id: 'go.journal', title: 'Journal', group: 'Go to', keywords: 'diary', run: (c) => c.open(href('journal')) },
    { id: 'go.contacts', title: 'Contacts', group: 'Go to', keywords: 'people address', run: (c) => c.open(href('contacts')) },
    { id: 'go.conflicts', title: 'Conflicts', group: 'Go to', keywords: 'sync merge', run: (c) => c.open(href('conflicts')) },
    ...settingsPages.map(
      ([id, label, when]): Command => ({
        id: `go.settings.${id}`,
        title: `Settings: ${label}`,
        group: 'Go to',
        keywords: 'preferences options',
        when,
        run: (c) => c.open(href('settings', id)),
      }),
    ),

    // A memo and a task are quick to write: quick capture on the desktop.
    {
      id: 'new.memo',
      title: 'Memo',
      group: 'New',
      keywords: 'create capture jot item',
      run: (c) => (c.desktop ? UI.Quick('capture', 'memo') : c.draft(ItemService.New('memo', ''))),
    },
    {
      id: 'new.task',
      title: 'Task',
      group: 'New',
      keywords: 'create todo add',
      run: (c) => (c.desktop ? UI.Quick('capture', 'task') : c.open(href('tasks'))),
    },
    // While an item is edited in this window: a drawing at the cursor (decision 0059).
    {
      id: 'new.sketch',
      title: 'Sketch',
      group: 'New',
      keywords: 'draw drawing pen paint',
      when: (c) => !c.quick && !!app.editor,
      run: () => app.editor?.sketch(),
    },
    ...itemTypes
      .filter((t) => t !== 'memo')
      .map((t): Command => ({ id: `new.${t}`, title: single(t), group: 'New', keywords: 'create write item', run: (c) => c.draft(ItemService.New(t, '')) })),
    // A whiteboard opens in this window's drawing pad (decision 0089).
    { id: 'new.board', title: 'Whiteboard', group: 'New', keywords: 'create board draw', when: mainWindow, run: () => newBoard() },
    {
      id: 'new.event',
      title: 'Event',
      group: 'New',
      keywords: 'create appointment meeting calendar',
      run: (c) => c.open(href('event', 'new') + `?date=${today()}`),
    },
    {
      id: 'new.journal',
      title: 'Journal entry for today',
      group: 'New',
      keywords: 'create diary write',
      run: (c) => c.draft(withCollection((j) => JournalService.New(today(), j))),
    },
    { id: 'new.contact', title: 'Contact', group: 'New', keywords: 'create person', run: (c) => c.open(href('contacts', 'new')) },

    { id: 'sync.now', title: 'Sync now', group: 'Sync', run: () => void SyncService.SyncNow(false) },
    { id: 'sync.full', title: 'Full sync', group: 'Sync', keywords: 'snapshot resync', run: () => void SyncService.SyncNow(true) },

    { id: 'win.capture', title: 'Quick capture', group: 'Window', keywords: 'memo jot', when: desktop, run: () => UI.Quick('capture', '') },
    // Go to → Memos… is the quick list already in the palette window.
    ...itemTypes.map(
      (t): Command => ({
        id: `win.list.${t}`,
        title: `Quick list: ${plural[t]}`,
        group: 'Window',
        when: (c) => c.desktop && mainWindow(c),
        run: () => UI.Quick('list', t),
      }),
    ),
    { id: 'win.main', title: 'Open Life', group: 'Window', keywords: 'main window show', when: (c) => c.quick, run: (c) => c.open('') },

    ...['system', 'light', 'dark'].map(
      // The main window's only: it applies the theme to the window it runs in.
      (t): Command => ({
        id: `view.theme.${t}`,
        title: `Theme: ${t}`,
        group: 'View',
        keywords: 'appearance colours dark mode',
        when: mainWindow,
        run: (c) => setTheme(c, t),
      }),
    ),
    {
      id: 'view.fold',
      title: 'Fold or unfold the menu',
      group: 'View',
      keywords: 'sidebar collapse expand',
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.foldSidebar(!app.sidebarFolded),
    },
    // The side columns of the list screens (decision 0060).
    {
      id: 'view.panel.list',
      title: 'Hide or show the list column',
      group: 'View',
      keywords: 'panel sidebar left collapse expand focus',
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.togglePanel('list'),
    },
    {
      id: 'view.panel.details',
      title: 'Hide or show the details column',
      group: 'View',
      keywords: 'panel properties right collapse expand focus',
      when: (c) => c.desktop && mainWindow(c),
      run: () => app.togglePanel('details'),
    },
  ]
}

/** offered is the commands that apply where the palette runs. */
export function offered(c: Ctx): Command[] {
  return commands().filter((x) => !x.when || x.when(c))
}
