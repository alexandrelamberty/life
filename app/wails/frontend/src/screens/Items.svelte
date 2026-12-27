<script lang="ts">
  // A list of items with a preview of the selected one (split view), or its
  // editor (?edit=<buffer>, decision 0036). On the phone, the list, or the
  // selected item full screen with a way back. Notes, projects and articles
  // also have a tree of their categories (decisions 0081, 0082, 0109); on
  // the desktop, Ctrl+ and Shift+click select items for the Actions menu.
  import { has, locale, t, tx, type Key, typeName, typesName } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Globe from '@lucide/svelte/icons/globe'
  import List from '@lucide/svelte/icons/list'
  import ListTree from '@lucide/svelte/icons/list-tree'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import ChevronsDownUp from '@lucide/svelte/icons/chevrons-down-up'
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import Segmented from '../components/ui/Segmented.svelte'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Pin from '@lucide/svelte/icons/pin'
  import PinOff from '@lucide/svelte/icons/pin-off'
  import Plus from '@lucide/svelte/icons/plus'
  import ListFilterPlus from '@lucide/svelte/icons/list-filter-plus'
  import Search from '@lucide/svelte/icons/search'
  import Chip from '../components/ui/Chip.svelte'
  import ChipSelect from '../components/ui/ChipSelect.svelte'
  import TypeIcon from '../components/ui/TypeIcon.svelte'
  import Favicon from '../components/ui/Favicon.svelte'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import FileInput from '@lucide/svelte/icons/file-input'
  import FileOutput from '@lucide/svelte/icons/file-output'
  import ImportBookmarksDialog from '../components/bookmarks/ImportBookmarksDialog.svelte'
  import BrowserSyncDialog from '../components/bookmarks/BrowserSyncDialog.svelte'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import { siteLabel } from '../lib/bookmarks'
  import { bytesBase64 } from '../lib/pdf'
  import CategoryTree from '../components/CategoryTree.svelte'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import ItemActions from '../components/ItemActions.svelte'
  import PromptDialog from '../components/PromptDialog.svelte'
  import RemoveCategoryDialog from '../components/RemoveCategoryDialog.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Edit from './Edit.svelte'
  import ItemView from './ItemView.svelte'
  import { BookmarkService, ItemService, UI, message, type Category, type CategoryNode, type Collection, type ItemSummary, type Tag } from '../lib/api'
  import { categorized, categoryOptions, categoryProblem, normalizeCategory } from '../lib/categories'
  import { mayMove } from '../lib/foldermerge'
  import { allPaths, joinPath, levelOf, mergeTargets, openTo, parentOf, renamed, treeKey, under } from '../lib/categorytree'
  import { kept, mods, none, select, selecting, type Mods, type Selection } from '../lib/move'
  import { showList } from '../lib/columns'
  import { filterStatuses, statusName } from '../lib/fields'
  import { orderOf, parseStored, sorts, storageKey, type Order } from '../lib/listsort'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft } from '../lib/state.svelte'
  import { newBoard } from '../lib/boards'
  import { defaultName, filterOf, filterQuery, hasFilter, isSavedRoute, periods } from '../lib/itemquery'
  import { saveFilter, savedFilters } from '../lib/savedfilters.svelte'
  import { dayShort, type WeekStart } from '../lib/dates'
  import { debounce } from '../lib/debounce'
  import { crumbs, groupRows, parseFilter, shownTags, type DateGroup } from '../lib/itemview'

  let { type = '' }: { type?: string } = $props()

  let items: ItemSummary[] = $state([])
  let notebooks: Collection[] = $state([])
  let tags: Tag[] = $state([])
  let categories: Category[] = $state([])
  let tree: CategoryNode[] = $state([])
  let error = $state('')

  // The selection (desktop): Ctrl+ and Shift+click.
  let sel: Selection = $state(none)

  // The view, List or Tree, and the tree's open categories: remembered per type.
  const viewKey = (t: string) => `life.list.${t || 'all'}.view`
  const openKey = (t: string) => `life.list.${t || 'all'}.open`
  const hideKey = (t: string) => `life.list.${t || 'all'}.hide-empty`
  let treeView = $state(false)
  let open: Set<string> = $state(new Set())
  let hideEmpty = $state(false)
  let loadedFor = ''
  $effect.pre(() => {
    if (loadedFor === type) return
    loadedFor = type
    treeView = categorized(type) && readStored(viewKey(type)) === 'tree'
    let o: string[] = []
    try {
      o = JSON.parse(readStored(openKey(type)) ?? '[]')
    } catch {
      // a damaged value: everything closed
    }
    open = new Set(Array.isArray(o) ? o : [])
    hideEmpty = readStored(hideKey(type)) === '1'
    sel = none
  })
  $effect(() => writeStored(openKey(loadedFor), JSON.stringify([...open])))
  $effect(() => writeStored(hideKey(loadedFor), hideEmpty ? '1' : ''))

  function setView(t: boolean) {
    treeView = t
    writeStored(viewKey(type), t ? 'tree' : 'list')
  }

  // What is asked on top of the list.
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  type Prompt = { title: string; message?: string; value?: string; action: string; options?: string[]; category?: boolean; check?: (s: string) => string; answer: (v: string) => void }
  let prompt: Prompt | null = $state(null)
  let removing: { path: string; count: number } | null = $state(null)
  let manage = $derived(!app.mobile)
  // The name of a filter being saved in the menu (decision 0099).
  let naming: string | null = $state(null)

  async function keepFilter(name: string) {
    if (await saveFilter(name, type, filterQuery(q))) app.notify(t('items.filter_saved', { name }))
  }

  let q = $derived(app.route.query)
  let selected = $derived(q.id ?? '')
  let editing = $derived(q.edit ?? '')
  // Hidden by Ctrl+B while an item is open (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, !!selected || !!editing, app.mobile))
  let listWidth = $derived(app.columnWidths['items.list'])

  // The filters (lib/itemquery.ts, decision 0099), as one string, so that
  // selecting an item (q.id) does not load the list again.
  let fq = $derived(filterQuery(q))
  let status = $derived(q.status ?? '')
  let category = $derived(q.category ?? '')
  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)
  // The saved filter shown, if any: no need to offer to save it again.
  let saved = $derived(savedFilters().some((f) => isSavedRoute('items', type ? [type] : [], q, f)))
  // The order: the address's, else the one last chosen for this type (decision 0061).
  let orderSaved = $state(0)
  let order = $derived.by(() => {
    void orderSaved
    return orderOf(q, parseStored(readStored(storageKey(type))))
  })
  let sort = $derived(order.sort)
  let pinnedFirst = $derived(order.pinnedFirst)
  let statusChoices = $derived(type ? filterStatuses(type) : null)

  $effect(() => {
    void app.version
    // The tree shows the list's items under their categories (decision 0110).
    const f = { ...filterOf(type, Object.fromEntries(new URLSearchParams(fq)), new Date(), weekStart), pinned_first: pinnedFirst, sort, limit: treeView ? 5000 : 500 }
    ItemService.List(f)
      .then((v) => {
        items = v ?? []
        error = ''
        sel = kept(sel, items.map((it) => it.id))
      })
      .catch((e) => (error = message(e)))
  })
  $effect(() => {
    void app.version
    ItemService.Notebooks().then((v) => (notebooks = v ?? []))
    ItemService.Tags().then((v) => (tags = v ?? []))
    if (categorized(type)) {
      ItemService.Categories(type).then((v) => (categories = v ?? []))
      ItemService.CategoryTree(type).then((v) => (tree = v ?? []))
    }
  })

  function readStored(k: string): string | null {
    try {
      return localStorage.getItem(k)
    } catch {
      return null
    }
  }

  function writeStored(k: string, v: string) {
    try {
      localStorage.setItem(k, v)
    } catch {
      // storage unavailable: kept until the list is left
    }
  }

  /** setOrder remembers the order for this type and shows it; the selected item stays. */
  function setOrder(o: Order) {
    try {
      localStorage.setItem(storageKey(type), JSON.stringify(o))
    } catch {
      // storage unavailable: the address keeps the order until the list is left
    }
    orderSaved++
    const p = new URLSearchParams(q)
    p.set('sort', o.sort)
    p.set('pinned', o.pinnedFirst ? 'top' : 'off')
    go(href('items', type || undefined) + '?' + p.toString())
  }

  /** with sets (or clears) a query parameter of this list. */
  function withQuery(key: string, value: string): string {
    return withQueries({ [key]: value })
  }

  /** withQueries sets (or clears, with "") several query parameters at once. */
  function withQueries(set: Record<string, string>): string {
    const p = new URLSearchParams(q)
    for (const [key, value] of Object.entries(set)) {
      if (value) p.set(key, value)
      else p.delete(key)
    }
    if (!('id' in set)) p.delete('id')
    p.delete('edit') // another item or another list leaves the editor; its text is kept
    const s = p.toString()
    return href('items', type || undefined) + (s ? '?' + s : '')
  }

  // Bookmarks (decision 0114): opened in the browser, added, imported and
  // exported from the list's toolbar; import and export on the desktop.
  let importing = $state(false)
  let syncing = $state(false)
  let browsers = $derived(!!app.settings?.platform?.browsers)

  // Text shared from another app (Android) arrives as ?add=…: the
  // Bookmarks screen takes it (#/items/bookmark redirects, decision 0119).

  function openURL(url: string) {
    if (url) UI.OpenURL(url).catch((e) => app.notify(message(e), true))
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

  function key(e: KeyboardEvent, order: string[] = items.map((it) => it.id)) {
    if (e.key === 'Enter' && type === 'bookmark' && selected && !sel.ids.length) {
      const it = items.find((x) => x.id === selected)
      if (it?.url) {
        openURL(it.url)
        e.preventDefault()
        return
      }
    }
    if (e.key === 'Escape' && sel.ids.length) {
      sel = none
      e.preventDefault()
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const i = order.indexOf(selected)
    const next = order[e.key === 'ArrowDown' ? Math.min(i + 1, order.length - 1) : Math.max(i - 1, 0)]
    if (next) go(withQuery('id', next))
    e.preventDefault()
  }

  /** clickItem selects with Ctrl or Shift held (desktop); a plain click opens. */
  function clickItem(e: MouseEvent, id: string) {
    if (!manage) return
    const m = mods(e)
    if (!selecting(m)) return
    e.preventDefault()
    pick(id, m, items.map((it) => it.id))
  }

  function pick(id: string, m: Mods, order: string[]) {
    // The item open counts as picked: Ctrl+click on another selects both.
    const base = sel.ids.length === 0 && selected && order.includes(selected) ? { ids: [selected], anchor: selected } : sel
    sel = select(base, id, order, m)
  }

  // i18n: count.*
  // i18n: this.*
  let kind = $derived(type && has(`count.${type}`) ? type : 'item')
  function counted(n: number): string {
    return tx(`count.${kind}`, { n })
  }

  /** anyOpen: the tree has an open category (the fold button folds them all, else opens them all). */
  let anyOpen = $derived([...open].some((k) => k.startsWith('c:') || k === 'none'))
  /** paths are every category in the tree, for suggestions. */
  let paths = $derived(allPaths(tree))

  function ask(p: Prompt) {
    prompt = p
  }

  /** setMany changes the items, then says how many changed. */
  async function setMany(ids: string[], exprs: string[], done: (n: number) => string) {
    const n = await attempt(ItemService.SetMany(ids, exprs))
    if (n === undefined) return
    app.notify(n === 0 ? t('items.nothing_to_change') : done(n))
  }

  /** fileIn puts items in a category ('' takes them out of theirs) and opens it in the tree. */
  function fileIn(ids: string[], c: string) {
    if (treeView && c) open = openTo(open, joinPath(c, 'x'))
    return setMany(ids, ['category=' + c], (n) => (c ? t('items.moved_to', { count: counted(n), to: c }) : t('items.without_category', { count: counted(n) })))
  }

  /** act runs an action of the Actions menu on ids. */
  async function act(action: string, ids: string[]) {
    const which = ids.length === 1 ? tx(`this.${kind}`) : counted(ids.length)
    if (action.startsWith('notebook:')) {
      const slug = action.slice('notebook:'.length)
      return setMany(ids, ['collection=' + slug], (n) => t('items.moved_to', { count: counted(n), to: slug }))
    }
    switch (action) {
      case 'category':
        return ask({
          title: t('items.move_to_category', { which }),
          message: t('items.category.hint'),
          action: t('common.move'),
          options: paths,
          category: true,
          answer: (c) => {
            fileIn(ids, c)
          },
        })
      case 'nocategory':
        return fileIn(ids, '')
      case 'tag':
      case 'untag': {
        const add = action === 'tag'
        const own = [...new Set(items.filter((it) => ids.includes(it.id)).flatMap((it) => it.tags ?? []))].filter((tag): tag is string => !!tag).sort()
        return ask({
          title: add ? t('items.tag.add', { which }) : t('items.tag.remove', { which }),
          action: add ? t('common.add') : t('common.remove'),
          options: add ? tags.map((tag) => tag.name) : own,
          answer: (tag) =>
            setMany(ids, [(add ? 'tags+=' : 'tags-=') + tag], (n) => t(add ? 'items.tagged' : 'items.untagged', { count: counted(n) })),
        })
      }
      case 'pin':
      case 'unpin':
        return setMany(ids, ['pinned=' + (action === 'pin')], (n) => t(action === 'pin' ? 'items.pinned' : 'items.unpinned', { count: counted(n) }))
      case 'archive':
      case 'unarchive':
        return setMany(ids, ['archived=' + (action === 'archive')], (n) => t(action === 'archive' ? 'items.archived' : 'items.unarchived', { count: counted(n) }))
      case 'delete': {
        const ok = await confirmDialog({
          title: t('items.delete.title', { which }),
          message: t('items.delete.message'),
          confirm: t('common.delete'),
          danger: true,
        })
        if (!ok) return
        if ((await attempt(ItemService.DeleteMany(ids), t('items.deleted', { count: counted(ids.length) }))) === undefined) return
        sel = none
        if (ids.includes(selected)) go(withQuery('id', ''))
      }
    }
  }

  /** The items to act on from a right click on it: the selection when it is in it. */
  function target(id: string): string[] {
    if (sel.ids.includes(id)) return sel.ids
    sel = { ids: [id], anchor: id }
    return [id]
  }

  function itemMenu(it: ItemSummary, x: number, y: number) {
    const ids = target(it.id)
    const one = ids.length === 1
    menu = {
      x,
      y,
      entries: [
        ...(one ? [{ label: t('common.open'), action: () => go(withQuery('id', it.id)) }] : []),
        ...(one && it.url ? [{ label: t('bookmarks.open_browser'), action: () => openURL(it.url ?? '') }] : []),
        ...(categorized(type)
          ? [
              { label: t('items.menu.move_category'), action: () => act('category', ids) },
              { label: t('items.menu.remove_category'), action: () => act('nocategory', ids) },
            ]
          : []),
        null,
        { label: t('items.menu.add_tag'), action: () => act('tag', ids) },
        one && it.pinned ? { label: t('items.menu.unpin'), action: () => act('unpin', ids) } : { label: t('items.menu.pin'), action: () => act('pin', ids) },
        one && it.archived
          ? { label: t('items.menu.unarchive'), action: () => act('unarchive', ids) }
          : { label: t('items.menu.archive'), action: () => act('archive', ids) },
        null,
        { label: one ? t('items.menu.delete') : t('items.menu.delete_n', { count: counted(ids.length) }), action: () => act('delete', ids), danger: true },
      ],
    }
  }

  function newCategory(parent: string) {
    ask({
      title: parent ? t('categories.new_in', { parent }) : t('categories.new'),
      message: t('categories.kept', { type: typeName(kind).toLowerCase() }),
      action: t('common.create'),
      category: true,
      answer: async (name) => {
        const path = joinPath(parent, name)
        const added = await attempt(ItemService.AddCategory(type, path))
        if (added === false) app.notify(t('categories.exists', { path }))
        open = openTo(open, joinPath(path, 'x'))
      },
    })
  }

  async function moveCategory(from: string, to: string) {
    const n = await attempt(ItemService.MoveCategory(type, from, to))
    if (n === undefined) return
    open = openTo(renamed(open, from, to), to)
    app.notify(t('categories.moved', { from, to }) + (n ? ` (${counted(n)})` : ''))
  }

  function renameCategory(path: string) {
    ask({
      title: t('categories.rename', { path }),
      value: levelOf(path),
      action: t('common.rename'),
      category: true,
      answer: (name) => moveCategory(path, joinPath(parentOf(path), name)),
    })
  }

  function moveCategoryTo(path: string) {
    ask({
      title: t('categories.move', { path }),
      message: t('categories.move.hint'),
      value: path,
      action: t('common.move'),
      options: paths.filter((p) => !under(p, path)).map((p) => joinPath(p, levelOf(path))),
      category: true,
      answer: (to) => moveCategory(path, to),
    })
  }

  /** mergeCategory moves a category's items and lower levels into one that exists (decision 0109). */
  function mergeCategory(path: string) {
    const targets = mergeTargets(paths, path)
    const known = new Set(targets.map((p) => p.toLowerCase()))
    ask({
      title: t('categories.merge', { path }),
      message: t('categories.merge.hint', { items: typesName(kind).toLowerCase() }),
      action: t('categories.merge.action'),
      options: targets,
      category: true,
      check: (s) => (normalizeCategory(s) && !known.has(normalizeCategory(s).toLowerCase()) ? t('categories.merge.unknown') : ''),
      answer: async (to) => {
        const n = await attempt(ItemService.MoveCategory(type, path, to))
        if (n === undefined) return
        open = openTo(renamed(open, path, to), joinPath(to, 'x'))
        app.notify(t('categories.merged', { from: path, to }) + (n ? ` (${counted(n)})` : ''))
      },
    })
  }

  /** The address query of a category's items, as a saved filter keeps it. */
  const categoryQuery = (path: string) => new URLSearchParams({ category: path }).toString()

  function pinned(path: string): boolean {
    const want = categoryQuery(path)
    return savedFilters().some((f) => f.type === type && f.query === want)
  }

  async function pinCategory(path: string) {
    const name = levelOf(path)
    if (await saveFilter(name, type, categoryQuery(path))) app.notify(t('categories.pinned', { name }))
  }

  /** showCategory goes to the list of a category's items, the other filters kept. */
  function showCategory(path: string) {
    setView(false)
    go(withQueries({ category: path, uncategorized: '', text: '' }))
  }

  /** The list is filtered: the tree leaves out the categories with nothing in them. */
  let treeFiltered = $derived(hasFilter(q))

  async function removeCategory(path: string, to: string) {
    const n = await attempt(ItemService.RemoveCategory(type, path, to))
    if (n === undefined) return
    open = new Set([...open].filter((k) => !(k.startsWith('c:') && under(k.slice(2), path))))
    if (n) open = openTo(renamed(open, path, to), to ? joinPath(to, 'x') : '')
    app.notify(
      !n
        ? t('categories.removed', { path })
        : to
          ? t('categories.removed_into', { path, count: counted(n), to })
          : t('categories.removed_none', { path, count: counted(n) }),
    )
  }


  // The filter field (decision 0107): words filter the title and text as
  // they are typed; a #word becomes the tag chip on Space or Enter. Typing
  // replaces the address, so Back does not step through every letter.
  let field = $state('')
  let fieldEl: HTMLInputElement | undefined = $state()
  $effect(() => {
    const text = q.text ?? ''
    if (document.activeElement !== fieldEl && parseFilter(field).text !== text) field = text
  })

  function applyField(all: boolean) {
    let s = field
    // A #word being typed waits for Space or Enter.
    if (!all) s = s.replace(/(^|\s)#\S*$/, '$1')
    const { text, tag } = parseFilter(s)
    const set: Record<string, string> = { text }
    if (tag) {
      set.tag = tag
      field = text ? text + ' ' : ''
    }
    const to = withQueries(set)
    if (location.hash !== to) location.replace(to)
  }
  const typed = debounce(() => applyField(false), 300)

  function fieldKey(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault()
      applyField(true)
    } else if (e.key === ' ' && /(^|\s)#\S+$/.test(field)) queueMicrotask(() => applyField(true))
  }

  // The chips' choices.
  let notebookOptions = $derived(notebooks.map((n) => ({ value: n.slug, label: n.name || n.slug })))
  let tagOptions = $derived([
    ...tags.map((tg) => ({ value: tg.name, label: '#' + tg.name, count: tg.count })),
    ...(q.tag && !tags.some((tg) => tg.name === q.tag) ? [{ value: q.tag, label: '#' + q.tag }] : []),
  ])
  let categoryChoices = $derived([
    { value: '-', label: t('items.no_category') },
    ...categoryOptions(categories).map((c) => ({ value: c.name, label: c.label, count: c.count, depth: c.depth })),
    ...(category && !categories.some((c) => c.name.toLowerCase() === category.toLowerCase()) ? [{ value: category, label: category }] : []),
  ])
  // i18n: items.period.*
  let periodOptions = $derived(periods.map((p) => ({ value: p, label: tx(`items.period.${p}`) })))
  let archivedOptions = $derived([
    { value: 'only', label: t('items.archived_only') },
    { value: 'include', label: t('items.archived_both') },
  ])

  // Rows by date (decision 0107), on the date the list is sorted by; a
  // list sorted by title is not cut.
  let dateOf = $derived(sort.startsWith('title') ? null : sort.startsWith('created') ? (it: ItemSummary) => it.created : (it: ItemSummary) => it.updated)
  let groups = $derived(groupRows(items, dateOf, new Date(), weekStart))

  function groupLabel(g: DateGroup): string {
    switch (g.kind) {
      case 'week':
        return t('items.group.week')
      case 'month':
        return t('items.group.month')
      case 'month-of':
        return new Date(2000, g.month, 1).toLocaleDateString(locale(), { month: 'long' })
      case 'year':
        return String(g.year)
    }
  }

  function shortDate(it: ItemSummary): string {
    const d = new Date(dateOf ? dateOf(it) : it.updated)
    const sameYear = d.getFullYear() === new Date().getFullYear()
    return d.toLocaleDateString(locale(), sameYear ? { month: 'short', day: 'numeric' } : { month: 'short', day: 'numeric', year: 'numeric' })
  }
</script>

<div class="split" class:open={!!selected || !!editing} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <section class="pane">
    {#if !app.mobile}<Splitter column="items.list" label={t('items.resize_list')} />{/if}
    <div class="toolbar">
      <h1>{type ? typesName(type) : t('nav.items')}</h1>
      <span class="n">{items.length.toLocaleString(locale())}</span>
      <span class="spacer"></span>
      {#if type === 'bookmark'}
        {#if browsers}
          <IconButton icon={FileInput} label={t('bookmarks.import.title')} onclick={() => (importing = true)} />
          <IconButton icon={FileOutput} label={t('bookmarks.export')} onclick={exportBookmarks} />
          <IconButton icon={RefreshCw} label={t('browsersync.title')} onclick={() => (syncing = true)} />
        {/if}
        <IconButton
          kind="primary"
          icon={Plus}
          label={t('nav.new', { type: typeName('bookmark') })}
          onclick={() => (app.addBookmark = { notebook: q.notebook ?? '', category })}
        />
      {:else if type === 'board'}
        <IconButton kind="primary" icon={Plus} label={t('nav.new', { type: typeName('board') })} onclick={() => newBoard(q.notebook ?? '')} />
      {:else if type}
        <IconButton kind="primary" icon={Plus} label={t('nav.new', { type: typeName(type) })} onclick={() => openDraft(ItemService.New(type, q.notebook ?? ''))} />
      {/if}
    </div>
    <label class="field">
      <Search size={15} />
      <input
        bind:this={fieldEl}
        bind:value={field}
        oninput={typed}
        onkeydown={fieldKey}
        placeholder={t('items.filter.placeholder')}
        aria-label={t('items.filter.label')}
        spellcheck="false"
      />
    </label>
    <div class="chips">
      <ChipSelect label={t('items.notebook')} value={q.notebook ?? ''} options={notebookOptions} onpick={(v) => go(withQuery('notebook', v))} />
      <ChipSelect label={t('items.tag')} value={q.tag ?? ''} options={tagOptions} onpick={(v) => go(withQuery('tag', v))} />
      {#if categorized(type)}
        <ChipSelect
          label={t('items.category')}
          value={q.uncategorized ? '-' : category}
          options={categoryChoices}
          onpick={(v) => go(v === '-' ? withQueries({ category: '', uncategorized: '1' }) : withQueries({ category: v, uncategorized: '' }))}
        />
      {/if}
      {#if statusChoices}
        <ChipSelect
          label={type === 'bookmark' ? t('items.read_status') : t('items.status')}
          value={status}
          options={statusChoices.map((s) => ({ value: s, label: statusName(s) }))}
          onpick={(v) => go(withQuery('status', v))}
        />
      {/if}
      <ChipSelect label={t('items.period')} value={q.period ?? ''} options={periodOptions} onpick={(v) => go(withQuery('period', v))} />
      <ChipSelect label={t('items.archived_filter')} value={q.archived ?? ''} options={archivedOptions} onpick={(v) => go(withQuery('archived', v))} />
      <Chip label={t('items.pinned_only')} icon={Pin} active={q.only === 'pinned'} onclick={() => go(withQuery('only', q.only === 'pinned' ? '' : 'pinned'))} />
    </div>
    <div class="row order">
      {#if sel.ids.length && manage}
      <ItemActions
        count={sel.ids.length}
        categorized={categorized(type)}
        {notebooks}
        onaction={(a) => act(a, sel.ids)}
        onclear={() => (sel = none)}
      />
      {:else}
      <select class="sort" value={sort} onchange={(e) => setOrder({ sort: e.currentTarget.value as Order['sort'], pinnedFirst })} aria-label={t('items.sort')}>
        {#each sorts as [v, label] (v)}<option value={v}>{t(label)}</option>{/each}
      </select>
      <span class="spacer"></span>
      <IconButton
        flat
        size={16}
        icon={pinnedFirst ? Pin : PinOff}
        label={pinnedFirst ? t('items.pinned_top.on') : t('items.pinned_top.off')}
        pressed={pinnedFirst}
        onclick={() => setOrder({ sort, pinnedFirst: !pinnedFirst })}
      />
      {#if manage && hasFilter(q) && !saved}
        <IconButton
          flat
          size={16}
          icon={ListFilterPlus}
          label={t('items.save_filter')}
          onclick={() => (naming = defaultName(type, q, typesName, (slug) => notebooks.find((n) => n.slug === slug)?.name || slug))}
        />
      {/if}
      {#if treeView}
        <span class="views">
          <IconButton flat size={16} icon={EyeOff} label={t('categories.hide_empty')} pressed={hideEmpty} onclick={() => (hideEmpty = !hideEmpty)} />
          <IconButton
            flat
            size={16}
            icon={anyOpen ? ChevronsDownUp : ChevronsUpDown}
            label={anyOpen ? t('categories.collapse') : t('categories.expand')}
            onclick={() => (open = anyOpen ? new Set() : new Set([...paths.map(treeKey), 'none']))}
          />
          {#if manage}<IconButton flat size={16} icon={FolderPlus} label={t('categories.new')} onclick={() => newCategory('')} />{/if}
        </span>
      {/if}
      {#if categorized(type)}
        <Segmented
          label={t('items.view')}
          value={treeView ? 'tree' : 'list'}
          options={[
            { id: 'list', label: t('items.view.list'), icon: List, iconOnly: true },
            { id: 'tree', label: t('items.view.tree'), icon: ListTree, iconOnly: true },
          ]}
          onchange={(v) => setView(v === 'tree')}
        />
      {/if}
      {/if}
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    {#if treeView}
    <CategoryTree
      kind={type}
      nodes={tree}
      {items}
      bind:open
      {hideEmpty}
      {selected}
      picked={sel.ids}
      {manage}
      filtered={treeFiltered}
      expand={!!q.text}
      {pinned}
      hrefFor={(id) => withQuery('id', id)}
      onitem={clickItem}
      onitemmenu={itemMenu}
      onshow={showCategory}
      onnew={newCategory}
      onrename={renameCategory}
      onmove={moveCategoryTo}
      onmerge={mergeCategory}
      onpin={pinCategory}
      ondelete={(path, count) => (removing = { path, count })}
      ondropcategory={async (from, to) => (await mayMove(from, to, paths)) && moveCategory(from, to)}
      ondropitems={fileIn}
    />
    {:else}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <ul class="rows" tabindex="0" onkeydown={(e) => key(e)}>
      {#each groups as g, gi (gi)}
        {#if g.group}<li class="group section-label" aria-hidden="true">{groupLabel(g.group)}</li>{/if}
        {#each g.rows as it (it.id)}
          {@const tg = shownTags(it.tags)}
          <li class="item" class:selected={it.id === selected} class:picked={sel.ids.includes(it.id)}>
            <a
              href={withQuery('id', it.id)}
              onclick={(e) => clickItem(e, it.id)}
              oncontextmenu={(e) => {
                if (!manage) return
                e.preventDefault()
                itemMenu(it, e.clientX, e.clientY)
              }}
            >
              <span class="line">
                {#if it.type === 'bookmark'}<Favicon url={it.url ?? ''} size={16} />{:else if !type}<TypeIcon type={it.board ? 'board' : it.type} size={14} label />{/if}
                {#if it.pinned}<span class="pin" title={t('items.pin.label')} aria-label={t('items.pin.label')}><Pin size={13} /></span>{/if}
                {#if it.published}<span class="pin" title={t('items.published')} aria-label={t('items.published.label')}><Globe size={13} /></span>{/if}
                <strong class="title">{it.title || t('items.untitled')}</strong>
                <span class="date">{shortDate(it)}</span>
              </span>
              {#if it.type === 'bookmark' && it.url}<span class="excerpt site">{siteLabel(it.url)}</span>
              {:else if it.excerpt}<span class="excerpt">{it.excerpt}</span>{/if}
              {#if it.category || it.status || tg.shown.length}
                <span class="meta">
                  {#if it.category}
                    <span class="category">{#each crumbs(it.category) as c, i (c.path)}{#if i}<span class="sep">›</span>{/if}{c.label}{/each}</span>
                  {/if}
                  {#if it.status}<span class="status">{statusName(it.status)}{#if it.status === 'scheduled' && it.date}{' · '}{dayShort(it.date)}{/if}</span>{/if}
                  {#each tg.shown as tag (tag)}<span class="tag">#{tag}</span>{/each}
                  {#if tg.more}<span class="more">+{tg.more}</span>{/if}
                </span>
              {/if}
            </a>
            {#if it.type === 'bookmark' && it.url}
              <button class="open-url" title={t('bookmarks.open_browser')} aria-label={t('bookmarks.open_browser')} onclick={() => openURL(it.url ?? '')}><ExternalLink size={14} /></button>
            {/if}
          </li>
        {/each}
      {:else}
        <li class="empty">{t('items.empty')}</li>
      {/each}
    </ul>
    {/if}
  </section>
  {/if}
  <section class="detail">
    {#if selected || editing}
      {#if app.mobile}
        <a class="back" href={withQuery('id', '')}><ChevronLeft size={20} />{type ? typesName(type) : t('nav.items')}</a>
      {/if}
      {#if selected}
        {#key selected}<ItemView id={selected} edit={editing} />{/key}
      {:else}
        <!-- a new item: nothing saved yet, so no properties beside it -->
        {#key editing}<Edit id={editing} embedded panels={['list']} />{/key}
      {/if}
    {:else}
      <p class="empty">{t('items.select')}</p>
    {/if}
  </section>
</div>

{#if importing}<ImportBookmarksDialog onclose={() => (importing = false)} />{/if}
{#if syncing}<BrowserSyncDialog onclose={() => (syncing = false)} />{/if}
{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if prompt}
  {@const p = prompt}
  <PromptDialog
    title={p.title}
    message={p.message}
    value={p.value}
    action={p.action}
    options={p.options}
    check={p.check ? (s) => categoryProblem(s) || p.check!(s) : p.category ? categoryProblem : (s) => (s.includes(',') ? t('items.tag.one') : '')}
    normalize={p.category ? normalizeCategory : (s) => s.trim()}
    onanswer={(v) => {
      const answer = p.answer // p follows prompt: read it before closing
      prompt = null
      if (v !== null) answer(v)
    }}
  />
{/if}
{#if naming !== null}
  <PromptDialog
    title={t('items.save_filter')}
    message={t('items.save_filter.message')}
    value={naming}
    action={t('common.save')}
    requireChange={false}
    check={(s) => (s.trim().length > 80 ? t('items.save_filter.long') : '')}
    onanswer={(v) => {
      naming = null
      if (v !== null) keepFilter(v)
    }}
  />
{/if}
{#if removing}
  {@const r = removing}
  <RemoveCategoryDialog
    path={r.path}
    count={r.count}
    {kind}
    onanswer={(to) => {
      const path = r.path // r follows removing: read it before closing
      removing = null
      if (to !== null) removeCategory(path, to)
    }}
  />
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, minmax(18rem, 26rem)) minmax(0, 1fr);
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: minmax(0, 1fr);
  }
  .pane {
    position: relative;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    padding: 1rem 0 0;
    min-height: 0;
    min-width: 0;
  }
  .pane > .toolbar,
  .pane > .field,
  .chips,
  .pane > p {
    margin-right: 1rem;
    margin-left: 1rem;
  }
  .pane > .toolbar {
    align-items: baseline;
    gap: 0.5rem;
  }
  .toolbar .n {
    color: var(--fg-faint);
    font-size: var(--text-lg);
  }
  .field {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.5rem;
    margin-bottom: 0.6rem;
    padding: 0 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .field:focus-within {
    border-color: var(--accent);
  }
  .field input {
    flex: 1;
    min-width: 0;
    padding-right: 0;
    padding-left: 0;
    border: none;
    background: transparent;
    box-shadow: none;
    outline: none;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
    margin-bottom: 0.5rem;
  }
  .pane > .order {
    gap: 0.15rem;
    margin-bottom: 0.25rem;
    padding: 0 0.75rem 0 1rem;
    flex-wrap: nowrap;
    min-height: 2.25rem; /* the Actions bar in its place moves no row */
  }
  .order > :global(.selection) {
    flex: 1;
    align-self: stretch;
  }
  .sort {
    min-width: 0;
    padding: 0.2rem 1.6rem 0.2rem 0.4rem;
    border-color: transparent;
    background-color: transparent;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    box-shadow: none;
  }
  .sort:hover {
    border-color: var(--border);
  }
  .views {
    display: inline-flex;
    margin-left: 0.25rem;
    padding-left: 0.25rem;
    border-left: 1px solid var(--border);
  }
  ul {
    overflow-y: auto;
    flex: 1;
    margin: 0;
    padding: 0 0.5rem 0.5rem;
    border-top: 1px solid var(--border);
    list-style: none;
  }
  ul:focus {
    outline: none;
  }
  .group {
    padding: 1rem 0.5rem 0.35rem;
  }
  .item > a {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.55rem 0.75rem;
    border-radius: var(--radius);
    color: var(--fg);
    text-decoration: none;
  }
  .item > a:hover {
    background: var(--bg-hover);
  }
  .item.selected > a {
    background: var(--accent-soft);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .line {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    min-width: 0;
  }
  .pin {
    display: inline-flex;
    flex: none;
    color: var(--accent);
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .date {
    flex: none;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  .excerpt {
    overflow: hidden;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .site {
    color: var(--fg-faint);
  }
  li.item {
    position: relative;
  }
  .open-url {
    position: absolute;
    right: 0.4rem;
    bottom: 0.45rem;
    display: none;
    align-items: center;
    padding: 0.2rem;
    border: none;
    border-radius: 4px;
    background: var(--bg);
    color: var(--fg-muted);
    cursor: pointer;
  }
  li.item:hover .open-url,
  .open-url:focus-visible {
    display: inline-flex;
  }
  .open-url:hover {
    color: var(--accent);
  }
  :global(html.mobile) .open-url {
    display: inline-flex;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
    overflow: hidden;
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .category {
    color: var(--accent);
    font-weight: 600;
  }
  .sep {
    margin: 0 0.2rem;
    opacity: 0.7;
  }
  .meta .tag {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--tag-bg);
    color: var(--tag);
  }
  .status {
    padding: 0 0.4rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
  }
  .more {
    color: var(--fg-faint);
  }
  .empty {
    padding: 1rem 0.5rem;
    color: var(--fg-muted);
  }
  li.picked > a {
    background: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  .detail {
    min-width: 0;
    overflow: hidden;
  }
  .back {
    display: none;
  }

  /* The phone: one pane at a time. */
  /* minmax(0, …): a long excerpt line ends in … instead of widening the
     screen past the phone's edge (the toolbar went off to the right). */
  :global(html.mobile) .split {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .split.open > .pane,
  :global(html.mobile) .split:not(.open) > .detail {
    display: none;
  }
  :global(html.mobile) .pane {
    border-right: none;
    padding-top: 0.75rem;
  }
  :global(html.mobile) .pane > .toolbar,
  :global(html.mobile) .pane > .field,
  :global(html.mobile) .chips {
    margin-right: 0.9rem;
    margin-left: 0.9rem;
  }
  :global(html.mobile) .item > a {
    padding: 0.7rem 0.6rem;
  }
  :global(html.mobile) .detail {
    display: flex;
    flex-direction: column;
  }
  :global(html.mobile) .detail > :global(:last-child) {
    flex: 1;
    min-height: 0;
  }
  :global(html.mobile) .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.6rem 0.5rem 0.2rem;
  }
</style>
