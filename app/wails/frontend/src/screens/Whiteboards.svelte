<script lang="ts">
  import IconButton from '../components/IconButton.svelte'
  // Whiteboards (decision 0108): the gallery on the left, a card per board
  // with its picture, date and notebook, and a search that also reads the
  // words written on the boards; the board chosen fills the rest of the
  // window. On the phone, one pane at a time.
  import { locale, t } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Plus from '@lucide/svelte/icons/plus'
  import Presentation from '@lucide/svelte/icons/presentation'
  import Search from '@lucide/svelte/icons/search'
  import BoardCanvas from '../components/boards/BoardCanvas.svelte'
  import BoardThumb from '../components/boards/BoardThumb.svelte'
  import Splitter from '../components/Splitter.svelte'
  import EmptyState from '../components/ui/EmptyState.svelte'
  import { ItemService, message, type Collection, type ItemSummary } from '../lib/api'
  import { newBoard } from '../lib/boards'
  import { collectionColors } from '../lib/colors'
  import { showList } from '../lib/columns'
  import { timeOf } from '../lib/dates'
  import { debounce } from '../lib/debounce'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let { id = '' }: { id?: string } = $props()

  let boards: ItemSummary[] = $state([])
  let notebooks: Collection[] = $state([])
  let query = $state('')
  let text = $state('')
  let error = $state('')
  let loaded = $state(false)
  let listShown = $derived(showList(app.hiddenPanels.list, !!id, app.mobile) && !(app.mobile && id))
  let listWidth = $derived(app.columnWidths['boards.list'])
  let colors = $derived(collectionColors(notebooks))

  const setText = debounce((q: string) => (text = q.trim()), 200)
  $effect(() => setText(query))

  $effect(() => {
    void app.version
    const want = text
    ItemService.List({
      type: 'note',
      boards: 'only',
      text: want,
      tags: [],
      status: '',
      category: '',
      notebook: '',
      archived: '',
      pinned: false,
      pinned_first: false,
      sort: '',
      limit: 500,
    })
      .then((list) => {
        if (want !== text) return
        boards = list ?? []
        error = ''
        loaded = true
      })
      .catch((e) => (error = message(e)))
  })

  $effect(() => {
    void app.version
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  const notebookOf = (slug: string) => notebooks.find((n) => n.slug === slug)

  /** when is a card's date: the time today, else day and month (and the year when not this year's). */
  function when(iso: string): string {
    const d = new Date(iso)
    const now = new Date()
    if (d.toDateString() === now.toDateString()) return t('board.today_at', { time: timeOf(iso) })
    return d.toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: d.getFullYear() === now.getFullYear() ? undefined : 'numeric' })
  }
</script>

