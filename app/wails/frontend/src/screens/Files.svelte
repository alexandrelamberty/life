<script lang="ts">
  // Files (decision 0076): a file manager over the network shares of
  // Settings → Network shares. Redesigned in v0.9 (decisions 0104, 0105):
  //
  // - on the left the locations (each share's protocol and whether it
  //   answers, its folders as a compact tree without system folders), the
  //   pinned folders and how full each share is (components/files/Locations);
  // - in the middle the folder: its path as the title, a search inside it,
  //   a list sortable by name, kind, size and date or a grid, a check box
  //   on each row and a bar for what is selected (download, move, link,
  //   delete), drop to upload;
  // - on the right the file open (components/files/FilePreview): its viewer,
  //   a PDF with its pages and zoom, its details, links and tags.
  //
  // Moving inside a share (decision 0086): Move to… or rows dragged onto a
  // folder of the list, the tree or the path. On the phone, the folder or
  // the file, one at a time, and a menu of shares.
  import { locale, t } from '../lib/i18n.svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Download from '@lucide/svelte/icons/download'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import Link2 from '@lucide/svelte/icons/link-2'
  import List from '@lucide/svelte/icons/list'
  import Pin from '@lucide/svelte/icons/pin'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Search from '@lucide/svelte/icons/search'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Upload from '@lucide/svelte/icons/upload'
  import X from '@lucide/svelte/icons/x'
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import ChooseItem from '../components/ChooseItem.svelte'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import FilePreview from '../components/files/FilePreview.svelte'
  import Locations from '../components/files/Locations.svelte'
  import TypeBadge from '../components/files/TypeBadge.svelte'
  import IconButton from '../components/IconButton.svelte'
  import MoveToFolder from '../components/MoveToFolder.svelte'
  import NameDialog from '../components/NameDialog.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import {
    FileService,
    ShareService,
    UI,
    events,
    message,
    on,
    type FileEntry,
    type FileListing,
    type PinnedFolder,
    type SearchResult,
    type ShareStatus,
    type ShareView,
  } from '../lib/api'
  import { humanSize, fileBase64 } from '../lib/attach'
  import {
    baseName,
    canMoveInto,
    crumbs,
    fileEmbed,
    filesHref,
    isPinned,
    isSystemName,
    joinPath,
    movedTo,
    parentPath,
    kindText,
    matches,
    moveNotice,
    nextSort,
    readSort,
    sortEntries,
    sortText,
    togglePin,
    totalSize,
    type Sort,
    type SortKey,
  } from '../lib/files'
  import { dragged, kept, moveData, moveType, mods, none, select, selecting, type Selection } from '../lib/move'
  import { href } from '../lib/route'
  import { kindLabel } from '../lib/shares'
  import { app, confirmDialog, go, goReplace } from '../lib/state.svelte'

  let { share = '', path = '', file = '' }: { share?: string; path?: string; file?: string } = $props()

  // Kept on this device: list or grid, the sort, system folders shown.
  const viewKey = 'files.view'
  const sortKey = 'files.sort'
  const hiddenKey = 'files.show-hidden'
  const kept_ = (k: string) => {
    try {
      return localStorage.getItem(k)
    } catch {
      return null
    }
  }
  const keep = (k: string, v: string) => {
    try {
      localStorage.setItem(k, v)
    } catch {
      /* private mode: not kept */
    }
  }

  let shareList = $state<ShareView[] | null>(null)
  let hiddenShares = $state(new Set<string>())
  let listing = $state<FileListing | null>(null)
  let error = $state('')
  let loading = $state(false)
  let busy = $state('')
  let picker: HTMLInputElement | undefined = $state()
  let status: Record<string, ShareStatus | undefined> = $state({})
  let pins: PinnedFolder[] = $state([])
  let counts: Record<string, number> = $state({})
  let view = $state(kept_(viewKey) === 'grid' ? 'grid' : 'list')
  let sort: Sort = $state(readSort(kept_(sortKey)))
  let showHidden = $state(kept_(hiddenKey) === '1')
  let query = $state('')
  // The dialogs: a name for a new folder or a rename, an item to attach to,
  // what to link (decision 0105), a menu of a row.
  let naming: { title: string; value: string; action: string; done: (name: string) => Promise<void> } | null = $state(null)
  let attaching: FileEntry | null = $state(null)
  let linking: string[] | null = $state(null)
  let rowMenu: { x: number; y: number; entry: FileEntry } | null = $state(null)
  // Moving (decision 0086): the rows selected (their paths), the paths
  // being dragged and the folder under them, the paths Move to… is for.
  let sel: Selection = $state(none)
  let dragging: { share: string; paths: string[] } | null = $state(null)
  let dropAt: string | null = $state(null)
  let moving: string[] | null = $state(null)
  let preview: FilePreview | undefined = $state()
  let locations: Locations | undefined = $state()

  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  let desktop = $derived(!app.mobile)
  let entries = $derived(listing?.entries ?? [])
  let selected = $derived(file ? (entries.find((e) => e.name === file && !e.dir) ?? null) : null)
  let shown = $derived(sortEntries(entries.filter((e) => (showHidden || !isSystemName(e.name)) && matches(e, query)), sort))
  let hiddenHere = $derived(showHidden ? 0 : entries.filter((e) => isSystemName(e.name)).length)
  let order = $derived(shown.map((e) => e.path))
  let picked = $derived(entries.filter((e) => sel.ids.includes(e.path)))
  let pickedSize = $derived(totalSize(picked))
  let treeWidth = $derived(app.columnWidths['files.tree'])
  let withTree = $derived(desktop && !!shareList?.length)
  let current = $derived(shareList?.find((s) => s.name === share) ?? null)
  let here = $derived(path ? baseName(path) : share)
  let pinned = $derived(isPinned(pins, share, path))

  // Rows no longer shown (another folder, a refresh, the search) leave the selection.
  $effect(() => {
    const k = kept(sel, order)
    if (k !== sel) sel = k
  })

  // The shares; without one in the route, the first. Then whether each
  // answers and how full it is, and the pinned folders.
  $effect(() => {
    ShareService.List()
      .then((v) => {
        // Shares hidden in Settings → Network shares (the backups' one, say) stay out of Files.
        const all = v ?? []
        hiddenShares = new Set(all.filter((s) => s.hidden).map((s) => s.name))
        shareList = all.filter((s) => !s.hidden)
        if ((!share || hiddenShares.has(share)) && shareList.length) goReplace(filesHref(shareList[0].name))
        checkShares()
      })
      .catch((e) => {
        shareList = []
        error = message(e)
      })
    FileService.PinnedFolders()
      .then((p) => (pins = p ?? []))
      .catch(() => {})
  })

  function checkShares() {
    for (const s of shareList ?? []) {
      FileService.Status(s.name)
        .then((st) => {
          if (st) status = { ...status, [s.name]: st }
        })
        .catch(() => {})
    }
  }

  // The folder, again when the route names another.
  let loaded = ''
  $effect(() => {
    const key = share + '\0' + path
    if (!share || key === loaded) return
    loaded = key
    query = ''
    load()
  })

  async function load() {
    const want = share + '\0' + path
    loading = true
    try {
      const l = await FileService.List(share, path)
      if (want !== share + '\0' + path) return
      listing = l
      error = ''
      counts = {}
      if (l?.entries?.some((e) => e.dir)) {
        FileService.Counts(share, path)
          .then((c) => {
            if (want === share + '\0' + path) counts = Object.fromEntries((c ?? []).map((x) => [x.path, x.count]))
          })
          .catch(() => {})
      }
    } catch (e) {
      if (want !== share + '\0' + path) return
      listing = null
      error = message(e)
    } finally {
      loading = false
    }
  }

  function refresh() {
    load()
    locations?.reload(share, path)
    checkShares()
  }

  async function act<T>(label: string, p: () => Promise<T>, done = ''): Promise<T | undefined> {
    busy = label
    try {
      const v = await p()
      if (done) app.notify(done)
      return v
    } catch (e) {
      app.notify(message(e), true)
      return undefined
    } finally {
      busy = ''
    }
  }

  let embed = $derived(
    selected
      ? {
          ...fileEmbed(share, selected, { height: '100%' }),
          open: canOpen ? () => openFile(selected!) : undefined,
          popOut: desktop ? () => popOut(selected!) : undefined,
        }
      : null,
  )

  function openFile(e: FileEntry) {
    act('open', () => FileService.Open(share, e.path))
  }

  function popOut(e: FileEntry) {
    act('pop', () => UI.OpenShareFile(share, e.path))
  }

  async function save(e: FileEntry) {
    const ok = await act('save', () => UI.SaveShareFile(share, e.path))
    if (ok) app.notify(t('files.saved', { name: e.name }))
  }

  // Download of several (desktop): into a folder chosen once.
  async function saveAll(list: FileEntry[]) {
    const files = list.filter((e) => !e.dir)
    if (files.length === 1) return save(files[0])
    if (!files.length) return
    const dir = await act('choose', () => UI.ChooseFolder(t('files.download_to')))
    if (!dir) return
    const n = await act('save', () => FileService.SaveInto(share, files.map((e) => e.path), dir))
    if (n) app.notify(t('files.downloaded', { n }))
  }

  function newFolder() {
    naming = {
      title: t('files.new_folder'),
      value: '',
      action: t('files.make'),
      done: async (name) => {
        if (await act('mkdir', () => FileService.Mkdir(share, path, name))) {
          await load()
          locations?.reload(share, path)
        }
      },
    }
  }

  function rename(e: FileEntry) {
    naming = {
      title: t('files.rename', { name: e.name }),
      value: e.name,
      action: t('common.rename'),
      done: async (name) => {
        const n = await act('rename', () => FileService.Rename(share, e.path, name))
        if (!n) return
        await load()
        if (e.dir) {
          locations?.reload(share, path)
          pins = (await FileService.PinnedFolders().catch(() => pins)) ?? []
        }
        if (file === e.name) go(filesHref(share, path, n.name))
      },
    }
  }

  async function remove(list: FileEntry[]) {
    if (!list.length) return
    const one = list.length === 1 ? list[0] : null
    const ok = await confirmDialog({
      title: one ? t('files.delete.title', { name: one.name }) : t('files.delete.title_n', { n: list.length }),
      message: one ? t(one.dir ? 'files.delete.folder' : 'files.delete.file', { name: one.name, share }) : t('files.delete.many', { n: list.length, share }),
      confirm: t('common.delete'),
      danger: true,
    })
    if (!ok) return
    let done = 0
    for (const e of list) {
      if ((await act('delete', () => FileService.Remove(share, e.path))) === undefined) break
      done++
    }
    if (done) app.notify(one ? t('files.deleted', { name: one.name }) : t('files.deleted_n', { n: done }))
    sel = none
    await load()
    if (list.some((e) => e.dir)) {
      locations?.reload(share, path)
      pins = (await FileService.PinnedFolders().catch(() => pins)) ?? []
    }
    if (list.some((e) => e.name === file)) go(filesHref(share, path))
  }

  async function attachTo(item: SearchResult | null) {
    const e = attaching
    attaching = null
    if (!item || !e) return
    const a = await act('attach', () => FileService.AttachTo(item.ref, share, e.path))
    if (!a) return
    app.changed()
    app.notify(t('files.attached', { name: e.name, item: item.title || t('files.the_item') }))
  }

  // Link to… (decision 0105): the files are linked to the item chosen.
  async function linkTo(item: SearchResult | null) {
    const paths = linking
    linking = null
    if (!item || !paths?.length) return
    const n = await act('link', () => FileService.Link(share, paths, item.ref))
    if (!n) return
    app.notify(n === 1 ? t('files.linked_one', { name: baseName(paths[0]), item: item.title || t('files.the_item') }) : t('files.linked', { n, item: item.title || t('files.the_item') }))
    sel = none
    await load()
    preview?.reload()
  }

  async function setPins(next: PinnedFolder[]) {
    const p = await act('pin', () => FileService.SetPinnedFolders(next))
    if (p) pins = p
  }

  function uploaded(list: (FileEntry | null)[]) {
    const n = list.filter(Boolean).length
    if (n) app.notify(n === 1 ? t('files.uploaded_one', { name: list.find(Boolean)!.name }) : t('files.uploaded', { n }))
  }

  async function upload() {
    if (!desktop) return picker?.click()
    const paths = await act('choose', () => UI.ChooseFiles(t('files.upload_to', { where: joinPath(share, path) })))
    if (paths?.length) await uploadPaths(paths)
  }

  async function uploadPaths(paths: string[]) {
    const done = await act('upload', () => FileService.Upload(share, path, paths))
    if (done) uploaded(done)
    await load()
  }

  // The phone: files picked with the system's picker, sent as base64.
  async function picked_(files: FileList | null) {
    if (!files?.length) return
    const done: (FileEntry | null)[] = []
    for (const f of files) {
      const data = await fileBase64(f)
      const e = await act('upload', () => FileService.UploadData(share, path, f.name, data))
      if (!e) break
      done.push(e)
    }
    if (picker) picker.value = ''
    uploaded(done)
    await load()
  }

  // Files dropped from the file manager anywhere on the folder (desktop).
  $effect(() => {
    if (!desktop) return
    return on(events.filesDropped, (d: { paths: string[]; target?: string }) => {
      if (d.target === 'files' && d.paths?.length && share) uploadPaths(d.paths)
    })
  })

  function rowClick(ev: MouseEvent, e: FileEntry) {
    const m = mods(ev)
    if (desktop && selecting(m)) {
      ev.preventDefault()
      sel = select(sel, e.path, order, m)
      return
    }
    sel = none
    opened(e)
  }

  // The check box: adds or takes away one row, Shift a range.
  function check(ev: MouseEvent, e: FileEntry) {
    ev.stopPropagation()
    sel = select(sel, e.path, order, { toggle: true, range: ev.shiftKey })
  }

  function checkAll() {
    sel = sel.ids.length === order.length ? none : { ids: [...order], anchor: order[0] ?? '' }
  }

  function dragPaths(ev: DragEvent, sh: string, paths: string[]) {
    if (!desktop || !ev.dataTransfer) return
    ev.dataTransfer.setData(moveType('file'), moveData('file', paths))
    ev.dataTransfer.effectAllowed = 'move'
    dragging = { share: sh, paths }
  }

  const dragStart = (ev: DragEvent, e: FileEntry) => dragPaths(ev, share, dragged(sel, e.path))

  function dragEnd() {
    dragging = null
    dropAt = null
  }

  // A folder of the list or of the path above, while rows are dragged.
  function dragOver(ev: DragEvent, dir: string) {
    if (dragging?.share !== share || !canMoveInto(dragging.paths, dir)) return
    ev.preventDefault()
    if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'move'
    dropAt = dir
  }

  function dragLeave(ev: DragEvent, dir: string) {
    const to = ev.relatedTarget as Node | null
    if (to && (ev.currentTarget as Node).contains(to)) return
    if (dropAt === dir) dropAt = null
  }

  function dropOn(ev: DragEvent, dir: string) {
    const d = dragging
    dragEnd()
    if (d?.share !== share || !canMoveInto(d.paths, dir)) return
    ev.preventDefault()
    move(share, d.paths, dir)
  }

  async function move(sh: string, paths: string[], dir: string) {
    const r = await act('move', () => FileService.Move(sh, paths, dir))
    if (!r) return
    const n = moveNotice(r, dir ? baseName(dir) : sh)
    if (n.text) app.notify(n.text, n.error)
    sel = none
    // The folder shown may have moved, itself or with one above it.
    const shown = sh === share ? movedTo(path, paths, dir, r.entries ?? []) : path
    if (shown !== path) go(filesHref(share, shown, file))
    else await load()
    // The tree and the pins: the folders moved from and to, when folders moved.
    if (r.entries?.some((e) => e.dir)) {
      for (const from of new Set([...paths.map(parentPath), dir])) locations?.reload(sh, from)
      pins = (await FileService.PinnedFolders().catch(() => pins)) ?? []
    }
    if (file && sh === share && paths.includes(joinPath(path, file)) && r.entries?.some((e) => e.name === file)) go(filesHref(share, path))
  }

  function onKey(ev: KeyboardEvent) {
    if (ev.key === 'Escape' && sel.ids.length && !ev.defaultPrevented && !moving && !naming && !linking && !rowMenu) sel = none
  }

  function opened(e: FileEntry) {
    if (e.dir) go(filesHref(share, e.path))
    else go(filesHref(share, path, e.name))
  }

  function sortBy(k: SortKey) {
    sort = nextSort(sort, k)
    keep(sortKey, sortText(sort))
  }

  function setView(v: string) {
    view = v
    keep(viewKey, v)
  }

  function setHidden(v: boolean) {
    showHidden = v
    keep(hiddenKey, v ? '1' : '0')
  }

  function when(s: string): string {
    if (!s) return ''
    return new Date(s).toLocaleDateString(locale(), { year: 'numeric', month: 'short', day: 'numeric' })
  }

  function sizeOf(e: FileEntry): string {
    if (!e.dir) return humanSize(e.size)
    const n = counts[e.path]
    return n === undefined || n < 0 ? '' : t('files.items', { n })
  }

  function menuFor(e: FileEntry): MenuEntry[] {
    return [
      { label: e.dir ? t('files.open_folder') : t('files.show'), action: () => opened(e) },
      ...(!e.dir && canOpen ? [{ label: t('files.open'), action: () => openFile(e) }] : []),
      ...(!e.dir && desktop ? [{ label: t('files.download'), action: () => save(e) }] : []),
      ...(e.dir
        ? [{ label: isPinned(pins, share, e.path) ? t('files.unpin') : t('files.pin'), action: () => setPins(togglePin(pins, share, e.path)) }]
        : [
            { label: t('files.link_to'), action: () => (linking = [e.path]) },
            { label: t('files.attach'), action: () => (attaching = e) },
          ]),
      null,
      { label: t('common.rename'), action: () => rename(e) },
      { label: t('common.move_to'), action: () => (moving = [e.path]) },
      null,
      { label: t('common.delete'), action: () => remove([e]), danger: true },
    ]
  }

  function openMenu(ev: MouseEvent, e: FileEntry) {
    ev.preventDefault()
    ev.stopPropagation()
    const r = (ev.currentTarget as HTMLElement).getBoundingClientRect()
    rowMenu = ev.type === 'contextmenu' ? { x: ev.clientX, y: ev.clientY, entry: e } : { x: r.left, y: r.bottom + 4, entry: e }
  }

  const columns: { key: SortKey; label: () => string }[] = [
    { key: 'name', label: () => t('files.name') },
    { key: 'kind', label: () => t('files.kind') },
    { key: 'size', label: () => t('files.size') },
    { key: 'modified', label: () => t('files.modified') },
  ]
