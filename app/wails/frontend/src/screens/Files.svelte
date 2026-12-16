<script lang="ts">
  // Files (decision 0076): a file manager over the network shares of
  // Settings → Network shares. The folder on the left, the selected file on
  // the right in the viewer the text would show it with; open it in its
  // program, pop it out, save it elsewhere, attach it to an item, rename or
  // delete it. Files are uploaded with the button or dropped on the list
  // (desktop). On the phone, the folder or the file, one at a time.
  //
  // Moving inside a share (decision 0086): Move to… on a row or the file
  // picks a folder; on the desktop Ctrl/Shift+click selects rows, and rows
  // drag onto a folder of the list, the tree or the path above.
  import { locale, t } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Download from '@lucide/svelte/icons/download'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Pencil from '@lucide/svelte/icons/pencil'
  import PictureInPicture2 from '@lucide/svelte/icons/picture-in-picture-2'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Trash2 from '@lucide/svelte/icons/trash-2'
  import Upload from '@lucide/svelte/icons/upload'
  import type { Component } from 'svelte'
  import ChooseItem from '../components/ChooseItem.svelte'
  import FileIcon from '../components/FileIcon.svelte'
  import FileTree from '../components/FileTree.svelte'
  import IconButton from '../components/IconButton.svelte'
  import MoveToFolder from '../components/MoveToFolder.svelte'
  import NameDialog from '../components/NameDialog.svelte'
  import SelectionBar from '../components/SelectionBar.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { FileService, ShareService, UI, events, message, on, type FileEntry, type FileListing, type SearchResult, type ShareView } from '../lib/api'
  import { humanSize, fileBase64 } from '../lib/attach'
  import { showList } from '../lib/columns'
  import type { Embed } from '../lib/embeds/embed'
  import { viewers } from '../lib/embeds/viewers'
  import { baseName, canMoveInto, countText, crumbs, fileEmbed, filesHref, joinPath, moveNotice } from '../lib/files'
  import { dragged, kept, moveData, moveType, mods, none, select, selecting, type Selection } from '../lib/move'
  import { href } from '../lib/route'
  import { kindLabel } from '../lib/shares'
  import { app, confirmDialog, go } from '../lib/state.svelte'

  let { share = '', path = '', file = '' }: { share?: string; path?: string; file?: string } = $props()

  let shareList = $state<ShareView[] | null>(null)
  let listing = $state<FileListing | null>(null)
  let error = $state('')
  let loading = $state(false)
  let busy = $state('')
  let picker: HTMLInputElement | undefined = $state()
  // The dialogs: a name for a new folder or a rename, an item to attach to.
  let naming: { title: string; value: string; action: string; done: (name: string) => Promise<void> } | null = $state(null)
  let attaching: FileEntry | null = $state(null)
  // Moving (decision 0086): the rows selected (their paths), the paths
  // being dragged and the folder under them, the paths Move to… is for.
  let sel: Selection = $state(none)
  let dragging: string[] | null = $state(null)
  let dropAt: string | null = $state(null)
  let moving: string[] | null = $state(null)

  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  let desktop = $derived(!app.mobile)
  let entries = $derived(listing?.entries ?? [])
  let selected = $derived(file ? (entries.find((e) => e.name === file && !e.dir) ?? null) : null)
  let listShown = $derived(showList(app.hiddenPanels.list, !!selected, app.mobile))
  let listWidth = $derived(app.columnWidths['files.list'])
  let treeWidth = $derived(app.columnWidths['files.tree'])
  // The folder tree, on the desktop: every share's folders.
  let tree: FileTree | undefined = $state()
  let withTree = $derived(desktop && listShown && !!shareList?.length)
  let current = $derived(shareList?.find((s) => s.name === share) ?? null)
  let order = $derived(entries.map((e) => e.path))

  // Rows no longer listed (another folder, a refresh) leave the selection.
  $effect(() => {
    const k = kept(sel, order)
    if (k !== sel) sel = k
  })

  // The shares; without one in the route, the first.
  $effect(() => {
    ShareService.List()
      .then((v) => {
        shareList = v ?? []
        if (!share && shareList.length) go(filesHref(shareList[0].name))
      })
      .catch((e) => {
        shareList = []
        error = message(e)
      })
  })

  // The folder, again when the route names another.
  let loaded = ''
  $effect(() => {
    const key = share + '\0' + path
    if (!share || key === loaded) return
    loaded = key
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
    } catch (e) {
      if (want !== share + '\0' + path) return
      listing = null
      error = message(e)
    } finally {
      loading = false
    }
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

  // The viewer of the selected file: loaded the first time a kind is shown.
  let Viewer: Component<{ embed: Embed }> | null = $state(null)
  $effect(() => {
    const kind = selected?.viewer ?? ''
    Viewer = null
    if (!(kind in viewers)) return
    viewers[kind]().then((m) => {
      if ((selected?.viewer ?? '') === kind) Viewer = m.default
    })
  })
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

  function newFolder() {
    naming = {
      title: t('files.new_folder'),
      value: '',
      action: t('files.make'),
      done: async (name) => {
        if (await act('mkdir', () => FileService.Mkdir(share, path, name))) {
          await load()
          tree?.reload(share, path)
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
        if (e.dir) tree?.reload(share, path)
        if (file === e.name) go(filesHref(share, path, n.name))
      },
    }
  }

  async function remove(e: FileEntry) {
    const ok = await confirmDialog({
      title: t('files.delete.title', { name: e.name }),
      message: t(e.dir ? 'files.delete.folder' : 'files.delete.file', { name: e.name, share }),
      confirm: t('common.delete'),
      danger: true,
    })
    if (!ok) return
    if ((await act('delete', () => FileService.Remove(share, e.path), t('files.deleted', { name: e.name }))) === undefined) return
    await load()
    if (e.dir) tree?.reload(share, path)
    if (file === e.name) go(filesHref(share, path))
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
  async function picked(files: FileList | null) {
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

  // Files dropped from the file manager on the list (desktop).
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

  function dragStart(ev: DragEvent, e: FileEntry) {
    if (!desktop || !ev.dataTransfer) return
    const paths = dragged(sel, e.path)
    ev.dataTransfer.setData(moveType('file'), moveData('file', paths))
    ev.dataTransfer.effectAllowed = 'move'
    dragging = paths
  }

  function dragEnd() {
    dragging = null
    dropAt = null
  }

  // A folder of the list or of the path above, while rows are dragged.
  function dragOver(ev: DragEvent, dir: string) {
    if (!dragging || !canMoveInto(dragging, dir)) return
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
    const paths = dragging
    dragEnd()
    if (!paths || !canMoveInto(paths, dir)) return
    ev.preventDefault()
    move(paths, dir)
  }

  async function move(paths: string[], dir: string) {
    const r = await act('move', () => FileService.Move(share, paths, dir))
    if (!r) return
    const n = moveNotice(r, dir ? baseName(dir) : share)
    if (n.text) app.notify(n.text, n.error)
    sel = none
    await load()
    // The tree: the folders moved from and to, when folders moved.
    if (r.entries?.some((e) => e.dir)) {
      tree?.reload(share, path)
      tree?.reload(share, dir)
    }
    if (file && paths.includes(joinPath(path, file)) && r.entries?.some((e) => e.name === file)) go(filesHref(share, path))
  }

  function onKey(ev: KeyboardEvent) {
    if (ev.key === 'Escape' && sel.ids.length && !ev.defaultPrevented && !moving && !naming) sel = none
  }

  function opened(e: FileEntry) {
    if (e.dir) go(filesHref(share, e.path))
    else go(filesHref(share, path, e.name))
  }

  function when(s: string): string {
    if (!s) return ''
    const d = new Date(s)
    return d.toLocaleDateString(locale(), { year: 'numeric', month: 'short', day: 'numeric' }) + ' ' + d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' })
  }
</script>

<svelte:window onkeydown={onKey} />

<div
  class="split"
  class:open={!!selected}
  class:nolist={!listShown}
  class:withtree={withTree}
  style:--list-w={listWidth ? `${listWidth}px` : null}
  style:--tree-w={treeWidth ? `${treeWidth}px` : null}
>
  {#if withTree && shareList}
    <aside class="tree-col">
      <Splitter column="files.tree" label={t('files.resize_folders')} />
      <FileTree bind:this={tree} shares={shareList} {share} {path} {dragging} ondropto={(dir) => dragging && move(dragging, dir)} />
    </aside>
  {/if}
  {#if listShown}
    <nav data-file-drop-target={desktop && share ? 'files' : undefined}>
      {#if desktop}<Splitter column="files.list" label={t('journal.resize')} />{/if}
      <div class="top">
        <div class="row heading">
          <h1>{t('files.title')}</h1>
          {#if !desktop && shareList && shareList.length > 1}
            <select value={share} onchange={(e) => go(filesHref(e.currentTarget.value))} aria-label={t('files.share')}>
              {#each shareList as s (s.name)}<option value={s.name}>{s.name} ({kindLabel(s.kind)})</option>{/each}
            </select>
          {/if}
          <span class="spacer"></span>
          {#if share}
            <IconButton icon={Upload} label={t('files.upload')} onclick={upload} busy={busy === 'upload' || busy === 'choose'} />
            <IconButton icon={FolderPlus} label={t('files.new_folder')} onclick={newFolder} />
            <IconButton icon={RefreshCw} label={t('files.refresh')} onclick={() => (load(), tree?.reload(share, path))} busy={loading} />
          {/if}
        </div>
        {#if share}
          <div class="crumbs" aria-label={t('files.folder')}>
            {#each crumbs(share, path) as c, i (c.path)}
              {#if i}<ChevronRight size={13} />{/if}
              <a
                href={filesHref(share, c.path)}
                class:here={c.path === path}
                class:drop={dropAt === c.path && c.path !== path}
                ondragover={(ev) => c.path !== path && dragOver(ev, c.path)}
                ondragleave={(ev) => dragLeave(ev, c.path)}
                ondrop={(ev) => dropOn(ev, c.path)}>{c.label}</a
              >
            {/each}
          </div>
        {/if}
      </div>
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
        <ul class="list files">
          {#each entries as e (e.name)}
            <li
              class:selected={e.name === file && !e.dir}
              class:picked={sel.ids.includes(e.path)}
              class:drop={e.dir && dropAt === e.path}
              ondragover={(ev) => e.dir && dragOver(ev, e.path)}
              ondragleave={(ev) => dragLeave(ev, e.path)}
              ondrop={(ev) => e.dir && dropOn(ev, e.path)}
            >
              <button
                class="entry"
                onclick={(ev) => rowClick(ev, e)}
                ondblclick={() => !e.dir && canOpen && openFile(e)}
                draggable={desktop}
                ondragstart={(ev) => dragStart(ev, e)}
                ondragend={dragEnd}
              >
                <span class="icon">{#if e.dir}<Folder size={16} />{:else}<FileIcon mime={e.mime} name={e.name} />{/if}</span>
                <span class="name">{e.name}</span>
                <span class="facts muted">{e.dir ? '' : humanSize(e.size)}</span>
                <span class="facts muted when">{when(e.modified)}</span>
              </button>
              <span class="row-tools">
                <IconButton icon={FolderInput} label={t('files.move_name', { name: e.name })} onclick={() => (moving = [e.path])} size={14} flat />
                <IconButton icon={Pencil} label={t('files.rename_name', { name: e.name })} onclick={() => rename(e)} size={14} flat />
                <IconButton icon={Trash2} label={t('files.delete_name', { name: e.name })} onclick={() => remove(e)} size={14} flat />
              </span>
            </li>
          {:else}
            <li class="empty">{t('files.folder_empty')}{desktop ? t('files.drop_upload') : ''}</li>
          {/each}
        </ul>
        {#if sel.ids.length}
          <!-- In the count's place, so the rows do not move while Shift+clicking. -->
          <div class="selbar">
            <SelectionBar count={sel.ids.length} onchoose={() => (moving = [...sel.ids])} onclear={() => (sel = none)} />
          </div>
        {:else}
          <p class="muted count">{countText(entries)}</p>
        {/if}
      {:else if loading}
        <p class="muted pad">{t('files.connecting', { share })}</p>
      {/if}
      {#if !desktop}<input bind:this={picker} type="file" multiple hidden onchange={(e) => picked(e.currentTarget.files)} />{/if}
    </nav>
  {/if}
  <section class="screen viewer">
    {#if app.mobile}<a class="back" href={filesHref(share, path)}><ChevronLeft size={20} />{path ? path.split('/').pop() : share}</a>{/if}
    {#if selected && embed}
      <div class="toolbar">
        <FileIcon mime={selected.mime} name={selected.name} size={20} />
        <h1 title={selected.name}>{selected.name}</h1>
        <span class="spacer"></span>
        {#if canOpen}<IconButton icon={ExternalLink} label={t('embed.open.title')} onclick={() => openFile(selected!)} busy={busy === 'open'} />{/if}
        {#if desktop && selected.viewer !== 'file'}<IconButton icon={PictureInPicture2} label={t('embed.pop_out')} onclick={() => popOut(selected!)} />{/if}
        {#if desktop}<IconButton icon={Download} label={t('files.save_copy')} onclick={() => save(selected!)} busy={busy === 'save'} />{/if}
        <IconButton icon={Paperclip} label={t('files.attach')} onclick={() => (attaching = selected)} busy={busy === 'attach'} />
        <IconButton icon={FolderInput} label={t('common.move_to')} onclick={() => (moving = [selected!.path])} busy={busy === 'move'} />
        <IconButton icon={Pencil} label={t('common.rename')} onclick={() => rename(selected!)} />
        <IconButton icon={Trash2} label={t('common.delete')} kind="danger" onclick={() => remove(selected!)} />
        {#if desktop}<PanelToggles panels={['list']} />{/if}
      </div>
      <p class="muted facts-line">{humanSize(selected.size)}{selected.modified ? ' · ' + when(selected.modified) : ''} · {joinPath(share, selected.path)}</p>
      {#if selected.viewer === 'file'}
        <p class="muted">{canOpen ? t('files.cannot_show.open') : t('files.cannot_show.attach')}</p>
      {:else if Viewer}
        {#key selected.url}
          <div class="body"><Viewer {embed} /></div>
        {/key}
      {/if}
    {:else if share && listing}
      <p class="empty">{t('files.select')}</p>
    {/if}
  </section>
</div>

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
      if (dir !== null && paths) move(paths, dir)
    }}
  />
{/if}
{#if attaching}
  <ChooseItem title={t('files.attach_to', { name: attaching.name })} onanswer={attachTo} />
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, 30rem) 1fr;
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: 1fr;
  }
  .split.withtree {
    grid-template-columns: var(--tree-w, 15rem) var(--list-w, 26rem) 1fr;
  }
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: var(--list-w, 36rem) 1fr;
    }
    .split.withtree {
      grid-template-columns: var(--tree-w, 17rem) var(--list-w, 30rem) 1fr;
    }
    .split.nolist {
      grid-template-columns: 1fr;
    }
  }
  .tree-col {
    position: relative;
    border-right: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--panel);
  }
  nav {
    position: relative;
    border-right: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .top {
    padding: 1rem 1rem 0.6rem;
    display: grid;
    gap: 0.5rem;
  }
  .heading {
    flex-wrap: nowrap;
  }
  .heading h1 {
    font-size: 1.3rem;
    margin: 0;
  }
  .heading select {
    min-width: 0;
  }
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.15rem;
    color: var(--fg-muted);
    font-size: 0.9em;
  }
  .crumbs a {
    color: inherit;
  }
  .crumbs a.here {
    color: var(--fg);
    font-weight: 600;
  }
  .files {
    overflow-y: auto;
    border-top: 1px solid var(--border);
    flex: 1;
    min-height: 0;
  }
  .files > li {
    position: relative;
  }
  .files > li.selected > button.entry {
    background: var(--bg-hover);
  }
  .entry {
    display: flex !important;
    align-items: center;
    gap: 0.5rem;
  }
  .icon {
    display: inline-flex;
    color: var(--fg-muted);
    flex: none;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .facts {
    flex: none;
    font-size: 0.8em;
    white-space: nowrap;
  }
  .when {
    width: 9.5rem;
    text-align: right;
  }
  /* Rename and delete over the row's end, on hover. */
  .row-tools {
    position: absolute;
    right: 0.4rem;
    top: 50%;
    transform: translateY(-50%);
    display: none;
    gap: 0.1rem;
    padding-left: 0.4rem;
    background: var(--bg-hover);
    border-radius: 4px;
  }
  .files > li:hover .row-tools,
  .files > li:focus-within .row-tools {
    display: flex;
  }
  /* Selected rows, and the folder rows are dragged onto (decision 0086). */
  .files > li.picked > button.entry {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
  }
  .files > li.drop > button.entry,
  .crumbs a.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .selbar {
    padding: 0.25rem 0.5rem;
    border-top: 1px solid var(--border);
  }
  .count {
    margin: 0;
    padding: 0.4rem 1rem;
    font-size: 0.8em;
    border-top: 1px solid var(--border);
  }
  .pad {
    padding: 1rem;
  }
  .viewer {
    display: flex;
    flex-direction: column;
    min-height: 0;
    gap: 0.4rem;
  }
  .toolbar h1 {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .facts-line {
    margin: 0;
    font-size: 0.85em;
    overflow-wrap: anywhere;
  }
  /* The viewer fills the rest of the page, as in a popped-out window. */
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .body :global(figure.frame) {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin: 0;
  }
  .body :global(figure.frame > .body) {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .body :global(figure.frame > .body > .pic),
  .body :global(figure.frame > .body > div:has(> video)) {
    height: 100%;
  }
  .body :global(.pic img),
  .body :global(video) {
    width: 100%;
    height: 100%;
    max-width: none;
    object-fit: contain;
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    margin-bottom: 0.5rem;
  }

  /* The phone: the folder, or one file with a way back. */
  :global(html.mobile) .split {
    grid-template-columns: 1fr;
  }
  :global(html.mobile) .split.open > nav,
  :global(html.mobile) .split:not(.open) > section {
    display: none;
  }
  :global(html.mobile) nav {
    border-right: none;
  }
  :global(html.mobile) .when {
    display: none;
  }
  :global(html.mobile) .row-tools {
    display: flex;
    position: static;
    transform: none;
    background: none;
  }
  :global(html.mobile) .files > li {
    display: flex;
    align-items: center;
  }
</style>