<div class="split" class:nolist={!listShown} class:open={!!id} style:--list-w={listWidth ? `${listWidth}px` : null}>
  {#if listShown}
    <nav aria-label={t('types.board')}>
      {#if !app.mobile}<Splitter column="boards.list" label={t('board.resize')} />{/if}
      <header class="listhead">
        <h1>{t('types.board')}</h1>
        <span class="total">{boards.length}</span>
        <span class="spacer"></span>
        <IconButton kind="primary" icon={Plus} label={t('nav.new', { type: t('type.board') })} onclick={() => newBoard()} />
      </header>
      <div class="searchbox">
        <Search size={15} />
        <input type="search" bind:value={query} placeholder={t('board.search')} aria-label={t('board.search')} />
      </div>
      {#if error}<p class="error">{error}</p>{/if}
      <ul class="gallery">
        {#each boards as b (b.id)}
          {@const nb = notebookOf(b.notebook)}
          <li>
            <a class="card" class:selected={b.id === id} href={href('boards', b.id)} aria-current={b.id === id ? 'page' : undefined}>
              <span class="thumb">
                <BoardThumb picture={b.picture} />
              </span>
              <span class="info">
                <strong>{b.title}</strong>
                <span class="meta">
                  {when(b.updated)}
                  {#if nb}
                    · <span class="dot" style:background={colors.get(nb.id)}></span>{nb.name}
                  {/if}
                </span>
                {#if text && b.excerpt}<span class="excerpt">{b.excerpt}</span>{/if}
              </span>
            </a>
          </li>
        {:else}
          {#if loaded}
            <li class="none">
              {#if text}
                <EmptyState title={t('board.none_found')} hint={t('board.none_found.hint')} />
              {:else}
                <EmptyState title={t('board.none')} hint={t('board.none.hint')} icon={Presentation} dashed />
              {/if}
            </li>
          {/if}
        {/each}
      </ul>
    </nav>
  {/if}
  <section class="pane">
    {#if id}
      {#if app.mobile}<a class="back" href={href('boards')}><ChevronLeft size={20} />{t('types.board')}</a>{/if}
      {#key id}<BoardCanvas {id} {notebooks} />{/key}
    {:else if !app.mobile}
      <div class="empty">
        <EmptyState title={t('board.select')} hint={t('board.select.hint')} icon={Presentation} />
      </div>
    {/if}
  </section>
</div>

<style>
  .split {
    display: grid;
    grid-template-columns: var(--list-w, 20rem) minmax(0, 1fr);
    height: 100%;
    min-height: 0;
  }
  .split.nolist {
    grid-template-columns: minmax(0, 1fr);
  }
  @media (min-width: 1600px) {
    .split {
      grid-template-columns: var(--list-w, 22rem) minmax(0, 1fr);
    }
    .split.nolist {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  :global(html.mobile) .split:not(.open) {
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .split:not(.open) .pane {
    display: none;
  }

  nav {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--pane);
  }
  .listhead {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 1.1rem 1rem 0.6rem;
  }
  .listhead h1 {
    margin: 0;
    font-size: var(--text-xl);
  }
  /* The phone: the same title size as the item lists (app.css .toolbar h1). */
  :global(html.mobile) .listhead h1 {
    font-size: 1.25rem;
  }
  .total {
    color: var(--fg-faint);
    font-variant-numeric: tabular-nums;
  }
  .listhead .spacer {
    flex: 1;
  }
  .searchbox {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin: 0 1rem 0.75rem;
    padding: 0 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
  }
  .searchbox input {
    flex: 1;
    min-width: 0;
    border: none;
    background: none;
    box-shadow: none;
    outline: none;
    padding: 0.45rem 0;
  }
  .searchbox:focus-within {
    border-color: var(--accent);
  }
  .error {
    margin: 0 1rem;
    color: var(--danger);
  }
  .gallery {
    flex: 1;
    overflow-y: auto;
    margin: 0;
    padding: 0 1rem 1rem;
    list-style: none;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }
  .card {
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
    color: inherit;
    text-decoration: none;
    overflow: hidden;
    transition: border-color 0.12s;
  }
  .card:hover {
    border-color: var(--border-strong);
  }
  .card.selected {
    border: 2px solid var(--accent);
    background: var(--accent-soft);
  }
  .thumb {
    display: flex;
    align-items: center;
    justify-content: center;
    height: 9.5rem;
    margin: 0.5rem 0.5rem 0;
    border-radius: var(--radius);
    background: #ffffff;
    color: var(--fg-faint);
    overflow: hidden;
  }
  /* Boards are drawn on paper; in the dark theme they show inverted, as on the canvas. */
  :global([data-theme='dark']) .thumb {
    background: #121212;
  }
  :global([data-theme='dark']) .thumb :global(img) {
    filter: invert(93%) hue-rotate(180deg);
  }
  .info {
    display: flex;
    flex-direction: column;
    gap: 0.15rem;
    padding: 0.6rem 0.8rem 0.7rem;
    min-width: 0;
  }
  .info strong {
    font-size: var(--text-md);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .dot {
    display: inline-block;
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
  }
  .excerpt {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    overflow: hidden;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
  }
  .none {
    padding-top: 1rem;
  }
  .pane {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
  }
  .empty {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
  }
  .back {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.5rem 0.6rem 0;
    color: var(--accent);
    text-decoration: none;
  }
</style>
