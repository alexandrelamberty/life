<script lang="ts">
  // The Bookmarks screen (decision 0119, in place of the item list of
  // decision 0114). The left pane has the views that do the chores, the
  // folders as a tree (a drop target) and the top tags. The library shows a
  // folder or a view as a table, cards or folders: the folder's path as the
  // title, one search for titles, addresses, notes and #tags (a pasted
  // address offers to add it), filter chips, a sort; a row opens in place,
  // Ctrl and Shift select, and a bar acts on the selection. Unsorted opens
  // triage (#/bookmarks/triage). Links are checked in the background on the
  // desktop; what they found shows in the rows and in Broken links. The
  // phone shows one pane at a time.
  import Archive from '@lucide/svelte/icons/archive'
  import ArrowUpDown from '@lucide/svelte/icons/arrow-up-down'
  import Check from '@lucide/svelte/icons/check'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Clock from '@lucide/svelte/icons/clock'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import FileInput from '@lucide/svelte/icons/file-input'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import List from '@lucide/svelte/icons/list'
  import Pencil from '@lucide/svelte/icons/pencil'
  import PanelRightClose from '@lucide/svelte/icons/panel-right-close'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Search from '@lucide/svelte/icons/search'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Tag from '@lucide/svelte/icons/tag'
  import Trash from '@lucide/svelte/icons/trash'
  import Upload from '@lucide/svelte/icons/upload'
  import X from '@lucide/svelte/icons/x'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import WebPreview from '../components/bookmarks/WebPreview.svelte'
  import Favicon from '../components/ui/Favicon.svelte'
  import PromptDialog from '../components/PromptDialog.svelte'
  import BookmarkCards from '../components/bookmarks/BookmarkCards.svelte'
  import BookmarkDetail from '../components/bookmarks/BookmarkDetail.svelte'
  import BookmarkFolders from '../components/bookmarks/BookmarkFolders.svelte'
  import BookmarkTable from '../components/bookmarks/BookmarkTable.svelte'
  import BookmarkTriage from '../components/bookmarks/BookmarkTriage.svelte'
  import BookmarksSide from '../components/bookmarks/BookmarksSide.svelte'
  import BrowserSyncDialog from '../components/bookmarks/BrowserSyncDialog.svelte'
  import ImportBookmarksDialog from '../components/bookmarks/ImportBookmarksDialog.svelte'
  import LibraryViewDialog from '../components/bookmarks/LibraryViewDialog.svelte'
  import EmptyState from '../components/ui/EmptyState.svelte'
  import {
    BookmarkService,
    ItemService,
    UI,
    events,
    message,
    on,
    type BookmarkDetail as Detail,
    type BookmarkQuery,
    type BookmarkRow,
    type BookmarksOverview,
    type CategoryNode,
    type LinkChecks,
  } from '../lib/api'
  import {
    bookmarkAdded,
    bookmarksHref,
    bookmarksPane,
    bookmarksPlace,
    crumbPaths,
    folderPath,
    isLiftedRoot,
    liftRoots,
    shownFolder,
    shownFolders,
    looksLikeURL,
    readLayout,
    readSwitch,
    select,
    sharedURL,
    writeLayout,
    type BookmarkSort,
    type BookmarksLayout,
    type BookmarksPlace,
  } from '../lib/bookmarks'
  import { showList } from '../lib/columns'
  import { setLibraryView } from '../lib/libraryview.svelte'
  import { debounce } from '../lib/debounce'
  import { movedPath } from '../lib/folderdrag'
  import { mayMove } from '../lib/foldermerge'
  import { t } from '../lib/i18n.svelte'
  import { bytesBase64 } from '../lib/pdf'
  import { app, attempt, confirmDialog, go, goReplace, openDraft } from '../lib/state.svelte'

  let { params = [], query = {} }: { params?: string[]; query?: Record<string, string> } = $props()

  const pageSize = 200

  let triage = $derived(params[0] === 'triage')
  let place = $derived(bookmarksPlace(query))
  let overview = $state<BookmarksOverview | null>(null)
  let tree: CategoryNode[] = $state([])
  let rows: BookmarkRow[] = $state([])
  let total = $state(0)
  let folderCount = $state(0)
  let loaded = $state(false)
  let loadingMore = $state(false)
  let error = $state('')
  let selected: string[] = $state([])
  let anchor = $state('')
  let focus = $state('')
  let shownDetail = $state<Detail | null>(null)
  let layout: BookmarksLayout = $state(readLayout())
  // The reader: a column of the screen beside the library (desktop) while a
  // bookmark is open, as in Feeds; on the phone the details open under the
  // row. Its preview shows the site live unless turned off in triage.
  const split = $derived(!app.mobile)
  const live = readSwitch('live')
  let aside: HTMLElement | undefined = $state()
  let detailsWidth = $derived(app.columnWidths['bookmarks.details'])
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let prompt: { title: string; value: string; action: string; options?: string[]; answer: (s: string) => void } | null = $state(null)
  let importing = $state(false)
  let syncing = $state(false)
  let viewing = $state(false)
  // svelte-ignore state_referenced_locally
  let search = $state(place.q)
  let checks = $state<LinkChecks | null>(null)
  let listEl: HTMLElement | undefined = $state()
  let sentinel: HTMLElement | undefined = $state()
  let searchEl: HTMLInputElement | undefined = $state()
  let bulkMoveEl: HTMLElement | undefined = $state()

  // The library stays beside it, so the folders column hides (Ctrl+B) at any time.
  let sideShown = $derived(showList(app.hiddenPanels.list, true, app.mobile))
  let readerOpen = $derived(split && !triage && !!place.open)
  let sideWidth = $derived(app.columnWidths['bookmarks.side'])
  let pane = $derived(app.mobile ? bookmarksPane(params, query) : '')
  let ids = $derived(rows.map((r) => r.id))
  let allFolders = $derived(flatten(tree))
  let node = $derived(findNode(tree, place.folder))
  let crumbs = $derived(crumbPaths(place.folder))
  // The tree as shown: the toolbar root's subfolders at the top (decision 0119).
  let shownTree = $derived(liftRoots(tree))
  let folderChoices = $derived(shownFolders(allFolders))
  const asFolder = (shown: string) => folderPath(shown, allFolders)
  let pasted = $derived(looksLikeURL(search) ? search.trim() : '')
  let openRow = $derived(rows.find((r) => r.id === place.open) ?? null)

  const to = (p: Partial<BookmarksPlace>) => bookmarksHref({ ...place, ...p })

  function flatten(ns: CategoryNode[], out: string[] = []): string[] {
    for (const n of ns) {
      out.push(n.path)
      flatten(n.children ?? [], out)
    }
    return out
  }

  function findNode(ns: CategoryNode[], path: string): CategoryNode | null {
    if (!path) return null
    for (const n of ns) {
      if (n.path.toLowerCase() === path.toLowerCase()) return n
      const f = findNode(n.children ?? [], path)
      if (f) return f
    }
    return null
  }

  const bq = (offset: number, limit: number): BookmarkQuery => ({
    view: place.view === 'all' ? '' : place.view,
    folder: place.folder,
    exact: place.exact || (layout === 'folders' && !!place.folder),
    tag: place.tag,
    site: place.site,
    status: place.status,
    added: place.added,
    query: place.q,
    notebook: place.notebook,
    sort: place.sort,
    desc: place.desc,
    offset,
    limit,
  })

  async function loadOverview() {
    try {
      overview = await BookmarkService.Overview()
      checks = overview?.checks ?? null
    } catch (e) {
      error = message(e)
    }
  }

  /** The view options of this device (decision 0119): which roots show, and how. */
  async function loadView() {
    try {
      setLibraryView(await BookmarkService.LibraryOptions())
    } catch {
      // the defaults stay
    }
  }

  async function loadTree() {
    try {
      tree = (await ItemService.CategoryTree('bookmark')) ?? []
    } catch {
      tree = []
    }
  }

  /** The rows of the place; on a change of data (fresh), as many as are shown. */
  async function loadRows(fresh: boolean) {
    if (triage) return
    const want = fresh ? Math.max(pageSize, rows.length) : pageSize
    try {
      const page = await BookmarkService.Library(bq(0, want))
      rows = page?.rows ?? []
      total = page?.total ?? 0
      folderCount = page?.folders ?? 0
      loaded = true
      error = ''
      const have = new Set(rows.map((r) => r.id))
      selected = selected.filter((id) => have.has(id))
    } catch (e) {
      error = message(e)
    }
  }

  async function loadMore() {
    if (loadingMore || rows.length >= total) return
    loadingMore = true
    try {
      const page = await BookmarkService.Library(bq(rows.length, pageSize))
      const have = new Set(ids)
      rows = [...rows, ...(page?.rows ?? []).filter((r) => !have.has(r.id))]
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      loadingMore = false
    }
  }

  async function loadDetail(id: string) {
    try {
      const d = await BookmarkService.Detail(id)
      if (place.open === id) shownDetail = d
    } catch (e) {
      shownDetail = null
      app.notify(message(e), true)
    }
  }

  // A new place: its rows from the top.
  let shown = ''
  $effect(() => {
    const key = triage ? 'triage' : JSON.stringify({ ...place, open: '' }) + layout
    if (key === shown) return
    shown = key
    rows = []
    total = 0
    folderCount = 0
    loaded = false
    selected = []
    focus = ''
    search = place.q
    void loadRows(false)
    listEl?.scrollTo({ top: 0 })
  })

  // The bookmark opened in place.
  $effect(() => {
    const id = triage ? '' : place.open
    if (!id) {
      shownDetail = null
      return
    }
    void loadDetail(id)
  })

  // Data changed (a sync, a write here or elsewhere): everything again.
  const reload = debounce(() => {
    void loadOverview()
    void loadTree()
    void loadRows(true)
    if (place.open) void loadDetail(place.open)
  }, 300)
  let firstVersion = true
  $effect(() => {
    void app.version
    if (firstVersion) {
      firstVersion = false
      void loadView()
      void loadOverview()
      void loadTree()
      return
    }
    reload()
  })
  $effect(() => () => reload.cancel())

  // Link checks moved on: their state; when a run ends, what it found.
  $effect(() =>
    on(events.linkChecks, (s: LinkChecks) => {
      const ended = checks?.running && !s.running
      checks = s
      if (ended) reload()
    }),
  )

  // A link shared from another app (Android, decision 0114): Add bookmark with it.
  $effect(() => {
    if (query.add === undefined) return
    const url = sharedURL(query.add)
    const q = { ...query }
    delete q.add
    goReplace(bookmarksHref(bookmarksPlace(q)))
    if (url) app.addBookmark = { url, via: 'share' }
    else if (query.add) app.notify(t('bookmarks.share.no_link'), true)
    else app.addBookmark = {}
  })

  // The search: the address follows what is typed.
  const searchTo = debounce((s: string) => {
    if (s.trim() !== place.q) goReplace(to({ q: s.trim(), open: '' }))
  }, 300)
  $effect(() => () => searchTo.cancel())

  // More rows when the end of the list comes into view.
  $effect(() => {
    if (!sentinel || !listEl) return
    const io = new IntersectionObserver((es) => es.some((x) => x.isIntersecting) && loadMore(), { root: listEl, rootMargin: '600px' })
    io.observe(sentinel)
    return () => io.disconnect()
  })

  // Actions.

  function openURL(r: { id: string; url: string }) {
    if (!r.url) return
    UI.OpenURL(r.url).catch((e) => app.notify(message(e), true))
    void BookmarkService.Opened([r.id]).then(() => {
      rows = rows.map((x) => (x.id === r.id ? { ...x, opened: new Date().toISOString() } : x))
    })
  }

  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text)
      app.notify(t('bookmarks.copied'))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function setMany(list: string[], exprs: string[], done: string) {
    if (!list.length) return false
    if ((await attempt(ItemService.SetMany(list, exprs))) === undefined) return false
    app.notify(done)
    app.changed()
    return true
  }

  function moveTo(list: string[], folder: string) {
    void setMany(list, ['category=' + folder], folder ? t('bookmarks.moved', { n: list.length, folder: shownFolder(folder) }) : t('bookmarks.moved_out', { n: list.length }))
  }

  /** moveFolder renames or moves a folder with those below it. */
  async function moveFolder(from: string, dest: string): Promise<boolean> {
    if ((await attempt(ItemService.MoveCategory('bookmark', from, dest))) === undefined) return false
    app.changed()
    const folder = movedPath(place.folder, from, dest)
    if (folder !== place.folder) go(to({ folder }))
    return true
  }

  async function dropFolder(from: string, dest: string) {
    if (!(await mayMove(from, dest, allFolders, shownFolder)) || !(await moveFolder(from, dest))) return
    app.notify(t('categories.moved', { from: shownFolder(from), to: shownFolder(dest) }))
  }

  function askMove(list: string[]) {
    if (!list.length) return
    prompt = { title: t('bookmarks.move_to', { n: list.length }), value: '', action: t('bookmarks.move'), options: folderChoices, answer: (f) => moveTo(list, asFolder(f)) }
  }

  function askTag(list: string[]) {
    if (!list.length) return
    prompt = {
      title: t('bookmarks.tag_title', { n: list.length }),
      value: '',
      action: t('bookmarks.tag'),
      options: (overview?.tags ?? []).map((x) => x.name),
      answer: (tag) => void setMany(list, ['tags+=' + tag.replace(/^#/, '')], t('bookmarks.tagged', { n: list.length, tag: tag.replace(/^#/, '') })),
    }
  }

  function readLater(list: string[]) {
    const rs = rows.filter((r) => list.includes(r.id))
    const off = rs.length > 0 && rs.every((r) => r.read_status === 'unread')
    void setMany(list, [off ? 'read_status=' : 'read_status=unread'], off ? t('bookmarks.later_off', { n: list.length }) : t('bookmarks.later_on', { n: list.length }))
  }

  function archive(list: string[]) {
    const off = place.view === 'archived'
    void setMany(list, ['archived=' + !off], off ? t('bookmarks.unarchived', { n: list.length }) : t('bookmarks.archived', { n: list.length })).then((ok) => {
      if (ok) selected = []
    })
  }

  async function remove(list: string[]) {
    if (!list.length) return
    const one = rows.find((r) => r.id === list[0])
    const ok = await confirmDialog({
      title: t('bookmarks.delete.title', { n: list.length }),
      message: list.length === 1 && one ? t('bookmarks.delete.one', { title: one.title }) : t('bookmarks.delete.many', { n: list.length }),
      confirm: t('bookmarks.delete'),
      danger: true,
    })
    if (!ok) return
    if ((await attempt(ItemService.DeleteMany(list))) === undefined) return
    selected = selected.filter((x) => !list.includes(x))
    if (list.includes(place.open)) goReplace(to({ open: '' }))
    app.notify(t('bookmarks.deleted', { n: list.length }))
    app.changed()
  }

  async function openAll(list: string[]) {
    const rs = rows.filter((r) => list.includes(r.id) && r.url)
    if (rs.length > 10 && !(await confirmDialog({ title: t('bookmarks.open_all.title', { n: rs.length }), message: t('bookmarks.open_all.message'), confirm: t('bookmarks.open_all') }))) return
    for (const r of rs) await UI.OpenURL(r.url).catch((e) => app.notify(message(e), true))
    void BookmarkService.Opened(rs.map((r) => r.id))
  }

  async function setStatus(id: string, status: string) {
    await setMany([id], ['read_status=' + status], t('bookmarks.status_set'))
  }

  async function fixURL(id: string) {
    if ((await attempt(BookmarkService.FixURL(id))) === undefined) return
    app.notify(t('bookmarks.fixed'))
    app.changed()
  }

  async function merge(d: Detail) {
    const keep = [d.row, ...(d.copies ?? [])].sort((a, b) => a.created.localeCompare(b.created))[0]
    const rest = [d.row, ...(d.copies ?? [])].filter((r) => r.id !== keep.id).map((r) => r.id)
    if ((await attempt(BookmarkService.Merge(keep.id, rest))) === undefined) return
    app.notify(t('bookmarks.merged'))
    app.changed()
    goReplace(to({ open: keep.id }))
  }

  async function checkLinks() {
    const n = await attempt(BookmarkService.CheckLinks(bq(0, 0)))
    if (n === undefined) return
    app.notify(n ? t('bookmarks.checking', { n }) : t('bookmarks.checking_none'))
  }

  async function exportBookmarks() {
    try {
      const html = await BookmarkService.Export(false)
      const name = 'bookmarks.html'
      if (await UI.SaveData(name, bytesBase64(new TextEncoder().encode(html)))) app.notify(t('bookmarks.export.done', { name }))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function newFolder() {
    prompt = {
      title: t('bookmarks.folder.new'),
      value: place.folder && !isLiftedRoot(place.folder) ? shownFolder(place.folder) + ' / ' : '',
      action: t('common.add'),
      answer: async (name) => {
        if ((await attempt(ItemService.AddCategory('bookmark', asFolder(name)))) === undefined) return
        void loadTree()
      },
    }
  }

  function folderMenu(e: MouseEvent, path: string) {
    e.preventDefault()
    menu = {
      x: e.clientX,
      y: e.clientY,
      entries: [
        { label: t('bookmarks.folder.open'), icon: FolderOpen, action: () => go(bookmarksHref({ folder: path, exact: isLiftedRoot(path) })) },
        {
          label: t('bookmarks.folder.rename'),
          icon: Pencil,
          action: () =>
            (prompt = {
              title: t('bookmarks.folder.rename'),
              value: shownFolder(path),
              action: t('bookmarks.rename'),
              options: folderChoices,
              answer: async (shown) => {
                const name = asFolder(shown)
                if (name.toLowerCase() === path.toLowerCase()) return
                await moveFolder(path, name)
              },
            }),
        },
        { label: t('bookmarks.folder.new_in'), icon: Plus, action: () => ((prompt = null), newFolderIn(path)) },
        null,
        {
          label: t('bookmarks.check_links'),
          icon: RefreshCw,
          disabled: !checks?.available,
          action: async () => {
            const n = await attempt(BookmarkService.CheckLinks({ ...bq(0, 0), view: '', folder: path, exact: false, tag: '', site: '', status: '', added: '', query: '' }))
            if (n !== undefined) app.notify(n ? t('bookmarks.checking', { n }) : t('bookmarks.checking_none'))
          },
        },
      ],
    }
  }

  function newFolderIn(path: string) {
    prompt = {
      title: t('bookmarks.folder.new'),
      value: isLiftedRoot(path) ? '' : shownFolder(path) + ' / ',
      action: t('common.add'),
      answer: async (name) => {
        if ((await attempt(ItemService.AddCategory('bookmark', asFolder(name)))) === undefined) return
        void loadTree()
      },
    }
  }

  function moreMenu(anchorEl: HTMLElement) {
    const r = anchorEl.getBoundingClientRect()
    menu = {
      x: r.left,
      y: r.bottom + 4,
      entries: [
        { label: t('bookmarks.options'), icon: SlidersHorizontal, action: () => (viewing = true) },
        // Import, export, browser sync and link checks are the desktop's (decision 0114).
        ...(app.settings?.platform?.browsers
          ? [
              null,
              { label: t('bookmarks.import.title'), icon: FileInput, action: () => (importing = true) },
              { label: t('bookmarks.export'), icon: Upload, action: exportBookmarks },
              { label: t('bookmarks.sync.title'), icon: RefreshCw, action: () => (syncing = true) },
              null,
              { label: t('bookmarks.check_links'), icon: Check, disabled: !checks?.available, action: checkLinks },
            ]
          : []),
      ],
    }
  }

  function rowMenu(e: MouseEvent, r: BookmarkRow) {
    e.preventDefault()
    const list = selected.includes(r.id) ? selected : [r.id]
    menu = {
      x: e.clientX,
      y: e.clientY,
      entries: [
        { label: t('bookmarks.open'), icon: ExternalLink, action: () => (list.length > 1 ? openAll(list) : openURL(r)), keys: 'Enter' },
        { label: t('bookmarks.copy_link'), action: () => copy(r.url), disabled: list.length > 1 },
        null,
        { label: t('bookmarks.move'), icon: FolderInput, action: () => askMove(list), keys: 'M' },
        { label: t('bookmarks.tag'), icon: Tag, action: () => askTag(list), keys: 'T' },
        { label: r.read_status === 'unread' ? t('bookmarks.later.off') : t('bookmarks.status.later'), icon: Clock, action: () => readLater(list), keys: 'L' },
        { label: place.view === 'archived' ? t('bookmarks.unarchive') : t('bookmarks.archive'), icon: Archive, action: () => archive(list), keys: 'A' },
        { label: t('bookmarks.edit'), icon: Pencil, action: () => openDraft(ItemService.Edit(r.id)), disabled: list.length > 1, keys: 'E' },
        null,
        { label: t('bookmarks.delete'), icon: Trash, action: () => remove(list), danger: true, keys: 'Del' },
      ],
    }
  }

  function moveMenuAt(anchorEl: HTMLElement | null, list: string[]) {
    void anchorEl
    askMove(list)
  }

  /** A click on a row: Ctrl toggles it in the selection, Shift selects up to it, else it opens in place. */
  function rowClick(e: MouseEvent, r: BookmarkRow) {
    focus = r.id
    if (e.ctrlKey || e.metaKey || (app.mobile && selected.length)) {
      selected = select(ids, selected, anchor, r.id, 'toggle')
      anchor = r.id
      return
    }
    if (e.shiftKey) {
      selected = select(ids, selected, anchor || r.id, r.id, 'range')
      return
    }
    anchor = r.id
    if (layout === 'cards' && !app.mobile) {
      selected = select(ids, selected, anchor, r.id, 'one')
    }
    goReplace(to({ open: place.open === r.id ? '' : r.id }))
  }

  function sortBy(s: BookmarkSort) {
    const desc = place.sort === s ? !place.desc : s === 'added' || s === 'opened'
    goReplace(to({ sort: s, desc }))
  }

  function chipMenu(e: MouseEvent, kind: 'tag' | 'site' | 'status' | 'added') {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    let entries: MenuEntry[] = []
    if (kind === 'tag') entries = (overview?.tags ?? []).map((x) => ({ label: `#${x.name}`, action: () => go(to({ tag: x.name, open: '' })) }))
    if (kind === 'site') {
      const counts = new Map<string, number>()
      for (const row of rows) if (row.host) counts.set(row.host, (counts.get(row.host) ?? 0) + 1)
      entries = [...counts.entries()]
        .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
        .slice(0, 15)
        .map(([h, n]) => ({ label: `${h} (${n})`, action: () => go(to({ site: h, open: '' })) }))
    }
    if (kind === 'status')
      entries = [
        { label: t('bookmarks.status.later'), action: () => go(to({ status: 'later', open: '' })) },
        { label: t('bookmarks.status.reading'), action: () => go(to({ status: 'reading', open: '' })) },
        { label: t('bookmarks.status.read'), action: () => go(to({ status: 'read', open: '' })) },
        { label: t('bookmarks.status.none'), action: () => go(to({ status: 'none', open: '' })) },
        null,
        { label: t('bookmarks.view.archived'), icon: Archive, action: () => go(bookmarksHref({ view: 'archived' })) },
      ]
    if (kind === 'added') entries = bookmarkAdded.map((a) => ({ label: t(`bookmarks.added.${a}`), action: () => go(to({ added: a, open: '' })) }))
    if (!entries.length) entries = [{ label: t('bookmarks.filter.none'), disabled: true, action: () => {} }]
    menu = { x: r.left, y: r.bottom + 4, entries }
  }

  function sortMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const sorts: BookmarkSort[] = ['folder', 'title', 'site', 'added', 'tags', 'link', 'opened']
    menu = {
      x: r.right - 220,
      y: r.bottom + 4,
      entries: [
        ...sorts.map((s) => ({ label: t(`bookmarks.sort.${s}`), icon: place.sort === s ? Check : undefined, action: () => goReplace(to({ sort: s, desc: s === 'added' || s === 'opened' })) })),
        null,
        { label: place.desc ? t('bookmarks.sort.asc') : t('bookmarks.sort.desc'), icon: ArrowUpDown, action: () => goReplace(to({ desc: !place.desc })) },
      ],
    }
  }

  const layouts = $derived([
    { id: 'list', label: t('bookmarks.layout.list'), icon: List, iconOnly: true },
    { id: 'cards', label: t('bookmarks.layout.cards'), icon: LayoutGrid, iconOnly: true },
    { id: 'folders', label: t('bookmarks.layout.folders'), icon: Folder, iconOnly: true },
  ])

  function setLayout(l: BookmarksLayout) {
    layout = l
    writeLayout(l)
  }

  function step(dir: 1 | -1) {
    const i = ids.indexOf(focus)
    const next = ids[i < 0 ? 0 : Math.max(0, Math.min(ids.length - 1, i + dir))]
    if (!next) return
    focus = next
    listEl?.querySelector(`[data-id="${next}"]`)?.scrollIntoView({ block: 'nearest' })
    if (i >= ids.length - 5) void loadMore()
  }

  function onKey(e: KeyboardEvent) {
    if (triage || e.defaultPrevented || e.altKey || app.mobile || menu || prompt || importing || syncing || app.addBookmark) return
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select, [contenteditable], [role=dialog]')) {
      if (e.key === 'Escape' && el === searchEl) searchEl?.blur()
      return
    }
    const sel = selected.length ? selected : focus ? [focus] : []
    const r = rows.find((x) => x.id === focus)
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a') {
      e.preventDefault()
      selected = [...ids]
      return
    }
    if (e.ctrlKey || e.metaKey) return
    switch (e.key) {
      case 'j':
      case 'ArrowDown':
        step(1)
        break
      case 'k':
      case 'ArrowUp':
        step(-1)
        break
      case 'Enter':
        if (el.closest('a, button')) return
        if (selected.length > 1) void openAll(selected)
        else if (r) openURL(r)
        break
      case ' ':
        if (!r) return
        goReplace(to({ open: place.open === r.id ? '' : r.id }))
        break
      case 'x':
        if (!r) return
        selected = select(ids, selected, anchor, r.id, 'toggle')
        anchor = r.id
        break
      case 'e':
        if (!r) return
        void openDraft(ItemService.Edit(r.id))
        break
      case 'm':
        askMove(sel)
        break
      case 't':
        askTag(sel)
        break
      case 'l':
        readLater(sel)
        break
      case 'a':
        archive(sel)
        break
      case 'o':
        void openAll(sel)
        break
      case 'Delete':
        void remove(sel)
        break
      case '/':
        searchEl?.focus()
        break
      case 'Escape':
        if (selected.length) selected = []
        else if (place.open) goReplace(to({ open: '' }))
        else return
        break
      default:
        return
    }
    e.preventDefault()
  }

  function searchKey(e: KeyboardEvent) {
    if (e.key === 'Enter' && pasted) {
      e.preventDefault()
      app.addBookmark = { url: pasted, category: place.folder }
      search = ''
    }
  }

  const viewTitle = $derived(
    place.view === 'all'
      ? t('bookmarks.view.all')
      : t(`bookmarks.view.${place.view}` as 'bookmarks.view.all'),
  )
  const countLine = $derived(
    folderCount > 1 ? t('bookmarks.count_in_folders', { n: total, folders: folderCount }) : t('bookmarks.count', { n: total }),
  )
  const statusLabel = (s: string) => (s ? t(`bookmarks.status.${s}` as 'bookmarks.status.later') : '')
  // i18n: bookmarks.view.*
  // i18n: bookmarks.status.*
  // i18n: bookmarks.sort.*
  // i18n: bookmarks.added.*
</script>

<svelte:window onkeydown={onKey} />

<div
  class="bookmarks"
  class:noside={!sideShown}
  class:reading={readerOpen}
  data-pane={pane}
  style:--side-w={sideWidth ? `${sideWidth}px` : null}
  style:--details-w={detailsWidth ? `${detailsWidth}px` : null}
>
  {#if sideShown && (!app.mobile || pane === 'side')}
    <BookmarksSide
      {overview}
      tree={shownTree}
      {place}
      {triage}
      onadd={() => (app.addBookmark = { category: place.folder, notebook: place.notebook })}
      onmore={moreMenu}
      onnewfolder={newFolder}
      onfoldermenu={folderMenu}
      onmove={moveTo}
      onmovefolder={dropFolder}
    />
  {/if}

  {#if triage && (!app.mobile || pane === 'triage')}
    <BookmarkTriage {query} folders={allFolders} />
  {:else if !triage && (!app.mobile || pane === 'list')}
    <section class="library" aria-labelledby="library-title">
      <header class="head">
        {#if app.mobile}<a class="back" href="#/bookmarks" aria-label={t('bookmarks.title')}><ChevronLeft size={20} /></a>{/if}
        <h1 id="library-title" class="crumbs">
          {#if crumbs.length}
            {#each crumbs as c, i (c.path)}
              {#if i < crumbs.length - 1}
                <a href={bookmarksHref({ folder: c.path })}>{c.name}</a><ChevronRight size={18} />
              {:else}
                <span>{c.name}</span>
              {/if}
            {/each}
          {:else}
            <span>{viewTitle}</span>
          {/if}
        </h1>
        <span class="countline">{countLine}</span>
        {#if checks?.running}<span class="checking"><RefreshCw size={14} />{t('bookmarks.checks.running', { done: checks.done, total: checks.total })}</span>{/if}
        <span class="spacer"></span>
        {#if !app.mobile}
          <!-- the same switch as Feeds' layouts -->
          <Segmented options={layouts} value={layout} label={t('bookmarks.layout')} onchange={(id) => setLayout(id as BookmarksLayout)} />
        {/if}
        <!-- hides the folders column (Ctrl+B); the reader has its own button -->
        <PanelToggles panels={['list']} />
      </header>

      <div class="filters">
        <label class="search">
          <Search size={16} />
          <input
            bind:this={searchEl}
            bind:value={search}
            oninput={() => searchTo(search)}
            onkeydown={searchKey}
            placeholder={t('bookmarks.search')}
            aria-label={t('bookmarks.search')}
            spellcheck="false"
          />
          {#if pasted}
            <button class="addurl" onclick={() => ((app.addBookmark = { url: pasted, category: place.folder }), (search = ''))}><Plus size={14} />{t('bookmarks.add_this')}</button>
          {:else if search}
            <button class="clear" onclick={() => ((search = ''), goReplace(to({ q: '' })))} aria-label={t('bookmarks.search.clear')}><X size={14} /></button>
          {/if}
        </label>
        {#if node?.children?.length && layout !== 'folders'}
          <button class="chip" class:on={!place.exact} onclick={() => goReplace(to({ exact: !place.exact }))}>
            {place.exact ? t('bookmarks.filter.this_folder') : t('bookmarks.filter.subfolders')}{#if !place.exact}<X size={13} />{/if}
          </button>
        {/if}
        {#each [['tag', place.tag ? `#${place.tag}` : '', t('bookmarks.filter.tag')], ['site', place.site, t('bookmarks.filter.site')], ['status', statusLabel(place.status), t('bookmarks.filter.status')], ['added', place.added ? t(`bookmarks.added.${place.added}` as 'bookmarks.added.week') : '', t('bookmarks.filter.added')]] as [k, v, label] (k)}
          {#if v}
            <button class="chip on" onclick={() => goReplace(to({ [k]: '', open: '' }))} title={label}>{v}<X size={13} /></button>
          {:else}
            <button class="chip" onclick={(e) => chipMenu(e, k as 'tag')}>{label}<ChevronDown size={13} /></button>
          {/if}
        {/each}
        <span class="spacer"></span>
        <button class="sort" onclick={sortMenu}><ArrowUpDown size={15} />{t(`bookmarks.sort.${place.sort}`)}{place.desc ? ' ↓' : ''}</button>
      </div>

      <div class="body" class:narrow={readerOpen}>
      <div class="scroll" bind:this={listEl}>
        {#if error}<p class="error">{error}</p>{/if}
        {#if shownDetail && !openRow && !split}
          <!-- Opened from elsewhere (search, Add): not on this page of the list. -->
          <div class="pinned">
            <div class="pinhead">
              <strong>{shownDetail.row.title}</strong>
              <span class="faint">{shownDetail.row.category}</span>
              <span class="spacer"></span>
              <IconButton icon={X} label={t('common.close')} onclick={() => goReplace(to({ open: '' }))} size={16} flat />
            </div>
            {@render detailOf(shownDetail)}
          </div>
        {/if}
        {#if layout === 'folders' && node?.children?.length}
          <BookmarkFolders folders={node.children} onmove={moveTo} onmovefolder={dropFolder} />
        {:else if layout === 'folders' && !place.folder && place.view === 'all'}
          <BookmarkFolders folders={shownTree} onmove={moveTo} onmovefolder={dropFolder} />
        {/if}
        {#if loaded && !rows.length && !(layout === 'folders' && (node?.children?.length || (!place.folder && place.view === 'all')))}
          <EmptyState
            title={overview?.views?.all ? t('bookmarks.empty.here') : t('bookmarks.empty')}
            hint={overview?.views?.all ? (place.view === 'broken' ? t('bookmarks.empty.broken') : '') : t('bookmarks.empty.hint')}
          />
        {:else if layout === 'cards'}
          <BookmarkCards {rows} {selected} {focus} onclick={rowClick} onmenu={rowMenu} />
          {#if shownDetail && openRow && !split}<div class="pinned">{@render detailOf(shownDetail)}</div>{/if}
        {:else if rows.length && !(layout === 'folders' && !place.folder && place.view === 'all')}
          <BookmarkTable
            {rows}
            {selected}
            open={place.open}
            sort={place.sort}
            desc={place.desc}
            {focus}
            onsort={sortBy}
            onclick={rowClick}
            onselectall={() => (selected = selected.length === rows.length ? [] : [...ids])}
            onopen={openURL}
            oncopy={(r) => copy(r.url)}
            onmove={(el, r) => moveMenuAt(el, [r.id])}
            onedit={(r) => openDraft(ItemService.Edit(r.id))}
            ondelete={(r) => remove([r.id])}
            onmenu={rowMenu}
          >
            {#snippet detail(r: BookmarkRow)}
              {#if !split && shownDetail && shownDetail.row.id === r.id}{@render detailOf(shownDetail)}{/if}
            {/snippet}
          </BookmarkTable>
        {/if}
        {#if rows.length < total}<div class="sentinel" bind:this={sentinel}>{loadingMore ? t('bookmarks.loading') : ''}</div>{/if}
      </div>
      {#if selected.length}
        <div class="bulk" role="toolbar" aria-label={t('bookmarks.selected', { n: selected.length })}>
          <strong>{t('bookmarks.selected', { n: selected.length })}</strong>
          <span class="anchor" bind:this={bulkMoveEl}><button onclick={() => askMove(selected)}><FolderInput size={16} />{t('bookmarks.move')}<kbd>M</kbd></button></span>
          <button onclick={() => askTag(selected)}><Tag size={16} />{t('bookmarks.tag')}<kbd>T</kbd></button>
          <button onclick={() => readLater(selected)}><Clock size={16} />{t('bookmarks.status.later')}<kbd>L</kbd></button>
          <button onclick={() => openAll(selected)}><ExternalLink size={16} />{t('bookmarks.open_all')}<kbd>O</kbd></button>
          <button onclick={() => archive(selected)}><Archive size={16} />{place.view === 'archived' ? t('bookmarks.unarchive') : t('bookmarks.archive')}<kbd>A</kbd></button>
          <button class="danger" onclick={() => remove(selected)}><Trash size={16} />{t('bookmarks.delete')}<kbd>Del</kbd></button>
          <IconButton icon={X} label={t('bookmarks.select_none')} onclick={() => (selected = [])} flat />
        </div>
      {/if}
      </div>
    </section>
  {/if}

  {#if readerOpen}
    <!-- The reader, a column of the screen: opened by a click on a bookmark, closed by its own button. -->
    <aside class="reader" bind:this={aside} aria-label={t('bookmarks.details')}>
      <Splitter column="bookmarks.details" label={t('bookmarks.details.resize')} />
      <header class="rtop">
        <IconButton icon={PanelRightClose} label={t('bookmarks.reader.hide')} onclick={() => goReplace(to({ open: '' }))} />
      </header>
      <div class="details">
        {#if shownDetail}
          {@const d = shownDetail}
          <WebPreview id={d.row.id} url={d.row.url} host={d.row.host} picture={d.preview} description={d.description} {live} onopen={() => openURL(d.row)} />
          <div class="dhead">
            <Favicon url={d.row.url} size={20} />
            <h2>{d.row.title}</h2>
          </div>
          <p class="dfolder">{shownFolder(d.row.category) || t('bookmarks.folder.none')}</p>
          {@render detailOf(d, true)}
        {/if}
      </div>
    </aside>
  {/if}
</div>

{#snippet detailOf(d: Detail, side = false)}
  <BookmarkDetail
    detail={d}
    {side}
    onopen={() => openURL(d.row)}
    oncopy={() => copy(d.row.url)}
    onedit={() => openDraft(ItemService.Edit(d.row.id))}
    onmove={() => askMove([d.row.id])}
    ondelete={() => remove([d.row.id])}
    onstatus={(s) => setStatus(d.row.id, s)}
    onfix={() => fixURL(d.row.id)}
    onmerge={() => merge(d)}
  />
{/snippet}

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if importing}<ImportBookmarksDialog onclose={() => (importing = false)} />{/if}
{#if syncing}<BrowserSyncDialog onclose={() => (syncing = false)} />{/if}
{#if viewing}<LibraryViewDialog onclose={() => (viewing = false)} onchange={() => app.changed()} />{/if}
{#if prompt}
  {@const p = prompt}
  <PromptDialog
    title={p.title}
    value={p.value}
    action={p.action}
    options={p.options ?? []}
    requireChange={false}
    onanswer={(text) => {
      const answer = p.answer // p follows prompt: read it before closing
      prompt = null
      if (text) answer(text)
    }}
  />
{/if}

<style>
  .bookmarks {
    display: grid;
    height: 100%;
    min-height: 0;
    --side: var(--side-w, 18rem);
    grid-template-columns: var(--side) minmax(0, 1fr);
  }
  @media (min-width: 1600px) {
    .bookmarks {
      --side: var(--side-w, 20rem);
    }
  }
  .bookmarks.reading {
    --details: var(--details-w, 32rem);
    grid-template-columns: var(--side) minmax(0, 1fr) var(--details);
  }
  @media (min-width: 1600px) {
    .bookmarks.reading {
      --details: var(--details-w, 38rem);
    }
  }
  .bookmarks.noside.reading {
    grid-template-columns: minmax(0, 1fr) var(--details);
  }
  .bookmarks.noside,
  :global(html.mobile) .bookmarks {
    grid-template-columns: minmax(0, 1fr);
  }
  .library {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }
  .head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem 0.9rem;
    padding: 1.1rem 1.5rem 0.6rem;
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    margin: 0;
    min-width: 0;
    font-size: var(--text-xl);
  }
  .crumbs a {
    color: var(--fg-muted);
    font-weight: 400;
    text-decoration: none;
  }
  .crumbs a:hover {
    color: var(--fg);
  }
  .crumbs :global(svg) {
    flex: none;
    color: var(--fg-faint);
  }
  .countline {
    color: var(--fg-faint);
  }
  .checking {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .spacer {
    flex: 1;
  }
  .filters {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem;
    padding: 0.1rem 1.5rem 0.75rem;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex: 0 1 34rem;
    min-width: 14rem;
    padding: 0 0.6rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    padding: 0.5rem 0;
    outline: none;
  }
  .search:focus-within {
    border-color: var(--accent);
  }
  .addurl,
  .clear {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.15rem 0.5rem;
    border: none;
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
    white-space: nowrap;
  }
  .clear {
    background: none;
    color: var(--fg-faint);
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.35rem 0.7rem;
    border: none;
    border-radius: var(--radius);
    background: var(--control);
    color: var(--fg-muted);
    font: inherit;
    white-space: nowrap;
  }
  .chip.on {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .sort {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    border: none;
    background: none;
    color: var(--fg-muted);
  }
  .body {
    position: relative;
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }
  .scroll {
    min-height: 0;
    overflow-y: auto;
    padding: 0 1.5rem 6rem;
  }
  .reader {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
    border-left: 1px solid var(--border);
  }
  .rtop {
    display: flex;
    align-items: center;
    flex: none;
    padding: 0.6rem 1.25rem 0;
  }
  .details {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0.25rem 1.25rem 2rem;
  }
  .dhead {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin-top: 0.4rem;
  }
  .dhead h2 {
    flex: 1;
    min-width: 0;
    margin: 0;
    font-size: var(--text-lg);
    overflow-wrap: anywhere;
  }
  .dfolder {
    margin: -0.3rem 0 0;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .pinned {
    margin: 0.3rem 0 0.75rem;
    border: 2px solid var(--accent);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .pinhead {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.6rem 1rem 0.4rem 4.1rem;
  }
  .faint {
    color: var(--fg-faint);
  }
  .sentinel {
    padding: 1rem;
    color: var(--fg-faint);
    text-align: center;
  }
  .error {
    color: var(--danger);
  }
  .anchor {
    display: inline-flex;
  }
  .bulk {
    position: absolute;
    left: 0;
    right: 0;
    width: fit-content;
    margin-inline: auto;
    bottom: 1.25rem;
    z-index: 10;
    flex-wrap: wrap;
    justify-content: center;
    max-width: calc(100% - 2rem);
    display: flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.5rem 0.6rem 0.5rem 1.1rem;
    border-radius: var(--radius-lg);
    background: #1d1f1e;
    color: #f2f2ef;
    box-shadow: var(--shadow);
    white-space: nowrap;
  }
  .bulk strong {
    margin-right: 0.8rem;
  }
  .bulk button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    border: none;
    background: none;
    color: inherit;
    font-weight: 600;
  }
  .bulk button:hover {
    background: rgb(255 255 255 / 0.1);
  }
  .bulk kbd {
    color: rgb(255 255 255 / 0.5);
    font-family: var(--font);
    font-size: var(--text-xs);
    font-weight: 400;
  }
  /* Beside the reader the list is narrower: the hints go (the keys still work) and the bar tightens. */
  .narrow .bulk kbd {
    display: none;
  }
  .narrow .bulk {
    gap: 0;
    padding-left: 0.8rem;
  }
  .narrow .bulk strong {
    margin-right: 0.4rem;
  }
  .narrow .bulk button {
    gap: 0.3rem;
    padding-inline: 0.5rem;
  }
  .bulk .danger {
    color: #ff8a80;
  }
  /* Dark: the bar turns light, so it stands out from the list. */
  :global(:root[data-theme='dark']) .bulk {
    background: #e8e6e1;
    color: #1d1f1e;
  }
  :global(:root[data-theme='dark']) .bulk button:hover {
    background: rgb(0 0 0 / 0.08);
  }
  :global(:root[data-theme='dark']) .bulk kbd {
    color: rgb(0 0 0 / 0.45);
  }
  :global(:root[data-theme='dark']) .bulk .danger {
    color: #c62828;
  }
  .bulk :global(.icon-btn) {
    color: inherit;
  }

  /* The phone: the header wraps, chips scroll, the bar spans the width. */
  :global(html.mobile) .head {
    padding: 0.9rem 1rem 0.5rem;
  }
  :global(html.mobile) .crumbs {
    font-size: 1.25rem;
  }
  :global(html.mobile) .crumbs a,
  :global(html.mobile) .crumbs :global(svg) {
    display: none;
  }
  :global(html.mobile) .filters {
    flex-wrap: nowrap;
    overflow-x: auto;
    padding: 0.1rem 1rem 0.6rem;
  }
  :global(html.mobile) .search {
    flex: 0 0 14rem;
  }
  :global(html.mobile) .scroll {
    padding: 0 0.5rem 7rem;
  }
  :global(html.mobile) .bulk {
    left: 0.5rem;
    right: 0.5rem;
    width: auto;
    max-width: none;
    white-space: normal;
  }
  :global(html.mobile) .bulk kbd {
    display: none;
  }
</style>
