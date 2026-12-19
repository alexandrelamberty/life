<script lang="ts">
  // The Shopping screen (decision 0124): the shopping lists of Settings →
  // Tasks side by side, a column each, reached from Today (its "to buy" and
  // its Shopping panel), not from the menu. In a column: type what to buy
  // and Enter adds it; ticking it off completes it, and it goes under
  // "Bought this week", where unticking reopens it. Drag an entry onto
  // another column to move it to that list. Each entry is a task of its own.
  import { locale, t } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Plus from '@lucide/svelte/icons/plus'
  import ShoppingCart from '@lucide/svelte/icons/shopping-cart'
  import EmptyState from '../components/ui/EmptyState.svelte'
  import { TaskService, message, type Collection, type Task } from '../lib/api'
  import { startOfWeek, type WeekStart } from '../lib/dates'
  import { holdDragImage } from '../lib/dragimage'
  import { moveData, moveMessage, moveType, readMove } from '../lib/move'
  import { href } from '../lib/route'
  import { shoppingColumns } from '../lib/shopping'
  import { app, attempt } from '../lib/state.svelte'

  let lists: Collection[] = $state([])
  let tasks: Task[] = $state([])
  let loaded = $state(false)
  let error = $state('')
  let entries: Record<string, string> = $state({})
  let unfolded: Record<string, boolean> = $state({})
  let naming = $state(false)
  let newName = $state('')
  // The drag: the column it is over, the entry dragged and its list.
  let over = $state('')
  let dragging = $state('')
  let dragFrom = $state('')

  $effect(() => {
    void app.version
    load()
  })

  async function load() {
    try {
      const ls = (await TaskService.ShoppingLists()) ?? []
      const ts = ls.length ? ((await TaskService.List({ show: 'all', lists: ls.map((l) => l.slug), category: '' })) ?? []) : []
      lists = ls
      tasks = ts
      error = ''
    } catch (e) {
      error = message(e)
    } finally {
      loaded = true
    }
  }

  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)
  let cols = $derived(shoppingColumns(lists, tasks, startOfWeek(new Date(), weekStart), locale()))
  let toBuy = $derived(cols.reduce((n, c) => n + c.open.length, 0))

  async function add(e: SubmitEvent, list: Collection) {
    e.preventDefault()
    const text = (entries[list.slug] ?? '').trim()
    if (!text) return
    entries[list.slug] = '' // at once, so the next one can be typed
    const saved = await attempt(TaskService.Save({ id: '', list: list.slug, summary: text, due: { date: '', time: '' }, priority: 0, body: '' }))
    if (!saved) entries[list.slug] = text
  }

  async function tick(task: Task, done: boolean) {
    tasks = tasks.map((x) => (x.id === task.id ? { ...x, done, completed: done ? new Date().toISOString() : '' } : x))
    try {
      if (done) await TaskService.Complete(task.id)
      else await TaskService.Reopen(task.id)
      app.changed()
    } catch (e) {
      app.notify(message(e), true)
      load()
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault()
    const name = newName.trim()
    if (!name) return
    const next = await attempt(TaskService.NewShoppingList(name), t('shopping.created', { name }))
    if (!next) return
    lists = next
    newName = ''
    naming = false
  }

  function dragStart(e: DragEvent, task: Task) {
    if (!e.dataTransfer) return
    holdDragImage(e)
    e.dataTransfer.setData(moveType('task'), moveData('task', [task.id]))
    e.dataTransfer.effectAllowed = 'move'
    // Faded after the picture is taken, so the picture is the entry as it was.
    requestAnimationFrame(() => {
      dragging = task.id
      dragFrom = task.list
    })
  }

  function dragOver(e: DragEvent, list: Collection) {
    if (!e.dataTransfer?.types.includes(moveType('task'))) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    over = list.slug
  }

  function dragLeave(e: DragEvent, list: Collection) {
    const to = e.relatedTarget as Node | null
    if (over === list.slug && !(to && (e.currentTarget as Node).contains(to))) over = ''
  }

  function dragEnd() {
    over = ''
    dragging = ''
    dragFrom = ''
  }

  async function drop(e: DragEvent, list: Collection) {
    e.preventDefault()
    const d = readMove(e.dataTransfer?.getData(moveType('task')) ?? '', 'task')
    dragEnd()
    const ids = (d?.ids ?? []).filter((id) => tasks.some((x) => x.id === id && x.list !== list.slug))
    if (!ids.length) return
    // Shown in its new column at once; the reload after the move confirms it.
    tasks = tasks.map((x) => (ids.includes(x.id) ? { ...x, list: list.slug } : x))
    const n = await attempt(TaskService.Move(ids, list.slug))
    if (n === undefined) return load()
    app.notify(moveMessage(n, ids.length, list.name || list.slug))
  }

  /** focus puts the cursor in the new list's name when "New list" opens it. */
  function focus(el: HTMLInputElement) {
    el.focus()
  }
</script>

<div class="screen shopping">
  <header class="head">
    <a class="back" href={href('today')} aria-label={t('nav.today')} title={t('nav.today')}><ChevronLeft size={20} /></a>
    <h1>{t('shopping.title')}</h1>
    {#if loaded && lists.length}<span class="count">{t('today.stat.to_buy', { n: toBuy })}</span>{/if}
    <span class="spacer"></span>
    {#if naming}
      <form class="new" onsubmit={create}>
        <input
          use:focus
          bind:value={newName}
          placeholder={t('shopping.new.name')}
          aria-label={t('shopping.new.label')}
          onkeydown={(e) => e.key === 'Escape' && ((naming = false), (newName = ''))}
        />
        <button class="primary" disabled={!newName.trim()}>{t('common.create')}</button>
        <button type="button" onclick={() => ((naming = false), (newName = ''))}>{t('common.cancel')}</button>
      </form>
    {:else}
      <button onclick={() => (naming = true)}><Plus size={16} />{t('shopping.new')}</button>
    {/if}
  </header>

  {#if error}<p class="error">{error}</p>{/if}

  {#if loaded && !lists.length && !error}
    <EmptyState icon={ShoppingCart} title={t('shopping.none')} hint={t('shopping.none_hint')}>
      <a href={href('settings', 'tasks')}>{t('shopping.settings')}</a>
    </EmptyState>
  {:else}
    <div class="board">
      {#each cols as col (col.list.id)}
        {@const list = col.list}
        <section
          class="column"
          class:over={over === list.slug && dragFrom !== list.slug}
          aria-label={list.name}
          ondragover={(e) => dragOver(e, list)}
          ondragleave={(e) => dragLeave(e, list)}
          ondrop={(e) => drop(e, list)}
        >
          <header>
            <span class="dot" style:background={list.color || null}></span>
            <h2>{list.name || list.slug}</h2>
            <span class="n">{col.open.length}</span>
          </header>
          <form class="add" onsubmit={(e) => add(e, list)}>
            <input bind:value={entries[list.slug]} placeholder={t('shopping.add.short')} aria-label={t('shopping.add', { list: list.name || list.slug })} />
          </form>
          <ul class="entries">
            {#each col.open as task (task.id)}
              <li class="entry" class:dragging={dragging === task.id} draggable="true" ondragstart={(e) => dragStart(e, task)} ondragend={dragEnd}>
                <input type="checkbox" checked={false} aria-label={t('shopping.bought', { item: task.summary })} onchange={() => tick(task, true)} />
                <span class="summary">{task.summary}</span>
              </li>
            {/each}
            {#if over === list.slug && dragFrom !== list.slug}
              <li class="placeholder">{t('tasks.drop_here')}</li>
            {:else if !col.open.length}
              <li class="empty">{t('shopping.empty')}</li>
            {/if}
            {#if col.bought.length}
              <li class="fold">
                <button type="button" class="fold-head" aria-expanded={!!unfolded[list.slug]} onclick={() => (unfolded[list.slug] = !unfolded[list.slug])}>
                  <span class="chev" class:open={unfolded[list.slug]}><ChevronRight size={14} /></span>
                  {t('shopping.bought_week', { n: col.bought.length })}
                </button>
              </li>
              {#if unfolded[list.slug]}
                {#each col.bought as task (task.id)}
                  <li class="entry done">
                    <input type="checkbox" checked aria-label={t('shopping.bought', { item: task.summary })} onchange={() => tick(task, false)} />
                    <span class="summary">{task.summary}</span>
                  </li>
                {/each}
              {/if}
            {/if}
          </ul>
        </section>
      {/each}
    </div>
  {/if}
</div>

<style>
  .shopping {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }
  .head {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.5rem 0.75rem;
  }
  .head h1 {
    margin: 0;
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .count {
    color: var(--fg-muted);
  }
  .spacer {
    flex: 1;
  }
  .head > button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  form.new {
    display: flex;
    gap: 0.4rem;
  }
  form.new input {
    width: 16rem;
  }
  .error {
    color: var(--danger);
  }
  .board {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 0.9rem;
    margin-top: 0.9rem;
    overflow-x: auto;
    padding-bottom: 0.5rem;
  }
  .column {
    flex: 1 0 17rem;
    max-width: 24rem;
    display: flex;
    flex-direction: column;
    min-height: 0;
    border-radius: var(--radius-lg);
    background: var(--bg-alt);
    transition: background 0.12s;
  }
  .column.over {
    background: color-mix(in srgb, var(--accent) 6%, var(--bg-alt));
  }
  .column header {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.65rem 0.85rem 0.5rem;
  }
  .column h2 {
    margin: 0;
    font-size: var(--text-md, 1rem);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .column .n {
    color: var(--fg-muted);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
  }
  .dot {
    flex: none;
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  form.add {
    padding: 0 0.6rem 0.5rem;
  }
  form.add input {
    width: 100%;
  }
  .entries {
    flex: 1;
    min-height: 3rem;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0 0.6rem 0.75rem;
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .entry {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.5rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--bg);
    cursor: grab;
  }
  .entry.dragging {
    opacity: 0.4;
  }
  .entry.done {
    cursor: default;
    color: var(--fg-muted);
  }
  .entry.done .summary {
    text-decoration: line-through;
  }
  .entry input {
    flex: none;
    margin: 0;
  }
  .summary {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .placeholder {
    padding: 0.8rem;
    border: 1.5px dashed var(--accent);
    border-radius: var(--radius-lg);
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
    text-align: center;
  }
  .entries .empty {
    padding: 0.75rem 0.25rem;
    color: var(--fg-muted);
    font-size: var(--text-sm);
    text-align: center;
  }
  .fold-head {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    padding: 0.3rem 0.15rem;
    border: none;
    background: none;
    color: var(--fg-muted);
    font-weight: 400;
    font-size: var(--text-sm);
  }
  .fold-head:hover:not(:disabled) {
    background: none;
    color: var(--fg);
  }
  .chev {
    display: inline-flex;
    transition: transform 0.12s;
  }
  .chev.open {
    transform: rotate(90deg);
  }
  :global(html.mobile) .column {
    flex-basis: 85vw;
  }
  @media (prefers-reduced-motion: reduce) {
    .chev,
    .column {
      transition: none;
    }
  }
</style>
