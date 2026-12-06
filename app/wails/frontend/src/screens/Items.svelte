<script lang="ts">
  // A list of items with a preview of the selected one (split view).
  import ItemView from './ItemView.svelte'
  import { ItemService, message, type Collection, type ItemSummary, type Tag } from '../lib/api'
  import { href } from '../lib/route'
  import { app, go, openDraft } from '../lib/state.svelte'

  let { type = '' }: { type?: string } = $props()

  let items: ItemSummary[] = $state([])
  let notebooks: Collection[] = $state([])
  let tags: Tag[] = $state([])
  let error = $state('')

  let q = $derived(app.route.query)
  let selected = $derived(q.id ?? '')

  $effect(() => {
    void app.version
    const f = {
      type,
      tags: q.tag ? [q.tag] : [],
      status: q.status ?? '',
      notebook: q.notebook ?? '',
      archived: q.archived ?? '',
      pinned: false,
      sort: q.sort ?? '',
      limit: 500,
    }
    ItemService.List(f)
      .then((v) => ((items = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })
  $effect(() => {
    void app.version
    ItemService.Notebooks().then((v) => (notebooks = v ?? []))
    ItemService.Tags().then((v) => (tags = v ?? []))
  })

  /** with sets (or clears) a query parameter of this list. */
  function withQuery(key: string, value: string): string {
    const p = new URLSearchParams(q)
    if (value) p.set(key, value)
    else p.delete(key)
    if (key !== 'id') p.delete('id')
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

<div class="split">
  <section class="pane">
    <div class="toolbar">
      <h1>{titles[type] ?? 'Items'}</h1>
      <span class="spacer"></span>
      {#if type}<button class="primary" onclick={() => openDraft(ItemService.New(type, q.notebook ?? ''))}>New</button>{/if}
    </div>
    <div class="row filters">
      <select value={q.notebook ?? ''} onchange={(e) => go(withQuery('notebook', e.currentTarget.value))} aria-label="Notebook">
        <option value="">All notebooks</option>
        {#each notebooks as n (n.slug)}<option value={n.slug}>{n.name || n.slug}</option>{/each}
      </select>
      <select value={q.tag ?? ''} onchange={(e) => go(withQuery('tag', e.currentTarget.value))} aria-label="Tag">
        <option value="">All tags</option>
        {#each tags as t (t.name)}<option value={t.name}>#{t.name} ({t.count})</option>{/each}
        {#if q.tag && !tags.some((t) => t.name === q.tag)}<option value={q.tag}>#{q.tag}</option>{/if}
      </select>
      <select value={q.archived ?? ''} onchange={(e) => go(withQuery('archived', e.currentTarget.value))} aria-label="Archived">
        <option value="">Not archived</option>
        <option value="only">Archived</option>
        <option value="include">Both</option>
      </select>
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
    <ul class="list" tabindex="0" onkeydown={key}>
      {#each items as it (it.id)}
        <li class:selected={it.id === selected}>
          <a href={withQuery('id', it.id)}>
            <div class="row">
              {#if it.pinned}<span title="pinned">📌</span>{/if}
              <strong class="title">{it.title || '(untitled)'}</strong>
              <span class="spacer"></span>
              {#if !type}<span class="chip">{it.type}</span>{/if}
              {#if it.status}<span class="chip">{it.status}</span>{/if}
            </div>
            {#if it.excerpt}<div class="muted excerpt">{it.excerpt}</div>{/if}
            <div class="muted small">
              {new Date(it.updated).toLocaleDateString()} · {it.notebook}{#each it.tags as t (t)}&nbsp;#{t}{/each}
            </div>
          </a>
        </li>
      {:else}
        <li class="empty">Nothing here yet.</li>
      {/each}
    </ul>
  </section>
  <section class="detail">
    {#if selected}
      {#key selected}<ItemView id={selected} compact />{/key}
    {:else}
      <p class="empty">Select an item.</p>
    {/if}
  </section>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(18rem, 26rem) 1fr;
    height: 100%;
  }
  .pane {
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
  .filters {
    margin-bottom: 0.75rem;
  }
  .filters select {
    flex: 1;
    min-width: 0;
  }
  ul {
    overflow-y: auto;
    flex: 1;
    border-top: 1px solid var(--border);
  }
  ul:focus {
    outline: none;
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
  .detail {
    min-width: 0;
    overflow: hidden;
  }
</style>
