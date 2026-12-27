<script lang="ts">
  // A whiteboard on its screen (decision 0108): the title, notebook and
  // tags edited in place with the save state beside them; links, details,
  // Export and Present on the right. Under it Excalidraw fills the pane on
  // a dotted grid, in the app's style, with the board's own tools floating
  // at the top right: sticky notes, the board's files (decision 0089) and
  // Link to a note. Changes save by themselves a moment after the last one.
  import { t } from '../../lib/i18n.svelte'
  import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Download from '@lucide/svelte/icons/download'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Files from '@lucide/svelte/icons/files'
  import Info from '@lucide/svelte/icons/info'
  import Link from '@lucide/svelte/icons/link'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Play from '@lucide/svelte/icons/play'
  import StickyNote from '@lucide/svelte/icons/sticky-note'
  import X from '@lucide/svelte/icons/x'
  import { onMount, tick } from 'svelte'
  import Attachments from '../Attachments.svelte'
  import ChooseItem from '../ChooseItem.svelte'
  import ContextMenu, { type MenuEntry } from '../ContextMenu.svelte'
  import FileIcon from '../FileIcon.svelte'
  import IconButton from '../IconButton.svelte'
  import ItemTags from '../ItemTags.svelte'
  import Links from '../Links.svelte'
  import Markdown from '../Markdown.svelte'
  import Properties from '../Properties.svelte'
  import Splitter from '../Splitter.svelte'
  import Section from '../ui/Section.svelte'
  import { ItemService, message, type Collection, type FileView, type Item, type SearchResult } from '../../lib/api'
  import { fileBase64, humanSize, MAX_ATTACHMENT } from '../../lib/attach'
  import { itemLink, placement, type BoardFile } from '../../lib/boardcard'
  import { boardSVG, saveExport } from '../../lib/boards'
  import { exportName, gridStyle, type SceneElement } from '../../lib/boardscene'
  import { collectionColors } from '../../lib/colors'
  import { debounce } from '../../lib/debounce'
  import type { Pad } from '../../lib/excalidraw'
  import { fitPage, pdfOf } from '../../lib/pdf'
  import { href, itemHref } from '../../lib/route'
  import { utf8Base64 } from '../../lib/sketchpad.svelte'
  import { app, attempt, confirmDialog, go } from '../../lib/state.svelte'

  let { id, notebooks }: { id: string; notebooks: Collection[] } = $props()

  let item: Item | null = $state(null)
  let error = $state('')
  let host: HTMLDivElement
  let canvasEl: HTMLDivElement | undefined = $state()
  let pad: Pad | null = $state.raw(null)
  let loading = $state(true)
  /** saved, waiting (a change not saved yet), saving, or failed */
  let saveState: 'saved' | 'waiting' | 'saving' | 'failed' = $state('saved')
  let grid = $state({ size: 24, x: 0, y: 0 })
  let links = $state(0)
  let details = $state(false)
  let detailsWidth = $derived(app.columnWidths['board.details'])
  let aside: HTMLElement | undefined = $state()
  let colors = $derived(collectionColors(notebooks))
  let notebook = $derived(notebooks.find((n) => n.slug === item?.notebook))

  // ── The item: title, notebook, tags, links ──
  $effect(() => {
    void app.version
    const want = id
    ItemService.Get(want)
      .then((it) => {
        if (want !== id) return
        item = it
        if (!titleFocused) title = it?.raw_title || it?.title || ''
      })
      .catch((e) => (error = message(e)))
    Promise.all([ItemService.Outgoing(want), ItemService.Backlinks(want)])
      .then(([o, b]) => want === id && (links = (o?.length ?? 0) + (b?.length ?? 0)))
      .catch(() => {})
  })

  let title = $state('')
  let titleFocused = false
  async function saveTitle() {
    titleFocused = false
    const v = title.trim()
    if (!item || v === (item.raw_title || item.title)) return
    const it = await attempt(ItemService.Set(id, [`title=${v}`]))
    if (it) item = it
  }

  function moveTo(slug: string) {
    if (!item || slug === item.notebook) return
    attempt(ItemService.Set(id, [`collection=${slug}`]))
  }

  // ── Menus ──
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  /** openMenu opens a menu under the element at (a click's target, or an icon button's wrapper). */
  function openMenu(at: MouseEvent | HTMLElement | undefined, entries: MenuEntry[]) {
    const el = at instanceof HTMLElement ? at : (at?.currentTarget as HTMLElement | undefined)
    if (!el) return
    const r = el.getBoundingClientRect()
    menu = { x: r.left, y: r.bottom + 4, entries }
  }
  let moreAt: HTMLElement | undefined = $state()
  let filesAt: HTMLElement | undefined = $state()

  const notebookMenu = (e: MouseEvent) => openMenu(e, notebooks.map((n) => ({ label: n.name, action: () => moveTo(n.slug), disabled: n.slug === item?.notebook })))

  const moreMenu = () =>
    openMenu(moreAt, [
      { label: t('board.menu.as_note'), action: () => go(`${href('items', 'note')}?id=${encodeURIComponent(id)}`) },
      { label: t('board.menu.fit'), action: () => pad?.fit(), disabled: !pad },
      null,
      { label: t('common.delete'), action: remove, danger: true },
    ])

  async function remove() {
    if (!item) return
    if (!(await confirmDialog({ title: t('item.delete.title', { title: item.title }), message: t('board.delete.message'), confirm: t('common.delete'), danger: true }))) return
    later.cancel()
    dirty = false
    if ((await attempt(ItemService.Delete(id), t('item.deleted'))) !== undefined) go(href('boards'))
  }

  // ── Saving ──
  let dirty = false
  let running: Promise<void> | null = null

  async function save(): Promise<void> {
    if (running) {
      await running
      if (!dirty) return
    }
    if (!pad || !dirty) return
    const p = pad
    dirty = false
    saveState = 'saving'
    running = (async () => {
      try {
        const svg = await p.svg()
        if (svg) await ItemService.SaveBoard(id, utf8Base64(svg), p.text())
        p.markSaved()
        saveState = dirty ? 'waiting' : 'saved'
        app.changed()
      } catch (e) {
        dirty = true
        saveState = 'failed'
        app.notify(message(e), true)
      }
    })()
    try {
      await running
    } finally {
      running = null
    }
  }
  const later = debounce(save, 1500)

  function changed() {
    dirty = true
    saveState = 'waiting'
    later()
  }

  // ── The board's files (decision 0089) ──
  let files: BoardFile[] = $state([])
  let adding = $state(false)
  let input: HTMLInputElement | undefined = $state()
  let viewing: FileView | null = $state(null)
  let viewError = $state('')

  async function loadFiles() {
    const list = (await ItemService.Attachments(id)) ?? []
    files = list.filter((a) => a.filename !== 'board.svg').map((a) => ({ id: a.id, name: a.filename, size: a.size, mime: a.mime }))
  }

  async function addFiles(list: FileList | null) {
    if (!pad || !list?.length) return
    const big = [...list].filter((f) => f.size > MAX_ATTACHMENT).map((f) => f.name)
    if (big.length) return app.notify(t('edit.attach.too_big', { size: humanSize(MAX_ATTACHMENT), files: big.join(', ') }), true)
    adding = true
    try {
      for (const f of list) {
        const a = await ItemService.AttachData(id, f.name, await fileBase64(f), false)
        if (!a) continue
        const bf = { id: a.id, name: a.filename, size: a.size, mime: a.mime }
        files = [...files, bf]
        await pad.place(bf, placement(bf))
      }
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      adding = false
      if (input) input.value = ''
    }
  }

  const filesMenu = () =>
    openMenu(
      filesAt,
      files.length
        ? files.map((f) => ({ label: `${f.name} · ${humanSize(f.size)}`, action: () => pad?.place(f, placement(f)).catch((err) => app.notify(message(err), true)) }))
        : [{ label: t('pad.no_files'), action: () => {}, disabled: true }],
    )

  async function switchSelected() {
    if (!pad) return
    try {
      const n = await pad.switchSelected(new Map(files.map((f) => [f.id, f])))
      if (!n) app.notify(pad.selectedFiles().length ? t('pad.only_pictures') : t('pad.select_first'))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function openFile(fid: string) {
    viewError = ''
    try {
      viewing = await ItemService.FileView(fid)
    } catch (e) {
      viewing = null
      viewError = message(e)
    }
  }

  // ── Sticky notes and links ──
  const stickies = [
    { color: '#ffec99', name: 'board.sticky.yellow' },
    { color: '#ffc9c9', name: 'board.sticky.pink' },
    { color: '#b2f2bb', name: 'board.sticky.green' },
    { color: '#a5d8ff', name: 'board.sticky.blue' },
  ] as const
  /** backToCanvas gives the keys back to Excalidraw after a button of ours took the focus. */
  const backToCanvas = () => host?.querySelector<HTMLElement>('.excalidraw')?.focus()
  function sticky(color: string) {
    pad?.addSticky(color, t('board.sticky.text'))
    backToCanvas()
  }
  const stickyMenu = (e: MouseEvent) => openMenu(e, stickies.map((s) => ({ label: t(s.name), action: () => sticky(s.color) })))

  let linking = $state(false)
  function startLink() {
    if (!pad) return
    if (!pad.selectedCount()) return app.notify(t('board.link.select_first'))
    linking = true
  }
  async function linkTo(r: SearchResult | null) {
    linking = false
    if (!r || !pad) return
    const n = pad.linkSelected(itemLink(r.ref))
    if (n) await attempt(ItemService.Link(id, r.ref), t('board.link.done', { title: r.title }))
  }

  async function openItem(ref: string) {
    try {
      const it = await ItemService.Get(ref)
      if (it) go(itemHref(it.board ? 'board' : it.type, it.id))
      else app.notify(t('board.link.gone'), true)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  // ── Export ──
  let exporting = $state(false)
  async function exportAs(kind: 'svg' | 'png' | 'pdf') {
    if (!pad || !item) return
    exporting = true
    try {
      let data: Uint8Array | null = null
      if (kind === 'svg') {
        const svg = await pad.svg()
        data = svg ? new TextEncoder().encode(svg) : null
      } else if (kind === 'png') {
        const b = await pad.png()
        data = b ? new Uint8Array(await b.arrayBuffer()) : null
      } else {
        const pages = await pad.pages()
        const out = []
        for (const p of pages) {
          const blob = await new Promise<Blob | null>((r) => p.canvas.toBlob(r, 'image/jpeg', 0.92))
          if (!blob) continue
          out.push({ jpeg: new Uint8Array(await blob.arrayBuffer()), width: p.canvas.width, height: p.canvas.height, ...fitPage(p.canvas.width, p.canvas.height) })
        }
        data = out.length ? pdfOf(out) : null
      }
      if (!data) return app.notify(t('pad.nothing'))
      const done = await saveExport(id, exportName(item.title, kind), data)
      if (done) app.notify(done)
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      exporting = false
    }
  }
  const exportMenu = (e: MouseEvent) =>
    openMenu(e, [
      { label: t('board.export.svg'), action: () => exportAs('svg') },
      { label: t('board.export.png'), action: () => exportAs('png') },
      { label: t('board.export.pdf'), action: () => exportAs('pdf') },
    ])

  // ── Present: frame by frame ──
  let presenting = $state(false)
  let slides: SceneElement[] = $state([])
  let slide = $state(0)

  async function present() {
    if (!pad) return
    slides = pad.frames()
    slide = 0
    presenting = true
    pad.present(true)
    await tick()
    requestAnimationFrame(() => {
      pad?.refresh()
      show()
    })
    canvasEl?.focus()
  }

  function show() {
    pad?.show(slides[slide] ?? null)
  }

  function step(d: number) {
    const n = Math.max(1, slides.length)
    const next = Math.min(n - 1, Math.max(0, slide + d))
    if (next === slide) return
    slide = next
    show()
  }

  async function stopPresenting() {
    presenting = false
    pad?.present(false)
  }

  // Keys while presenting go to the slides; Ctrl+S saves now; Escape closes the file viewer.
  function keys(e: KeyboardEvent) {
    if (presenting) {
      const next = ['ArrowRight', 'ArrowDown', 'PageDown', ' ', 'Enter'].includes(e.key)
      const prev = ['ArrowLeft', 'ArrowUp', 'PageUp', 'Backspace'].includes(e.key)
      if (!next && !prev && e.key !== 'Escape' && e.key !== 'Home' && e.key !== 'End') return
      e.preventDefault()
      e.stopPropagation()
      if (e.key === 'Escape') stopPresenting()
      else if (e.key === 'Home') ((slide = 0), show())
      else if (e.key === 'End') ((slide = Math.max(0, slides.length - 1)), show())
      else step(next ? 1 : -1)
      return
    }
    if ((viewing || viewError) && e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      viewing = null
      viewError = ''
      return
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      e.stopPropagation()
      later.cancel()
      save()
    }
  }

  // ── Mounting ──
  const theme = () => (document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light')

  onMount(() => {
    let gone = false
    let mounted: Pad | null = null
    const watch = new MutationObserver(() => pad?.setTheme(theme()))
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    Promise.all([boardSVG(id), import('../../lib/excalidraw')])
      .then(([svg, { mountPad }]) =>
        mountPad(host, {
          svg,
          theme: theme(),
          onOpenFile: openFile,
          board: {
            onChange: changed,
            onScroll: (x, y, z) => (grid = gridStyle(x, y, z)),
            onOpenItem: openItem,
            fitLabel: t('board.fit'),
          },
        }),
      )
      .then((p) => {
        mounted = p
        if (gone) p.destroy()
        else pad = p
      })
      .catch((e) => (error = t('pad.cannot_open', { error: message(e) })))
      .finally(() => (loading = false))
    loadFiles().catch((e) => app.notify(message(e), true))
    // A change not saved yet is saved when the window hides or the board closes.
    const hide = () => document.visibilityState === 'hidden' && (later.cancel(), save())
    document.addEventListener('visibilitychange', hide)
    return () => {
      gone = true
      watch.disconnect()
      document.removeEventListener('visibilitychange', hide)
      later.cancel()
      const p = mounted
      if (p) save().finally(() => p.destroy())
    }
  })
</script>

<div class="board" class:presenting class:withdetails={details && !app.mobile} style:--details-w={detailsWidth ? `${detailsWidth}px` : null}>
  <div class="main">
    {#if !presenting}
      <header class="head">
        <input
          class="title"
          bind:value={title}
          aria-label={t('board.title')}
          placeholder={t('items.untitled')}
          onfocus={() => (titleFocused = true)}
          onblur={saveTitle}
          onkeydown={(e) => {
            if (e.key === 'Enter') (e.currentTarget as HTMLInputElement).blur()
            if (e.key === 'Escape') ((title = item?.raw_title || item?.title || ''), (e.currentTarget as HTMLInputElement).blur())
          }}
        />
        {#if item}
          <button class="chip notebook" onclick={notebookMenu} title={t('board.notebook')}>
            {#if notebook}<span class="dot" style:background={colors.get(notebook.id)}></span>{/if}
            {notebook?.name ?? item.notebook}
            <ChevronDown size={13} />
          </button>
          <ItemTags {item} onchange={(x) => (item = x)} />
        {/if}
        <span class="state" class:failed={saveState === 'failed'} role="status">
          {saveState === 'saving' ? t('board.saving') : saveState === 'waiting' ? t('board.unsaved') : saveState === 'failed' ? t('board.save_failed') : t('board.saved')}
        </span>
        <span class="spacer"></span>
        <span class="anchor" bind:this={moreAt}><IconButton icon={Ellipsis} label={t('item.more')} onclick={moreMenu} /></span>
        <IconButton icon={Info} label={t('item.details')} pressed={details} onclick={() => (details = !details)} />
        <button class="links" onclick={() => (details = true)} title={t('board.links')}><Link size={15} />{t('board.links_n', { n: links })}</button>
        <button class="export" onclick={exportMenu} disabled={!pad || exporting}>
          {#if exporting}<LoaderCircle size={15} class="spin" />{:else}<Download size={15} />{/if}{t('board.export')}
        </button>
        <button class="primary present" onclick={present} disabled={!pad}><Play size={15} />{t('board.present')}</button>
      </header>
    {/if}
    <div
      class="canvas"
      bind:this={canvasEl}
      tabindex="-1"
      role="application"
      aria-label={t('type.board')}
      onkeydowncapture={keys}
      style:background-size="{grid.size}px {grid.size}px"
      style:background-position="{grid.x}px {grid.y}px"
    >
      <!-- React owns this element: nothing of Svelte's inside it. -->
      <div class="host" bind:this={host}></div>
      {#if loading}<p class="muted loading">{t('pad.opening')}</p>{/if}
      {#if error}<p class="error loading">{error}</p>{/if}
      {#if pad && !presenting}
        <div class="tools" role="toolbar" aria-label={t('board.tools')}>
          <span class="split-btn">
            <IconButton flat icon={StickyNote} label={t('board.sticky')} onclick={() => sticky(stickies[0].color)} />
            <button class="caret" onclick={stickyMenu} aria-label={t('board.sticky.colour')} title={t('board.sticky.colour')}><ChevronDown size={12} /></button>
          </span>
          <input bind:this={input} type="file" multiple hidden onchange={(e) => addFiles(e.currentTarget.files)} />
          <IconButton flat icon={adding ? LoaderCircle : Paperclip} busy={adding} label={t('pad.add_files')} onclick={() => input?.click()} disabled={adding} />
          <span class="anchor" bind:this={filesAt}><IconButton flat icon={Files} label={t('pad.files')} onclick={filesMenu} /></span>
          <IconButton flat icon={ArrowLeftRight} label={t('pad.switch')} onclick={switchSelected} />
          <IconButton flat icon={Link} label={t('board.link')} onclick={startLink} />
        </div>
      {/if}
      {#if presenting}
        <div class="slides" role="toolbar" aria-label={t('board.present')}>
          <IconButton flat icon={ChevronLeft} label={t('board.present.prev')} onclick={() => step(-1)} disabled={slide === 0} />
          <span class="count">{slides.length ? t('board.present.of', { n: slide + 1, total: slides.length }) : t('board.present.whole')}</span>
          <IconButton flat icon={ChevronRight} label={t('board.present.next')} onclick={() => step(1)} disabled={slide >= slides.length - 1} />
          <IconButton flat icon={X} label={t('board.present.stop')} onclick={stopPresenting} />
        </div>
      {/if}
      {#if viewing || viewError}
        <div class="viewer" role="dialog" aria-label={viewing?.filename ?? t('pad.file')}>
          <div class="viewbar">
            {#if viewing}<FileIcon mime={viewing.mime} name={viewing.filename} /><strong class="name">{viewing.filename}</strong>{/if}
            <span class="spacer"></span>
            <IconButton icon={X} label={t('common.close_esc')} onclick={() => ((viewing = null), (viewError = ''))} />
          </div>
          <div class="viewbody">
            {#if viewError}<p class="error">{viewError}</p>{:else if viewing?.viewer === 'file'}<p class="muted">{t('pad.no_viewer')}</p>{:else if viewing}<Markdown html={viewing.html} />{/if}
          </div>
        </div>
      {/if}
    </div>
  </div>
  {#if details && item && !presenting}
    {#if !app.mobile}<Splitter column="board.details" label={t('item.resize_details')} gridColumn="2" target={aside} />{/if}
    <aside bind:this={aside} aria-label={t('item.details')}>
      <header class="aside-head">
        <h2>{t('item.details')}</h2>
        <IconButton flat size={15} icon={X} label={t('panels.details.hide')} onclick={() => (details = false)} />
      </header>
      <Section title={t('item.details.properties')}>
        <Properties {item} full onchange={(x) => (item = x)} />
      </Section>
      <Links refId={item.id} outgoing editable />
      <Attachments itemId={item.id} />
    </aside>
  {/if}
</div>
{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{#if linking}<ChooseItem action={t('board.link.action')} title={t('board.link.title')} onanswer={linkTo} />{/if}

<style>
  .board {
    position: relative;
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    grid-template-rows: minmax(0, 1fr);
    min-height: 0;
  }
  .board.withdetails {
    grid-template-columns: minmax(0, 1fr) var(--details-w, 18rem);
  }
  .main {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  .head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem;
    padding: 0.6rem 1rem;
    border-bottom: 1px solid var(--border);
    background: var(--panel);
  }
  .title {
    flex: 0 1 auto;
    width: auto;
    min-width: 6rem;
    max-width: 28rem;
    field-sizing: content;
    padding: 0.2rem 0.4rem;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: none;
    box-shadow: none;
    font-size: var(--text-lg);
    font-weight: 600;
    color: var(--fg);
  }
  .title:hover {
    border-color: var(--border);
  }
  .title:focus {
    border-color: var(--accent);
    outline: none;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.2rem 0.6rem;
    border: none;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg-muted);
    font-size: var(--text-sm);
    cursor: pointer;
  }
  .chip:hover {
    background: var(--bg-hover);
  }
  .dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
  }
  .head :global(.tags) {
    flex-wrap: nowrap;
  }
  .state {
    color: var(--fg-faint);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .state.failed {
    color: var(--danger);
  }
  .spacer {
    flex: 1;
  }
  .links,
  .export,
  .present {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    white-space: nowrap;
  }
  .canvas {
    position: relative;
    flex: 1;
    min-height: 0;
    outline: none;
    /* The dotted grid; Excalidraw's own background is transparent on a board. */
    background-color: var(--page);
    background-image: radial-gradient(circle, var(--border-strong) 1px, transparent 1.2px);
  }
  .host {
    position: absolute;
    inset: 0;
    z-index: 0;
  }
  .loading {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    margin: 0;
  }
  .tools {
    position: absolute;
    top: 0.75rem;
    right: 0.75rem;
    z-index: 3;
    display: flex;
    align-items: center;
    gap: 0.15rem;
    padding: 0.25rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    box-shadow: var(--shadow-sm);
  }
  .anchor {
    display: inline-flex;
  }
  .split-btn {
    display: inline-flex;
    align-items: center;
  }
  .caret {
    display: inline-flex;
    padding: 0.2rem 0.1rem;
    border: none;
    background: none;
    color: var(--fg-muted);
    cursor: pointer;
  }
  .slides {
    position: absolute;
    left: 50%;
    bottom: 1.25rem;
    z-index: 3;
    transform: translateX(-50%);
    display: flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.25rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--panel);
    box-shadow: var(--shadow);
    opacity: 0.4;
    transition: opacity 0.15s;
  }
  .slides:hover,
  .slides:focus-within {
    opacity: 1;
  }
  .count {
    min-width: 4rem;
    text-align: center;
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  /* Present: the board over the whole window. */
  .board.presenting {
    position: fixed;
    inset: 0;
    z-index: 15;
    padding: var(--safe-top, 0px) var(--safe-right, 0px) var(--safe-bottom, 0px) var(--safe-left, 0px);
    background: var(--page);
  }
  .presenting .canvas {
    background-image: none;
  }
  aside {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    padding: 0.75rem 1rem 1.5rem;
    border-left: 1px solid var(--border);
    background: var(--bg-alt);
    overflow-y: auto;
  }
  .aside-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: -0.5rem;
  }
  .aside-head h2 {
    margin: 0;
    font-size: var(--text-md);
  }
  .viewer {
    position: absolute;
    inset: 2rem;
    z-index: 5;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    box-shadow: var(--shadow);
  }
  .viewbar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.35rem 0.5rem 0.35rem 0.75rem;
    border-bottom: 1px solid var(--border);
  }
  .viewbody {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 0.75rem;
  }
  .error {
    color: var(--danger);
  }

  /* Excalidraw in the app's style (decision 0108): its colours, font,
     corners and shadows; no main menu (the header has what a board needs)
     and no library button. */
  .canvas :global(.excalidraw) {
    --color-primary: var(--accent);
    --color-primary-darker: var(--accent);
    --color-primary-darkest: var(--accent);
    --color-primary-hover: var(--accent);
    --color-primary-light: var(--accent-soft);
    --color-surface-primary-container: var(--accent-soft);
    --color-on-primary-container: var(--accent);
    --color-brand-hover: var(--accent);
    --color-brand-active: var(--accent);
    --ui-font: var(--font);
    --island-bg-color: var(--panel);
    --popup-bg-color: var(--panel);
    --default-border-color: var(--border);
    --button-hover-bg: var(--bg-hover);
    --color-surface-high: var(--control);
    --color-surface-mid: var(--bg-alt);
    --color-surface-low: var(--bg-alt);
    --color-surface-lowest: var(--panel);
    --input-bg-color: var(--panel);
    --input-border-color: var(--border);
    --border-radius-md: var(--radius);
    --border-radius-lg: var(--radius-lg);
    --shadow-island: 0 1px 2px rgb(0 0 0 / 0.06), 0 4px 14px rgb(0 0 0 / 0.07);
    --space-factor: 0.25rem;
    font-family: var(--font);
  }
  .canvas :global(.excalidraw .Island) {
    border: 1px solid var(--border);
  }
  .canvas :global(.excalidraw .main-menu-trigger),
  .canvas :global(.excalidraw .default-sidebar-trigger),
  .canvas :global(.excalidraw .sidebar-trigger) {
    display: none;
  }
  /* The selection's properties on the right, under the board's tools, as
     a side panel; Excalidraw puts them on the left. */
  .canvas :global(.excalidraw .App-menu_top__left) {
    position: absolute;
    top: 3.4rem;
    right: 0;
    width: 13.5rem;
  }
  .canvas :global(.excalidraw .App-menu_top > :nth-child(2)) {
    grid-column: 2;
    justify-self: center;
  }
  .canvas :global(.excalidraw .App-menu_top > :nth-child(3)) {
    grid-column: 3;
  }
  .canvas :global(.excalidraw .App-menu_top__left .App-menu__left) {
    right: 0;
    width: 13.5rem;
  }
  .canvas :global(.excalidraw .life-fit) {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 2.25rem;
    height: 2.25rem;
    margin-left: 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-muted);
    box-shadow: var(--shadow-island);
    cursor: pointer;
  }
  .canvas :global(.excalidraw .life-fit:hover) {
    color: var(--fg);
    background: var(--bg-hover);
  }

  /* The phone: the header wraps, the details come over the board. */
  :global(html.mobile) .head {
    padding: 0.4rem 0.5rem;
  }
  :global(html.mobile) .title {
    max-width: 100%;
  }
  :global(html.mobile) .links {
    display: none;
  }
  :global(html.mobile) .viewer {
    inset: 0.5rem;
  }
  :global(html.mobile) aside {
    position: absolute;
    inset: 0;
    z-index: 6;
  }
</style>
