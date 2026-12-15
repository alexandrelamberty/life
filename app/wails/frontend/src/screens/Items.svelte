<script lang="ts">
  // A list of items with a preview of the selected one (split view), or its
  // editor (?edit=<buffer>, decision 0036). On the phone, the list, or the
  // selected item full screen with a way back.
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Globe from '@lucide/svelte/icons/globe'
  import Pin from '@lucide/svelte/icons/pin'
  import PinOff from '@lucide/svelte/icons/pin-off'
  import Plus from '@lucide/svelte/icons/plus'
  import IconButton from '../components/IconButton.svelte'
  import Splitter from '../components/Splitter.svelte'
  import Edit from './Edit.svelte'
  import ItemView from './ItemView.svelte'
  import { ItemService, message, type Category, type Collection, type ItemSummary, type Tag } from '../lib/api'
  import { categorized, categoryOptions } from '../lib/categories'
  import { showList } from '../lib/columns'
  import { choices } from '../lib/fields'
  import { orderOf, parseStored, sorts, storageKey, type Order } from '../lib/listsort'
  import { href } from '../lib/route'
  import { app, go, openDraft } from '../lib/state.svelte'

  let { type = '' }: { type?: string } = $props()

  let items: ItemSummary[] = $state([])
  let notebooks: Collection[] = $state([])
  let tags: Tag[] = $state([])
  let categories: Category[] = $state([])
  let error = $state('')

  let q = $derived(app.route.query)
  let selected = $derived(q.id ?? '')
  let editing = $derived(q.edit ?? '')
  // Hidden by Ctrl+B while an item is open (decision 0060).
  let listShown = $derived(showList(app.hiddenPanels.list, !!selected || !!editing, app.mobile))
  let listWidth = $derived(app.columnWidths['items.list'])

  // The filters, one by one, so that selecting an item (q.id) does not load the list again.
  let tag = $derived(q.tag ?? '')
  let status = $derived(q.status ?? '')
  let notebook = $derived(q.notebook ?? '')
  let archived = $derived(q.archived ?? '')
  let category = $derived(q.category ?? '')
  // The order: the address's, else the one last chosen for this type (decision 0061).
  let saved = $state(0)
  let order = $derived.by(() => {
    void saved
    return orderOf(q, parseStored(readStored(storageKey(type))))
  })
  let sort = $derived(order.sort)
  let pinnedFirst = $derived(order.pinnedFirst)
  let statusChoices = $derived(type ? choices(type, 'status') : null)

  $effect(() => {
    void app.version
    const f = { type, tags: tag ? [tag] : [], status, category, notebook, archived, pinned: false, pinned_first: pinnedFirst, sort, limit: 500 }
    ItemService.List(f)
      .then((v) => ((items = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })
  $effect(() => {
    void app.version
    ItemService.Notebooks().then((v) => (notebooks = v ?? []))
    ItemService.Tags().then((v) => (tags = v ?? []))
    if (categorized(type)) ItemService.Categories(type).then((v) => (categories = v ?? []))
  })

  function readStored(k: string): string | null {
    try {
      return localStorage.getItem(k)
    } catch {
      return null
    }
  }

  /** setOrder remembers the order for this type and shows it; the selected item stays. */
  function setOrder(o: Order) {
    try {
      localStorage.setItem(storageKey(type), JSON.stringify(o))
    } catch {
      // storage unavailable: the address keeps the order until the list is left
    }
    saved++
    const p = new URLSearchParams(q)
    p.set('sort', o.sort)
    p.set('pinned', o.pinnedFirst ? 'top' : 'off')
    go(href('items', type || undefined) + '?' + p.toString())
  }

  /** with sets (or clears) a query parameter of this list. */
  function withQuery(key: string, value: string): string {
    const p = new URLSearchParams(q)
    if (value) p.set(key, value)
    else p.delete(key)
    if (key !== 'id') p.delete('id')
    p.delete('edit') // another item or another list leaves the editor; its text is kept
    const s = p.toString()
    return href('items', type || undefined) + (s ? '?' + s : '')
  }

  function key(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    const i = items.findIndex((it) => it.id === selected)
    const next = items[e.key === 'ArrowDown' ? Math.min(i + 1, items.length - 1) : Math.max(i - 1, 0)]
    if (next) go(withQuery('id', next.id))
    e.preventDefault()
  }

  const titles: Record<string, string> = { memo: 'Memos', note: 'Notes', project: 'Projects', idea: 'Ideas', article: 'Articles' }
</script>

<div class="split" class:open={!!selected || !!editing} class:nolist={!listShown} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
  <section class="pane">
    {#if !app.mobile}<Splitter column="items.list" label="Resize the list" />{/if}
    <div class="toolbar">
      <h1>{titles[type] ?? 'Items'}</h1>
      <span class="spacer"></span>
      {#if type}
        <IconButton kind="primary" icon={Plus} label="New {type}" onclick={() => openDraft(ItemService.New(type, q.notebook ?? ''))} />
      {/if}
    </div>
    <div class="row filters" class:grid={categorized(type) || !!statusChoices}>
      <select value={q.notebook ?? ''} onchange={(e) => go(withQuery('notebook', e.currentTarget.value))} aria-label="Notebook">
        <option value="">All notebooks</option>
        {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
      </select>
      <select value={q.tag ?? ''} onchange={(e) => go(withQuery('tag', e.currentTarget.value))} aria-label="Tag">
        <option value="">All tags</option>
        {#each tags as t (t.name)}<option value={t.name}>#{t.name} ({t.count})</option>{/each}
        {#if q.tag && !tags.some((t) => t.name === q.tag)}<option value={q.tag}>#{q.tag}</option>{/if}
      </select>
      {#if categorized(type)}
        <select value={category} onchange={(e) => go(withQuery('category', e.currentTarget.value))} aria-label="Category">
          <option value="">All categories</option>
          {#each categoryOptions(categories) as c (c.name.toLowerCase())}
            <option value={c.name}>{'\u2003'.repeat(c.depth)}{c.label} ({c.count})</option>
          {/each}
          {#if category && !categories.some((c) => c.name.toLowerCase().startsWith(category.toLowerCase()))}
            <option value={category}>{category}</option>
          {/if}
        </select>
      {/if}
      {#if statusChoices}
        <select value={status} onchange={(e) => go(withQuery('status', e.currentTarget.value))} aria-label={type === 'article' ? 'Read status' : 'Status'}>
          <option value="">{type === 'article' ? 'Any read status' : 'Any status'}</option>
          {#each statusChoices as s (s)}<option value={s}>{s}</option>{/each}
        </select>
      {/if}
      <select value={q.archived ?? ''} onchange={(e) => go(withQuery('archived', e.currentTarget.value))} aria-label="Archived">
        <option value="">Not archived</option>
        <option value="only">Archived</option>
        <option value="include">Both</option>
      </select>
    </div>
    <div class="row order">
      <select value={sort} onchange={(e) => setOrder({ sort: e.currentTarget.value as Order['sort'], pinnedFirst })} aria-label="Sort">
        {#each sorts as [v, label] (v)}<option value={v}>{label}</option>{/each}
      </select>
      <IconButton
        icon={pinnedFirst ? Pin : PinOff}
        label={pinnedFirst ? 'Pinned items on top: click to sort them with the others' : 'Put pinned items on top'}
        pressed={pinnedFirst}
        onclick={() => setOrder({ sort, pinnedFirst: !pinnedFirst })}
      />
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <ul class="list" tabindex="0" onkeydown={key}>
      {#each items as it (it.id)}
        <li class:selected={it.id === selected}>
          <a href={withQuery('id', it.id)}>
            <div class="row">
              {#if it.pinned}<span class="pin" title="Pinned" aria-label="Pinned"><Pin size={14} /></span>{/if}
              {#if it.published}<span class="pin" title="Published on the website" aria-label="Published"><Globe size={14} /></span>{/if}
              <strong class="title">{it.title || '(untitled)'}</strong>
              <span class="spacer"></span>
              {#if !type}<span class="chip">{it.type}</span>{/if}
              {#if it.status}<span class="chip">{it.status}</span>{/if}
            </div>
            {#if it.excerpt}<div class="muted excerpt">{it.excerpt}</div>{/if}
            <div class="muted small">
              {#if it.category}<span class="category">{it.category}</span>{' · '}{/if}{new Date(it.updated).toLocaleDateString()} · {it.notebook}{#each it.tags as t (t)}&nbsp;#{t}{/each}
            </div>
          </a>
        </li>
      {:else}
        <li class="empty">Nothing here yet.</li>
      {/each}
    </ul>
  </section>
  {/if}
  <section class="detail">
    {#if selected || editing}
      {#if app.mobile}
        <a class="back" href={withQuery('id', '')}><ChevronLeft size={20} />{titles[type] ?? 'Items'}</a>
      {/if}
      {#if selected}
        {#key selected}<ItemView id={selected} edit={editing} />{/key}
      {:else}
        <!-- a new item: nothing saved yet, so no properties beside it -->
        {#key editing}<Edit id={editing} embedded panels={['list']} />{/key}
      {/if}
    {:else}
      <p class="empty">Select an item.</p>
    {/if}
  </section>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, minmax(18rem, 26rem)) 1fr;
    height: 100%;
  }
  .split.nolist {
    grid-template-columns: 1fr;
  }
  .pane {
    position: relative;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    padding: 1rem 0 0;
    min-height: 0;
  }
  .pane > .toolbar,
  .filters,
  .pane > p {
    padding: 0 1rem;
  }
  .filters,
  .order {
    margin-bottom: 0.75rem;
  }
  .pane > .order {
    padding: 0 1rem;
    flex-wrap: nowrap;
  }
  .order select {
    flex: 1;
    min-width: 0;
  }
  /* Side by side while each keeps its words; one under another in a narrow list (decision 0060). */
  .filters select {
    flex: 1 1 9rem;
    min-width: 0;
  }
  /* Notes have four filters: two by two, or one per row in a narrow list. */
  .filters.grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 10rem), 1fr));
  }
  ul {
    overflow-y: auto;
    flex: 1;
    border-top: 1px solid var(--border);
  }
  ul:focus {
    outline: none;
  }
  .pin {
    display: inline-flex;
    flex: none;
    align-self: center;
    color: var(--accent);
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .excerpt {
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .small {
    font-size: 0.8em;
  }
  .category {
    color: var(--accent);
  }
  .detail {
    min-width: 0;
    overflow: hidden;
  }
  .back {
    display: none;
  }

  /* The phone: one pane at a time. */
  :global(html.mobile) .split {
    grid-template-columns: 1fr;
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
  :global(html.mobile) .pane > .order,
  :global(html.mobile) .filters {
    padding: 0 0.9rem;
  }
  :global(html.mobile) .filters select {
    flex: 1 1 8rem;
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