</script>

<svelte:window onkeydown={onKey} />

<div class="files" class:open={!!selected} class:withtree={withTree} style:--tree-w={treeWidth ? `${treeWidth}px` : null}>
  {#if withTree && shareList}
    <aside class="tree-col">
      <Splitter column="files.tree" label={t('files.resize_folders')} />
      <Locations
        bind:this={locations}
        shares={shareList}
        {share}
        {path}
        {status}
        pins={pins.filter((p) => !hiddenShares.has(p.share))}
        {showHidden}
        {dragging}
        ondropto={(dir) => {
          const d = dragging
          dragEnd()
          if (d) move(d.share, d.paths, dir)
        }}
        ondragfolder={desktop ? (ev, sh, p) => dragPaths(ev, sh, [p]) : undefined}
        ondragend={dragEnd}
        onunpin={(p) => setPins(pins.filter((x) => !(x.share === p.share && x.path === p.path)))}
        onshowhidden={setHidden}
      />
    </aside>
  {/if}

  <section class="folder" data-file-drop-target={desktop && share ? 'files' : undefined}>
    <header class="top">
      {#if !desktop && shareList && shareList.length > 1}
        <select value={share} onchange={(e) => go(filesHref(e.currentTarget.value))} aria-label={t('files.share')}>
          {#each shareList as s (s.name)}<option value={s.name}>{s.name} ({kindLabel(s.kind)})</option>{/each}
        </select>
      {/if}
      {#if share}
        <nav class="crumbs" aria-label={t('files.folder')}>
          {#each crumbs(share, path) as c, i (c.path)}
            {#if i}<ChevronRight size={16} />{/if}
            {#if c.path === path}
              <h1 aria-current="page">{c.label}</h1>
            {:else}
              <a
                href={filesHref(share, c.path)}
                class:drop={dropAt === c.path}
                ondragover={(ev) => dragOver(ev, c.path)}
                ondragleave={(ev) => dragLeave(ev, c.path)}
                ondrop={(ev) => dropOn(ev, c.path)}>{c.label}</a
              >
            {/if}
          {/each}
        </nav>
      {:else}
        <h1>{t('files.title')}</h1>
      {/if}
    </header>

    {#if share}
      <div class="toolbar">
        <label class="search">
          <Search size={16} />
          <input bind:value={query} placeholder={t('files.search_in', { name: here })} aria-label={t('files.search_in', { name: here })} spellcheck="false" />
          {#if query}<IconButton icon={X} label={t('files.clear_search')} onclick={() => (query = '')} size={14} flat />{/if}
        </label>
        {#if desktop}
          <Segmented
            label={t('files.view')}
            value={view}
            onchange={setView}
            options={[
              { id: 'list', label: t('files.view.list'), icon: List, iconOnly: true },
              { id: 'grid', label: t('files.view.grid'), icon: LayoutGrid, iconOnly: true },
            ]}
          />
        {/if}
        <span class="spacer"></span>
        <IconButton icon={Pin} label={pinned ? t('files.unpin_here') : t('files.pin_here')} pressed={pinned} onclick={() => setPins(togglePin(pins, share, path))} />
        <IconButton icon={RefreshCw} label={t('files.refresh')} onclick={refresh} busy={loading} />
        <IconButton icon={FolderPlus} label={t('files.new_folder')} onclick={newFolder} />
        <button class="primary upload" onclick={upload} disabled={busy === 'upload' || busy === 'choose'}><Upload size={16} />{t('files.upload')}</button>
      </div>
    {/if}

    <div class="content">
      {#if shareList && !shareList.length}
        <div class="empty">
          <p>{t('files.no_shares')}</p>
          <p>{@html t('files.add_share', { link: `<a href="${href('settings', 'shares')}">${t('files.add_share.link')}</a>` })}</p>
        </div>
      {:else if error}
        <div class="empty">
          <p class="error">{error}</p>
          {#if current}<p><a href={href('settings', 'shares')}>{t('files.check_share')}</a></p>{/if}
        </div>
      {:else if listing}
        {#if view === 'list' || !desktop}
          <div class="table" role="table" aria-label={here}>
            <div class="row head" role="row">
              <span class="cell check" role="columnheader">
                {#if desktop && order.length}
                  <input
                    type="checkbox"
                    checked={sel.ids.length > 0 && sel.ids.length === order.length}
                    indeterminate={sel.ids.length > 0 && sel.ids.length < order.length}
                    onclick={checkAll}
                    aria-label={t('files.select_all')}
                  />
                {/if}
              </span>
              <span class="cell badge" role="presentation"></span>
              {#each columns as c (c.key)}
                <span class="cell {c.key}" role="columnheader" aria-sort={sort.key === c.key ? (sort.desc ? 'descending' : 'ascending') : 'none'}>
                  <button class="sort" class:on={sort.key === c.key} onclick={() => sortBy(c.key)}>
                    {c.label()}
                    {#if sort.key === c.key}{#if sort.desc}<ArrowDown size={12} />{:else}<ArrowUp size={12} />{/if}{/if}
                  </button>
                </span>
              {/each}
              <span class="cell tools" role="presentation"></span>
            </div>
            {#each shown as e (e.path)}
              <div
                class="row entry"
                role="row"
                tabindex="-1"
                class:current={e.name === file && !e.dir}
                class:picked={sel.ids.includes(e.path)}
                class:drop={e.dir && dropAt === e.path}
                draggable={desktop}
                ondragstart={(ev) => dragStart(ev, e)}
                ondragend={dragEnd}
                ondragover={(ev) => e.dir && dragOver(ev, e.path)}
                ondragleave={(ev) => dragLeave(ev, e.path)}
                ondrop={(ev) => e.dir && dropOn(ev, e.path)}
                oncontextmenu={(ev) => openMenu(ev, e)}
              >
                <span class="cell check" role="cell">
                  {#if desktop}
                    <input type="checkbox" checked={sel.ids.includes(e.path)} onclick={(ev) => check(ev, e)} aria-label={t('files.select_name', { name: e.name })} />
                  {/if}
                </span>
                <span class="cell badge" role="cell"><TypeBadge name={e.name} mime={e.mime} dir={e.dir} /></span>
                <span class="cell name" role="cell" data-drag-image>
                  <button class="open" onclick={(ev) => rowClick(ev, e)} ondblclick={() => !e.dir && canOpen && openFile(e)} title={e.tags?.length ? `${e.name} · ${e.tags.map((x) => '#' + x).join(' ')}` : e.name}>{e.name}</button>
                </span>
                <span class="cell kind muted" role="cell">{kindText(e)}</span>
                <span class="cell size muted" role="cell">{sizeOf(e)}</span>
                <span class="cell modified muted" role="cell">{when(e.modified)}</span>
                <span class="cell tools" role="cell">
                  {#if !e.dir && desktop}<IconButton icon={Download} label={t('files.download_name', { name: e.name })} onclick={() => save(e)} size={15} flat />{/if}
                  {#if !e.dir}<IconButton icon={Link2} label={t('files.link_name', { name: e.name })} onclick={() => (linking = [e.path])} size={15} flat />{/if}
                  <button class="more" aria-label={t('files.more_name', { name: e.name })} title={t('files.more')} aria-haspopup="menu" onclick={(ev) => openMenu(ev, e)}><Ellipsis size={15} /></button>
                </span>
              </div>
            {:else}
              <p class="none muted">{query ? t('files.none_found', { text: query }) : t('files.folder_empty')}</p>
            {/each}
          </div>
        {:else}
          <ul class="grid" aria-label={here}>
            {#each shown as e (e.path)}
              <li
                class:current={e.name === file && !e.dir}
                class:picked={sel.ids.includes(e.path)}
                class:drop={e.dir && dropAt === e.path}
                draggable="true"
                ondragstart={(ev) => dragStart(ev, e)}
                ondragend={dragEnd}
                ondragover={(ev) => e.dir && dragOver(ev, e.path)}
                ondragleave={(ev) => dragLeave(ev, e.path)}
                ondrop={(ev) => e.dir && dropOn(ev, e.path)}
                oncontextmenu={(ev) => openMenu(ev, e)}
              >
                <input class="gcheck" type="checkbox" checked={sel.ids.includes(e.path)} onclick={(ev) => check(ev, e)} aria-label={t('files.select_name', { name: e.name })} />
                <button class="card-btn" onclick={(ev) => rowClick(ev, e)} ondblclick={() => !e.dir && canOpen && openFile(e)} title={e.name}>
                  <span class="thumb">
                    {#if e.viewer === 'image' && e.size < 15 << 20}
                      <img src={e.url} alt="" loading="lazy" />
                    {:else}
                      <TypeBadge name={e.name} mime={e.mime} dir={e.dir} size="lg" />
                    {/if}
                  </span>
                  <span class="gname">{e.name}</span>
                  <span class="gmeta muted">{sizeOf(e) || kindText(e)}</span>
                </button>
              </li>
            {:else}
              <li class="none muted">{query ? t('files.none_found', { text: query }) : t('files.folder_empty')}</li>
            {/each}
          </ul>
        {/if}
        {#if hiddenHere}
          <p class="hidden-note muted">
            {t('filetree.hidden_items', { n: hiddenHere })} · <button class="link" onclick={() => setHidden(true)}>{t('filetree.show')}</button>
          </p>
        {/if}
        {#if desktop}
          <button class="dropzone" onclick={upload}><Upload size={16} />{t('files.drop_here', { name: here })}</button>
        {/if}
      {:else if loading}
        <p class="muted pad">{t('files.connecting', { share })}</p>
      {/if}
    </div>

    {#if listing && !error}
      <footer>
        {#if sel.ids.length}
          <div class="selbar" role="toolbar" aria-label={t('files.selection')}>
            <strong>{t('files.selected', { n: sel.ids.length })}</strong>
            {#if pickedSize}<span class="faint">{humanSize(pickedSize)}</span>{/if}
            {#if desktop && picked.some((e) => !e.dir)}
              <button onclick={() => saveAll(picked)} disabled={busy === 'save'}><Download size={15} />{t('files.download')}</button>
            {/if}
            <button onclick={() => (moving = [...sel.ids])}><FolderInput size={15} />{t('files.move')}</button>
            {#if picked.some((e) => !e.dir)}
              <button onclick={() => (linking = picked.filter((e) => !e.dir).map((e) => e.path))}><Link2 size={15} />{t('files.link_to')}</button>
            {/if}
            <button class="danger" onclick={() => remove(picked)}><Trash2 size={15} />{t('common.delete')}</button>
            <span class="spacer"></span>
            <button class="close" onclick={() => (sel = none)} aria-label={t('files.clear_selection')} title={t('files.clear_selection')}><X size={16} /></button>
          </div>
        {:else}
          <p class="count muted">{t('files.items', { n: shown.length })}{totalSize(shown) ? ' · ' + humanSize(totalSize(shown)) : ''}</p>
        {/if}
      </footer>
    {/if}
    {#if !desktop}<input bind:this={picker} type="file" multiple hidden onchange={(e) => picked_(e.currentTarget.files)} />{/if}
  </section>

  {#if selected && embed}
    <aside class="side">
      <FilePreview
        bind:this={preview}
        {share}
        file={selected}
        {embed}
        {canOpen}
        {busy}
        back={filesHref(share, path)}
        onopen={() => openFile(selected!)}
        onsave={desktop ? () => save(selected!) : undefined}
        onlink={() => (linking = [selected!.path])}
        onrename={() => rename(selected!)}
        onpopout={desktop ? () => popOut(selected!) : undefined}
        onattach={() => (attaching = selected)}
        onmove={() => (moving = [selected!.path])}
        ondelete={() => remove([selected!])}
        onclose={() => go(filesHref(share, path))}
        ontags={load}
      />
    </aside>
  {/if}
</div>

{#if rowMenu}
  <ContextMenu x={rowMenu.x} y={rowMenu.y} entries={menuFor(rowMenu.entry)} onclose={() => (rowMenu = null)} />
{/if}
{#if naming}
  <NameDialog
    title={naming.title}
    value={naming.value}
    action={naming.action}
    onanswer={(name) => {
      const n = naming
      naming = null
      if (name && n) n.done(name)
    }}
  />
{/if}
{#if moving}
  <MoveToFolder
    {share}
    start={path}
    paths={moving}
    onanswer={(dir) => {
      const paths = moving
      moving = null
      if (dir !== null && paths) move(share, paths, dir)
    }}
  />
{/if}
{#if attaching}
  <ChooseItem title={t('files.attach_to', { name: attaching.name })} onanswer={attachTo} />
{/if}
{#if linking}
  <ChooseItem
    any
    action={t('files.link')}
    title={linking.length === 1 ? t('files.link_title', { name: baseName(linking[0]) }) : t('files.link_title_n', { n: linking.length })}
    onanswer={linkTo}
  />
{/if}

<style>
  .files {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    height: 100%;
    min-height: 0;
  }
  .files.withtree {
    grid-template-columns: var(--tree-w, 17rem) minmax(0, 1fr);
  }
  .files.open {
    grid-template-columns: minmax(0, 1fr) 28rem;
  }
  .files.withtree.open {
    grid-template-columns: var(--tree-w, 17rem) minmax(0, 1fr) 28rem;
  }
  @media (min-width: 1600px) {
    .files.withtree {
      grid-template-columns: var(--tree-w, 19rem) minmax(0, 1fr);
    }
    .files.open {
      grid-template-columns: minmax(0, 1fr) 34rem;
    }
    .files.withtree.open {
      grid-template-columns: var(--tree-w, 19rem) minmax(0, 1fr) 34rem;
    }
  }
  .tree-col {
    position: relative;
    border-right: 1px solid var(--border);
    background: var(--pane);
    min-height: 0;
  }
  .folder {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    background: var(--panel);
  }
  .side {
    border-left: 1px solid var(--border);
    background: var(--pane);
    min-height: 0;
    min-width: 0;
  }
  .top {
    padding: 1.1rem 1.5rem 0.4rem;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.5rem;
  }
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    color: var(--fg-faint);
    min-width: 0;
  }
  /* A long folder name wraps, even without spaces, and stays in the column. */
  .crumbs a,
  .crumbs h1 {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .crumbs a {
    color: var(--fg-muted);
    font-size: var(--text-lg);
    text-decoration: none;
    border-radius: var(--radius-sm);
    padding: 0 0.15rem;
  }
  .crumbs a:hover {
    color: var(--fg);
    text-decoration: underline;
  }
  .crumbs a.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  h1 {
    margin: 0;
    font-size: var(--text-xl);
    font-weight: 650;
    color: var(--fg);
  }
  .toolbar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 1.5rem 0.9rem;
    border-bottom: 1px solid var(--border);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    width: min(22rem, 40%);
    padding: 0 0.55rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .search:focus-within {
    border-color: var(--accent);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    padding: 0.45rem 0;
    box-shadow: none;
    outline: none;
  }
  .spacer {
    flex: 1;
  }
  .upload {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding-left: 0.9rem;
    padding-right: 1rem;
  }
  .content {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0 1.5rem 1rem;
  }
  /* The list: a table of rows (check, badge, name, kind, size, modified, tools). */
  .row {
    display: grid;
    position: relative;
    grid-template-columns: 1.6rem 2.4rem minmax(0, 1fr) 7.5rem 6rem 7rem;
    align-items: center;
    column-gap: 0.4rem;
    min-height: 2.9rem;
    border-bottom: 1px solid var(--border);
  }
  .row.head {
    position: sticky;
    top: 0;
    z-index: 1;
    min-height: 2.4rem;
    background: var(--panel);
  }
  .sort {
    border: none;
    background: none;
    padding: 0;
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    cursor: pointer;
  }
  .sort:hover,
  .sort.on {
    color: var(--fg-muted);
  }
  .entry {
    border-radius: var(--radius);
    border-bottom-color: var(--border);
  }
  .entry:hover {
    --tint: var(--bg-hover);
    background: var(--bg-hover);
  }
  .entry.picked {
    --tint: var(--accent-soft);
    background: var(--accent-soft);
  }
  .entry.current {
    --tint: var(--accent-soft);
    box-shadow: inset 0 0 0 1.5px var(--accent);
    background: var(--accent-soft);
  }
  .entry.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .cell {
    min-width: 0;
  }
  .cell.check {
    display: flex;
    justify-content: center;
  }
  .check input {
    margin: 0;
    accent-color: var(--accent);
  }
  .entry .check input {
    visibility: hidden;
  }
  .entry:hover .check input,
  .entry.picked .check input,
  .check input:focus-visible,
  .table:has(.picked) .entry .check input {
    visibility: visible;
  }
  .cell.badge {
    display: flex;
    align-items: center;
  }
  .cell.name {
    display: flex;
    align-items: baseline;
    gap: 0.5rem;
  }
  /* The row's name button, not .files.open (a file is selected): that
     would make the whole page nowrap and the details path overflow. */
  button.open {
    border: none;
    background: none;
    padding: 0.55rem 0;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    text-align: left;
    color: var(--fg);
    font: inherit;
    cursor: pointer;
  }
  .entry:has(.badge :global(.folder)) .open {
    font-weight: 600;
  }
  .kind,
  .size,
  .modified {
    font-size: var(--text-sm);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* Download, link and more: over the date, on hover. */
  .cell.tools {
    position: absolute;
    right: 0.4rem;
    top: 50%;
    transform: translateY(-50%);
    display: flex;
    gap: 0.1rem;
    padding-left: 0.5rem;
    border-radius: var(--radius-sm);
    background: linear-gradient(var(--tint, transparent), var(--tint, transparent)), var(--panel);
    visibility: hidden;
  }
  .row.head .tools {
    display: none;
  }
  .entry:hover .tools,
  .entry:focus-within .tools,
  .entry.current .tools {
    visibility: visible;
  }
  .more {
    display: inline-flex;
    border: none;
    background: none;
    padding: 0.3rem;
    border-radius: var(--radius-sm);
    color: var(--fg-muted);
    cursor: pointer;
  }
  .more:hover {
    background: var(--control);
    color: var(--fg);
  }
  .none {
    padding: 1rem 0.5rem;
  }
  /* The grid. */
  .grid {
    list-style: none;
    margin: 1rem 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
    gap: 0.9rem;
  }
  .grid li {
    position: relative;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .grid li:hover {
    border-color: var(--border-strong);
  }
  .grid li.picked {
    background: var(--accent-soft);
  }
  .grid li.current,
  .grid li.drop {
    box-shadow: 0 0 0 1.5px var(--accent);
    border-color: var(--accent);
  }
  .gcheck {
    position: absolute;
    top: 0.5rem;
    left: 0.5rem;
    margin: 0;
    z-index: 1;
    accent-color: var(--accent);
    visibility: hidden;
  }
  .grid li:hover .gcheck,
  .grid li.picked .gcheck,
  .gcheck:focus-visible {
    visibility: visible;
  }
  .card-btn {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.2rem;
    border: none;
    background: none;
    padding: 0.6rem 0.6rem 0.7rem;
    text-align: left;
    color: var(--fg);
    font: inherit;
    cursor: pointer;
  }
  .thumb {
    height: 6.5rem;
    display: flex;
    align-items: center;
    justify-content: center;
    border-radius: var(--radius);
    background: var(--page);
    overflow: hidden;
    margin-bottom: 0.35rem;
  }
  .thumb img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .gname {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 500;
  }
  .gmeta {
    font-size: var(--text-xs);
  }
  .hidden-note {
    margin: 0.6rem 0.5rem 0;
    font-size: var(--text-sm);
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--fg-muted);
    font: inherit;
    cursor: pointer;
    text-decoration: underline;
  }
  .dropzone {
    width: 100%;
    margin-top: 1.25rem;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    padding: 1.6rem;
    border: 1.5px dashed var(--border-strong);
    border-radius: var(--radius-lg);
    background: none;
    color: var(--fg-faint);
    font: inherit;
    cursor: pointer;
  }
  .dropzone:hover {
    color: var(--fg-muted);
    border-color: var(--fg-faint);
  }
  footer {
    padding: 0.4rem 1.5rem 1rem;
  }
  .count {
    margin: 0;
    text-align: right;
    font-size: var(--text-sm);
  }
  /* What is selected: a dark bar over the end of the list. */
  .selbar {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.5rem 0.6rem 0.5rem 1.1rem;
    border-radius: var(--radius-lg);
    background: #1f2023;
    color: #f4f3ef;
    box-shadow: var(--shadow-sm);
  }
  .selbar .faint {
    color: #a3a29c;
    margin: 0 0.9rem 0 0.4rem;
    font-size: var(--text-sm);
  }
  .selbar button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    border: none;
    background: none;
    color: inherit;
    font: inherit;
    font-weight: 600;
    padding: 0.35rem 0.7rem;
    border-radius: var(--radius);
    cursor: pointer;
  }
  .selbar button:hover {
    background: #34353a;
  }
  .selbar button.danger {
    color: #f0857a;
  }
  .selbar .close {
    padding: 0.35rem;
  }
  .empty {
    padding: 1.5rem 0.5rem;
  }
  .pad {
    padding: 1rem 0.5rem;
  }

  /* Narrower windows: the kind column goes first, then the date. */
  @media (max-width: 1500px) {
    .files.open .row {
      grid-template-columns: 1.6rem 2.4rem minmax(0, 1fr) 6rem 7rem;
    }
    .files.open .row .kind {
      display: none;
    }
  }

  /* The phone: the folder, or one file with a way back. */
  :global(html.mobile) .files,
  :global(html.mobile) .files.open {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .files.open > .folder {
    display: none;
  }
  :global(html.mobile) .side {
    border-left: none;
  }
  :global(html.mobile) .top,
  :global(html.mobile) .toolbar,
  :global(html.mobile) .content,
  :global(html.mobile) footer {
    padding-left: 1rem;
    padding-right: 1rem;
  }
  :global(html.mobile) .search {
    width: auto;
    flex: 1;
  }
  :global(html.mobile) .row {
    grid-template-columns: 0 2.4rem minmax(0, 1fr) 4.5rem 2.2rem;
  }
  :global(html.mobile) .row .kind,
  :global(html.mobile) .row .modified,
  :global(html.mobile) .row.head .tools {
    display: none;
  }
  :global(html.mobile) .entry .tools {
    position: static;
    transform: none;
    background: none;
    visibility: visible;
  }
  :global(html.mobile) .entry .tools :global(.icon-btn) {
    display: none;
  }
  :global(html.mobile) .upload {
    padding: 0.4rem 0.6rem;
  }
</style>
