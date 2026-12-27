<script lang="ts">
  // An item: a breadcrumb and its actions, the title with a meta line and
  // its tags, then its rendered text; beside it the Details column
  // (properties, outline, links, attachments), or a "Details" sheet on the
  // phone (decision 0107). While it is edited (edit names the buffer), the
  // editor takes the text's place and the column stays (decision 0036).
  import { locale, t, typeName } from '../lib/i18n.svelte'
  import Attachments from '../components/Attachments.svelte'
  import CategoryPick from '../components/CategoryPick.svelte'
  import Edit from './Edit.svelte'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import CalendarClock from '@lucide/svelte/icons/calendar-clock'
  import Globe from '@lucide/svelte/icons/globe'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import PanelRightOpen from '@lucide/svelte/icons/panel-right-open'
  import Pin from '@lucide/svelte/icons/pin'
  import Presentation from '@lucide/svelte/icons/presentation'
  import X from '@lucide/svelte/icons/x'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import ItemTags from '../components/ItemTags.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import Properties from '../components/Properties.svelte'
  import PanelToggles from '../components/PanelToggles.svelte'
  import Sheet from '../components/Sheet.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Section from '../components/ui/Section.svelte'
  import PickButton from '../components/ui/PickButton.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import TypeIcon, { typeIcons } from '../components/ui/TypeIcon.svelte'
  import Favicon from '../components/ui/Favicon.svelte'
  import { siteLabel } from '../lib/bookmarks'
  import { ItemService, UI, message, type Collection, type Item } from '../lib/api'
  import { setExpr } from '../lib/fields'
  import { categorized } from '../lib/categories'
  import { currentHeading, outlineOf, readMinutes, wordCount, type Heading } from '../lib/itemview'
  import { globeTypes, href, itemHref, itemTypes } from '../lib/route'
  import { dayShort } from '../lib/dates'
  import { app, attempt, confirmDialog, go, openDraft } from '../lib/state.svelte'
  import { openBoard } from '../lib/boards'

  let { id, edit = '' }: { id: string; edit?: string } = $props()

  let item = $state<Item | null>(null)
  let html = $state('')
  let error = $state('')
  let external = $state(false)
  let details = $state(false)
  let notebooks: Collection[] = $state([])
  // The column beside the text on the desktop, unless hidden (decision 0060).
  let detailsShown = $derived(!app.mobile && !app.hiddenPanels.details)
  let detailsWidth = $derived(app.columnWidths['item.details'])
  let aside: HTMLElement | undefined = $state()
  let canExternal = $derived(app.settings?.platform?.external_editor ?? true)

  $effect(() => {
    void app.version
    const want = id
    Promise.all([ItemService.Get(want), ItemService.Render(want)])
      .then(([it, r]) => {
        if (want !== id) return
        // A feed is edited in Manage feeds (decision 0122), also from a notebook's list.
        if (it?.type === 'feed') return location.replace(itemHref('feed', want))
        item = it
        html = r?.html ?? ''
        error = ''
      })
      .catch((e) => {
        if (want === id) (item = null), (error = message(e))
      })
  })

  $effect(() => {
    void app.version
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  let notebookName = $derived(notebooks.find((n) => n.slug === item?.notebook)?.name || item?.notebook || '')
  let category = $derived(item?.fields?.find((f) => f.name === 'category')?.value ?? '')
  // A bookmark's or feed's address, shown under its title (decision 0114).
  let linkURL = $derived(item && (item.type === 'bookmark' || item.type === 'feed') ? (item.fields?.find((f) => f.name === 'url')?.value ?? '') : '')
  let words = $derived(wordCount(item?.body ?? ''))
  // While the item is edited, the headings are those of the text being typed.
  let editor: { jump(hid: string): void } | undefined = $state()
  let editOutline: Heading[] = $state([])
  let editCurrent = $state(-1)
  let outline = $derived(edit ? editOutline : outlineOf(html))

  /** when is a date of the meta line: day and month, the year when not this year's. */
  function when(iso: string): string {
    const d = new Date(iso)
    const thisYear = d.getFullYear() === new Date().getFullYear()
    return d.toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: thisYear ? undefined : 'numeric' })
  }

  // The outline marks the heading being read: the last one above the top
  // third of the text's pane (it scrolls in the article).
  let article: HTMLElement | undefined = $state()
  let current = $state(-1)
  let marked = $derived(edit ? editCurrent : current)
  /** The height of the part that stays on top, so headings scrolled to land below it. */
  let topHeight = $state(0)

  function spy() {
    if (!article || !outline.length) return (current = -1)
    const box = article.getBoundingClientRect()
    const tops = outline.map((h) => document.getElementById(h.id)?.getBoundingClientRect().top ?? Infinity)
    current = currentHeading(tops, box.top + box.height / 3)
  }
  $effect(() => {
    void outline
    requestAnimationFrame(spy)
  })

  function jump(e: MouseEvent, hid: string) {
    e.preventDefault()
    if (edit) return editor?.jump(hid)
    document.getElementById(hid)?.scrollIntoView({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
  }

  /** tick ticks or unticks a task-list box of the text (decision 0054); the page reloads with the saved text. */
  async function tick(n: number, checked: boolean) {
    if (!item) return
    try {
      item = await ItemService.SetTask(item.id, item.updated, n, checked)
    } catch (e) {
      app.changed() // read it again: it changed since it was shown
      throw e
    }
  }

  async function editExternal() {
    external = true
    try {
      const res = await ItemService.OpenExternal(id)
      if (res?.outcome === 'invalid') app.notify(res.error ?? t('item.invalid'), true)
      else if (res?.outcome === 'saved') app.notify(res.merged ? t('item.saved_merged') : t('item.saved'))
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      external = false
    }
  }

  /** The project an idea was promoted to, or ''. */
  let promotedTo = $derived.by(() => {
    const it: Item | null = item
    if (it?.type !== 'idea') return ''
    return it.fields?.find((f) => f.name === 'promoted_to')?.value ?? ''
  })

  async function promote() {
    if (!item) return
    const p = await attempt(ItemService.Promote(item.id), t('item.promoted'))
    if (p) go(itemHref('project', p.id))
  }

  /** A draft work item for the website from this project (decision 0131). */
  async function makeWork() {
    if (!item) return
    const w = await attempt(ItemService.MakeWork(item.id), t('item.work_made'))
    if (w) go(itemHref('work', w.id))
  }

  /**
   * Marks the item for the website, or takes the mark off (decision 0042).
   * A website item is published today (or on its date) or made a draft
   * again (decision 0127).
   */
  async function togglePublish() {
    if (!item) return
    const on = !(item.published || item.scheduled)
    const done = !item.web ? (on ? t('item.published') : t('item.unpublished')) : on ? t('item.web.published') : t('item.web.drafted')
    const it = await attempt(ItemService.Publish(item.id, on), done)
    if (it) item = it
  }

  /** The publish date of a website item. */
  let webDay = $derived(item?.fields?.find((f) => f.name === 'published')?.value ?? '')

  async function togglePin() {
    if (!item) return
    const it = await attempt(ItemService.Set(item.id, [`pinned=${!item.pinned}`]))
    if (it) item = it
  }

  async function toggleArchive() {
    if (!item) return
    const on = !item.archived
    const it = await attempt(ItemService.Set(item.id, [`archived=${on}`]), on ? t('item.archived') : t('item.unarchived'))
    if (it) item = it
  }

  async function remove() {
    if (!item) return
    if (!(await confirmDialog({ title: t('item.delete.title', { title: item.title }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(ItemService.Delete(item.id), t('item.deleted'))) !== undefined) go(href('items', item.type))
  }

  const startEdit = () => openDraft(ItemService.Edit(id))

  // The ⋯ menu opens under its button.
  let moreAt: HTMLElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  /** openMenu opens a menu under the button clicked. */
  function openMenu(e: MouseEvent, entries: MenuEntry[]) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    menu = { x: r.left, y: r.bottom + 4, entries }
  }

  const notebookMenu = (e: MouseEvent) =>
    openMenu(
      e,
      notebooks.map((n) => ({ label: n.name || n.slug, action: () => set('collection', n.slug), disabled: n.slug === item?.notebook })),
    )

  async function set(field: string, value: string) {
    if (!item) return
    const it = await attempt(ItemService.Set(item.id, [setExpr(field, value)]))
    if (it) item = it
  }

  const typeMenu = (e: MouseEvent) =>
    openMenu(
      e,
      itemTypes.map((ty) => ({ label: typeName(ty), icon: typeIcons[ty], action: () => convert(ty), disabled: ty === item?.type })),
    )

  async function convert(to: string) {
    if (!item) return
    const it = await attempt(ItemService.Convert(item.id, to), t('props.converted', { type: typeName(to) }))
    if (it) item = it
  }

  function more() {
    if (!item || !moreAt) return
    const r = moreAt.getBoundingClientRect()
    const entries: MenuEntry[] = []
    if (item.type === 'idea')
      entries.push(
        promotedTo
          ? { label: t('item.menu.open_project'), action: () => go(itemHref('project', promotedTo)) }
          : { label: t('item.menu.promote'), action: promote },
      )
    if (item.type === 'project') entries.push({ label: t('item.menu.make_work'), action: makeWork })
    if (entries.length) entries.push(null)
    entries.push({ label: item.archived ? t('items.menu.unarchive') : t('items.menu.archive'), action: toggleArchive })
    entries.push({ label: t('common.delete'), action: remove, danger: true })
    menu = { x: r.left, y: r.bottom + 4, entries }
  }
</script>

{#snippet notebookPick()}
  <PickButton label={t('props.notebook')} value={notebookName} onclick={notebookMenu}>{notebookName}</PickButton>
{/snippet}

{#snippet categoryPick(it: Item)}
  <CategoryPick type={it.type} value={category} onpick={(c) => set('category', c)} />
{/snippet}

{#snippet panel(it: Item)}
  {#if it.fields?.some((f) => f.name !== 'category')}
    <Section title={t('item.details.properties')}>
      <Properties item={it} onchange={(x) => (item = x)} />
    </Section>
  {/if}
  {#if outline.length}
    <Section title={t('item.details.outline')} count={outline.length}>
      <ol class="outline">
        {#each outline as h, i (h.id)}
          <li style:--lvl={h.level - Math.min(...outline.map((o) => o.level))}>
            <a href={`#${h.id}`} class:current={i === marked} aria-current={i === marked ? 'location' : undefined} onclick={(e) => jump(e, h.id)}>{h.text}</a>
          </li>
        {/each}
      </ol>
    </Section>
  {/if}
  <Links refId={it.id} outgoing editable />
  <Attachments itemId={it.id} />
{/snippet}

{#if error}
  <div class="screen"><p class="error">{error}</p></div>
{:else if item}
  <div class="view" class:nodetails={!detailsShown} style:--details-w={detailsWidth ? `${detailsWidth}px` : null}>
    {#if edit}
      {#key edit}<Edit bind:this={editor} bind:outline={editOutline} bind:current={editCurrent} id={edit} embedded panels={['list', 'details']} />{/key}
    {:else}
    <article class="screen" bind:this={article} onscroll={spy} style:scroll-padding-top="{topHeight + 12}px">
      <!-- The toolbar, title, meta line and tags stay on top; the text scrolls under them. -->
      <div class="top" bind:clientHeight={topHeight}>
      <div class="toolbar">
        <nav class="crumbs" aria-label={t('item.breadcrumb')}>
          {@render notebookPick()}
          {#if categorized(item.type)}
            <span class="sep" aria-hidden="true">›</span>
            {@render categoryPick(item)}
          {/if}
          {#if item.editing}<span class="state" title={t('item.edit_in_progress')}>{t('item.state.editing')}</span>{/if}
        </nav>
        <span class="spacer"></span>
        {#if item.board}
          <IconButton kind="primary" icon={Presentation} label={t('item.open_board')} onclick={() => openBoard(id)} />
        {:else}
          <Segmented
            label={t('item.mode')}
            value="read"
            options={[
              { id: 'read', label: t('item.mode.read') },
              { id: 'edit', label: item.editing ? t('item.continue_editing') : t('item.mode.edit') },
            ]}
            onchange={(m) => m === 'edit' && startEdit()}
          />
        {/if}
        <IconButton icon={Pin} label={item.pinned ? t('item.unpin') : t('item.pin')} pressed={item.pinned} onclick={togglePin} />
        {#if item.web}
          <IconButton
            icon={item.scheduled ? CalendarClock : Globe}
            label={item.scheduled
              ? t('item.web.scheduled', { day: dayShort(webDay) })
              : item.published
                ? t('item.web.on')
                : t('item.web.off')}
            pressed={item.published || item.scheduled}
            onclick={togglePublish}
          />
        {:else if (globeTypes as readonly string[]).includes(item.type)}
          <IconButton
            icon={Globe}
            label={item.published ? t('item.publish.on') : t('item.publish.off')}
            pressed={item.published}
            onclick={togglePublish}
          />
        {/if}
        {#if canExternal}
          <IconButton
            icon={external ? LoaderCircle : ExternalLink}
            label={external ? t('item.external.editing') : t('item.external.edit')}
            onclick={editExternal}
            disabled={external}
            busy={external}
          />
        {/if}
        <span class="more" bind:this={moreAt}><IconButton icon={Ellipsis} label={t('item.more')} onclick={more} /></span>
        {#if app.mobile}<IconButton icon={PanelRightOpen} label={t('item.details')} onclick={() => (details = true)} />{/if}
        <PanelToggles panels={['list', 'details']} />
      </div>
      <header class="head">
        <h1>{item.title || t('items.untitled')}</h1>
        <p class="meta">
          <span>
            <PickButton label={t('props.type')} value={typeName(item.type)} onclick={typeMenu}>
              <TypeIcon type={item.type} size={13} />{typeName(item.type)}
            </PickButton>
          </span>
          {#if app.mobile}
            <span>{@render notebookPick()}</span>
            {#if categorized(item.type)}<span>{@render categoryPick(item)}</span>{/if}
          {/if}
          {#if item.archived}<span>{t('item.archived')}</span>{/if}
          <span title={new Date(item.updated).toLocaleString(locale())}>{t('props.updated', { when: when(item.updated) })}</span>
          <span title={new Date(item.created).toLocaleString(locale())}>{t('props.created', { when: when(item.created) })}</span>
          {#if words}
            <span>{t('item.meta.words', { n: words })}</span>
            <span>{t('item.meta.read', { n: readMinutes(words) })}</span>
          {/if}
        </p>
        {#if linkURL}
          <a
            class="link-url"
            href={linkURL}
            title={linkURL}
            onclick={(e) => {
              e.preventDefault()
              UI.OpenURL(linkURL).catch((err) => app.notify(message(err), true))
            }}><Favicon url={linkURL} size={16} /><span>{siteLabel(linkURL)}</span><ExternalLink size={13} /></a
          >
        {/if}
        <ItemTags {item} onchange={(x) => (item = x)} />
      </header>
      </div>
      {#if html.trim()}
        <!-- A gallery's photos as a grid (decision 0132). -->
        <div class:gallery={item.type === 'gallery'}><Markdown {html} runItem={item.id} {tick} /></div>
      {:else if !linkURL}<p class="muted">{t(item.type === 'gallery' ? 'item.gallery.empty' : 'item.no_text')}</p>{/if}
    </article>
    {/if}
    {#if detailsShown}
      <!-- in the grid, not the column: the column scrolls -->
      <Splitter column="item.details" label={t('item.resize_details')} gridColumn="2" target={aside} />
      <aside bind:this={aside} aria-label={t('item.details')}>
        <header class="aside-head">
          <h2>{t('item.details')}</h2>
          <IconButton flat size={15} icon={X} label={t('panels.details.hide')} onclick={() => app.togglePanel('details')} />
        </header>
        {@render panel(item)}
      </aside>
    {/if}
  </div>
  {#if app.mobile && details}
    <Sheet title={t('item.details')} onclose={() => (details = false)}>
      <div class="sheet">{@render panel(item)}</div>
    </Sheet>
  {/if}
  {#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}
{/if}

<style>
  /* A gallery's photo lines: each paragraph of images a wrapping row. */
  .gallery :global(p:has(> img)) {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .gallery :global(p:has(> img) > img) {
    height: 11rem;
    width: auto;
    max-width: 100%;
    object-fit: cover;
    border-radius: var(--radius-sm, 4px);
  }
  .gallery :global(p:has(> img) > br) {
    display: none;
  }
  .view {
    position: relative;
    display: grid;
    grid-template-columns: 1fr var(--details-w, 17rem);
    /* One row the height of the pane: the text, the editor and the column scroll inside it. */
    grid-template-rows: minmax(0, 1fr);
    height: 100%;
  }
  .view.nodetails {
    grid-template-columns: 1fr;
  }
  aside {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    border-left: 1px solid var(--border);
    padding: 0.75rem 1rem 1.5rem;
    overflow-y: auto;
    background: var(--bg-alt);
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
  .sheet {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    font-size: var(--text-sm);
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .crumbs .sep {
    color: var(--fg-faint);
  }
  .crumbs .state {
    margin-left: 0.4rem;
    font-size: var(--text-xs);
    color: var(--warn, var(--fg-muted));
  }
  .more {
    display: inline-flex;
  }
  /* Stays at the top of the article while the text scrolls under it. */
  .top {
    position: sticky;
    top: -1.25rem; /* the article's top padding: no gap above it once stuck */
    z-index: 3;
    margin: -1.25rem -1.5rem 1.5rem;
    padding: 1.25rem 1.5rem 0.9rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
  }
  .head {
    margin: 0.5rem 0 0;
  }
  .head h1 {
    margin: 0 0 0.4rem;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.2rem 0;
    margin: 0 0 0.75rem;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }
  .meta > span + span::before {
    content: '·';
    margin: 0 0.5rem;
    color: var(--fg-faint);
  }
  .outline {
    list-style: none;
    margin: 0;
    padding: 0;
    border-left: 1px solid var(--border);
  }
  .outline li {
    padding-left: calc(0.75rem + var(--lvl, 0) * 0.85rem);
  }
  .outline a {
    display: block;
    margin-left: -1px;
    padding: 0.2rem 0;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .outline a:hover {
    color: var(--fg);
  }
  .outline a.current {
    color: var(--accent);
    font-weight: 500;
  }
  .outline li:has(a.current) {
    box-shadow: inset 2px 0 0 var(--accent);
  }

  /* The text fills the pane at every width. Wide screens (1920×1080): the properties pane grows. */
  @media (min-width: 1600px) {
    .view {
      grid-template-columns: 1fr var(--details-w, 22rem);
    }
    .view.nodetails {
      grid-template-columns: 1fr;
    }
  }
  :global(html.mobile) .top {
    top: -0.75rem;
    margin: -0.75rem -0.9rem 1.25rem;
    padding: 0.75rem 0.9rem 0.75rem;
  }
  :global(html.mobile) .view {
    grid-template-columns: 1fr;
  }
  :global(html.mobile) .crumbs {
    display: none;
  }
  .link-url {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    max-width: 100%;
    margin: 0.1rem 0 0.5rem;
    color: var(--accent);
  }
  .link-url span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
