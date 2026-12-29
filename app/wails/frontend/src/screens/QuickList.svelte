<script lang="ts">
  // The quick list window (decision 0047): the items of one type, opened by
  // `life-desktop --list <type>` or the palette, without the main window. Type
  // to filter; ↑/↓ select; Enter or a click opens the item in the quick
  // viewer, and Go closes the list then unless Settings keeps it
  // (keep_quick_list); Escape clears the filter, then closes.
  import { locale, t, typesName } from '../lib/i18n.svelte'
  import { onMount, tick } from 'svelte'
  import { ItemService, UI, message, type ItemSummary } from '../lib/api'
  import { Window } from '@wailsio/runtime'
  import { filterItems, onShown, step, windowTitle } from '../lib/quicklist'
  import { app } from '../lib/state.svelte'

  let { type }: { type: string } = $props()


  let items: ItemSummary[] = $state([])
  let query = $state('')
  let selected = $state('') // an item id
  let error = $state('')
  let input: HTMLInputElement
  let list: HTMLElement

  let shown = $derived(filterItems(items, query))
  let index = $derived(shown.findIndex((it) => it.id === selected))

  $effect(() => {
    void app.version
    const want = type
    ItemService.List({ type: want, boards: want === 'note' ? 'exclude' : '', tags: [], status: '', category: '', notebook: '', archived: '', pinned: false, pinned_first: false, sort: '', limit: 500 })
      .then((v) => {
        if (want === type) (items = v ?? []), (error = '')
      })
      .catch((e) => (error = message(e)))
  })

  // Another type (a second --list): start over.
  $effect(() => {
    void type
    query = ''
    selected = ''
    // The window's title says what it lists (the window manager's bar, Alt+Tab).
    Window.SetTitle(windowTitle(typesName(type))).catch(() => {})
  })

  // The selection follows the filter: the first row when it falls out.
  $effect(() => {
    if (index < 0 && shown.length) selected = shown[0].id
  })

  onMount(() => onShown(shown_))

  function shown_() {
    query = ''
    selected = shown[0]?.id ?? ''
    list?.scrollTo(0, 0)
    input?.focus()
  }

  async function move(delta: number) {
    const i = step(index, delta, shown.length)
    if (i < 0) return
    selected = shown[i].id
    await tick()
    list?.querySelector('li.selected')?.scrollIntoView({ block: 'nearest' })
  }

  async function open(id: string) {
    selected = id
    try {
      await UI.OpenViewer(id)
    } catch (e) {
      error = message(e)
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') move(e.key === 'ArrowDown' ? 1 : -1)
    else if (e.key === 'PageDown' || e.key === 'PageUp') move(e.key === 'PageDown' ? 10 : -10)
    else if (e.key === 'Enter' && index >= 0) open(shown[index].id)
    else if (e.key === 'Escape') {
      if (query) query = ''
      else UI.CloseQuick('list')
    } else return
    e.preventDefault()
  }
</script>

<!-- The filter keeps the focus, also each time the window comes back; shown
     again (life:shown, quick_desktop.go) the list starts afresh at the top. -->
<svelte:window onkeydown={keys} onfocus={() => input?.focus()} />

<div class="quick">
  <header class="row">
    <h1>{typesName(type)}</h1>
    <span class="spacer"></span>
    <span class="muted small">{shown.length !== items.length ? t('quick.of', { shown: shown.length, total: items.length }) : shown.length}</span>
  </header>
  <!-- svelte-ignore a11y_autofocus -->
  <input bind:this={input} bind:value={query} placeholder={t('quick.filter')} aria-label={t('quick.filter.label')} autofocus spellcheck="false" />
  {#if error}<p class="error">{error}</p>{/if}
  <ul bind:this={list} class:memo={type === 'memo'} role="listbox" aria-label={typesName(type)}>
    {#each shown as it (it.id)}
      <li class:selected={it.id === selected} role="option" aria-selected={it.id === selected}>
        <button onclick={() => open(it.id)} tabindex="-1">
          <strong class="title">{it.title || '(untitled)'}</strong>
          {#if it.excerpt && type !== 'memo'}<span class="muted excerpt">{it.excerpt}</span>{/if}
          <span class="muted small">
            {#if it.category}<span class="category">{it.category}</span>{' · '}{/if}{new Date(it.updated).toLocaleDateString(locale())}{#each it.tags as tag (tag)}&nbsp;#{tag}{/each}
          </span>
        </button>
      </li>
    {:else}
      <li class="empty muted">{items.length ? t('quick.no_match') : t('items.empty')}</li>
    {/each}
  </ul>
  <footer class="muted small">{t('quick.list.footer', { esc: t(query ? 'palette.esc.clears' : 'palette.esc.closes') })}</footer>
</div>

<style>
  .quick {
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem;
    background: var(--panel);
  }
  h1 {
    font-size: 1.1rem;
    margin: 0;
  }
  ul {
    flex: 1;
    overflow-y: auto;
    margin: 0;
    padding: 0;
    list-style: none;
    border-top: 1px solid var(--border);
  }
  li {
    border-bottom: 1px solid var(--border);
  }
  li.empty {
    padding: 0.75rem 0.5rem;
    border: none;
  }
  button {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 0.15rem;
    width: 100%;
    text-align: left;
    border: none;
    border-radius: 0;
    background: none;
    padding: 0.45rem 0.5rem;
  }
  button:hover {
    background: var(--bg-hover);
  }
  li.selected button {
    background: var(--bg-hover);
    box-shadow: inset 3px 0 0 var(--accent);
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* A memo is its text: show up to three lines of it. */
  ul.memo .title {
    white-space: normal;
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    font-weight: normal;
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
  p {
    margin: 0;
  }
</style>
