<script lang="ts">
  // Tasks (decision 0100): tabs with counts (Open, Due today, Overdue,
  // Upcoming, No date, Done), a filter field, priority and tag. On the
  // desktop a board, one column per task list this device shows (Settings
  // → Tasks, decision 0043): a card dragged to another column moves to that
  // list, a placeholder shows where it lands; finished tasks fold into "N
  // done this week". Or the same tasks as a list. The selected task opens
  // in a drawer beside it. Subtasks show on their parent only. On the
  // phone, the list and the task, one at a time; a row swiped right is
  // completed (or reopened).
  import { holdDragImage } from '../lib/dragimage'
  import { t, tx } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Columns3 from '@lucide/svelte/icons/columns-3'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import List from '@lucide/svelte/icons/list'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import ContextMenu, { type MenuEntry } from '../components/ContextMenu.svelte'
  import IconButton from '../components/IconButton.svelte'
  import SelectionBar from '../components/SelectionBar.svelte'
  import Splitter from '../components/Splitter.svelte'
  import TaskCard from '../components/tasks/TaskCard.svelte'
  import TaskDrawer from '../components/tasks/TaskDrawer.svelte'
  import ChipSelect from '../components/ui/ChipSelect.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import Tabs from '../components/ui/Tabs.svelte'
  import { TaskService, message, type Collection, type Task, type TaskDetail } from '../lib/api'
  import { columns } from '../lib/board'
  import { isoDate, startOfWeek, type WeekStart } from '../lib/dates'
  import { dragged, kept, moveData, moveMessage, moveType, mods, none, readMove, select, selecting, type Selection } from '../lib/move'
  import { href } from '../lib/route'
  import { swipeable } from '../lib/swipe'
  import { app, attempt, confirmDialog, go, openDraft, withCollection } from '../lib/state.svelte'
  import { asBoardView, asView, doneSince, inView, matches, tagsOf, taskViews, viewCounts, viewKey, type BoardView, type TaskView } from '../lib/tasks'

  let { selected = '' }: { selected?: string } = $props()

  /** Every task of the shown lists, done or not, without subtasks (they are counted on their parent). */
  let tasks: Task[] = $state([])
  let lists: Collection[] = $state([])
  /** The board's columns: the task lists shown on this device. */
  let shown: Collection[] = $state([])
  /** The column whose quick add is open, and what it holds. */
  let adding = $state('')
  let quickIn = $state('')
  /** The column a task is dragged over, and the tasks dragged. */
  let over = $state('')
  let dragging: string[] = $state([])
  let dragRun = 0 // counts drags, so a late frame of an ended one does nothing
  let dragFrom = $state('')
  /** The tasks selected on the board (Ctrl/Shift+click, decision 0079). */
  let sel: Selection = $state(none)
  /** The list quick add puts tasks in in the list view; "" = the default (asks when there is none). */
  let quickList = $state('')
  let detail: TaskDetail | null = $state(null)
  let aside: HTMLElement | undefined = $state()
  let error = $state('')
  let quick = $state('')
  let quickField: HTMLInputElement | undefined = $state()
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  /** Columns whose "done this week" fold is open. */
  let unfolded: Record<string, boolean> = $state({})

  // Filters of the tab: words of the summary, a priority, a tag.
  let text = $state('')
  let priority = $state('')
  let tag = $state('')

  let view = $derived(asView(app.route.query.show))
  let boardView: BoardView = $state(asBoardView(localStorage.getItem(viewKey)))
  let board = $derived(!app.mobile && boardView === 'board')
  let now = $derived.by(() => {
    void app.version
    return new Date()
  })
  let today = $derived(isoDate(now))
  let weekStart = $derived((app.settings?.week_start || 'monday') as WeekStart)

  $effect(() => {
    void app.version
    load()
    TaskService.Lists().then((v) => (lists = v ?? []))
  })

  $effect(() => {
    void app.version
    const id = selected
    if (!id) return void (detail = null)
    TaskService.Get(id)
      .then((d) => {
        if (id === selected && d) detail = d
      })
      .catch((e) => app.notify(message(e), true))
  })

  /** load reads the shown lists, then all their tasks: the tabs filter them here. */
  async function load() {
    try {
      const cols = await TaskService.Columns()
      shown = cols?.columns ?? []
      tasks = (await TaskService.List({ show: 'all', lists: shown.map((c) => c.slug), category: '', top_level: true })) ?? []
      error = ''
    } catch (e) {
      error = message(e)
    }
  }

  let counts = $derived(viewCounts(tasks, today))
  let filters = $derived({ text, priority: Number(priority) || 0, tag })
  let visible = $derived(tasks.filter((x) => inView(x, view, today) && matches(x, filters)))
  let cols = $derived(columns(shown, visible))
  // Wide screens: the header and tabs take the full width; the content is
  // centred (like Journal): the board as wide as its columns (24rem each,
  // 0.9rem apart), the list 58rem.
  let contentMax = $derived(board ? `calc(${cols.length} * 24rem + ${Math.max(cols.length - 1, 0)} * 0.9rem)` : '58rem')
  // Finished this week, per column: the fold under the Open tab.
  let weekFrom = $derived(startOfWeek(now, weekStart))
  let doneCols = $derived(view === 'open' ? columns(shown, doneSince(tasks, weekFrom).filter((x) => matches(x, filters))) : [])
  let tags = $derived(tagsOf(tasks))

  // i18n: tasks.view.*
  let tabs = $derived(taskViews.map((v) => ({ id: v, label: tx(`tasks.view.${v}`), count: counts[v], danger: v === 'overdue' && counts[v] > 0 })))

  function setBoardView(v: string) {
    boardView = asBoardView(v)
    localStorage.setItem(viewKey, boardView)
  }

  function taskHref(task: { id: string }): string {
    return href('task', task.id) + (app.route.query.show ? '?show=' + view : '')
  }

  function query(key: string, value: string): string {
    const p = new URLSearchParams(app.route.query)
    if (value) p.set(key, value)
    else p.delete(key)
    const s = p.toString()
    return href('tasks') + (s ? '?' + s : '')
  }

  function pickView(v: string) {
    location.replace(query('show', v === 'open' ? '' : v))
  }

  /** openAdd opens a column's quick add, at its top. */
  function openAdd(slug: string) {
    adding = slug
    quickIn = ''
    queueMicrotask(() => document.getElementById(`add-${slug}`)?.focus())
  }

  async function addTo(e: SubmitEvent, list: Collection) {
    e.preventDefault()
    const summary = quickIn.trim()
    if (!summary) return void (adding = '')
    // A task added under Due today is due today; elsewhere it has no date.
    const due = { date: view === 'today' ? today : '', time: '' }
    const task = await attempt(TaskService.Save({ id: '', list: list.slug, summary, due, priority: 0, body: '' }))
    if (task) quickIn = ''
  }

  function newTask() {
    if (!board) return quickField?.focus()
    const first = shown.find((l) => l.default) ?? shown[0]
    if (first) openAdd(first.slug)
  }

  function dragStart(e: DragEvent, task: Task) {
    if (!e.dataTransfer) return
    const ids = dragged(sel, task.id)
    holdDragImage(e)
    e.dataTransfer.setData(moveType('task'), moveData('task', ids))
    e.dataTransfer.effectAllowed = 'move'
    // Faded after the picture is taken, so the picture is the card as it was;
    // not if the drag has already ended.
    const live = ++dragRun
    requestAnimationFrame(() => {
      if (live !== dragRun) return
      dragging = ids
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
    dragRun++
    over = ''
    dragging = []
    dragFrom = ''
  }

  async function drop(e: DragEvent, list: Collection) {
    e.preventDefault()
    const d = readMove(e.dataTransfer?.getData(moveType('task')) ?? '', 'task')
    dragEnd()
    if (!d) return
    const ids = d.ids.filter((id) => tasks.find((task) => task.id === id)?.list !== list.slug)
    if (ids.length) await moveTo(ids, list)
  }

  /** moveTo moves tasks to a list: shown there at once, the reload after
   *  the move confirms it. */
  async function moveTo(ids: string[], list: Collection) {
    tasks = tasks.map((task) => (ids.includes(task.id) ? { ...task, list: list.slug } : task))
    const n = await attempt(TaskService.Move(ids, list.slug))
    if (n === undefined) return load()
    app.notify(moveMessage(n, ids.length, list.name || list.slug))
    sel = none
  }

  // The board's order, for Shift+click ranges; tasks no longer shown leave
  // the selection.
  let order = $derived(cols.flatMap((c) => c.tasks.map((task) => task.id)))
  $effect(() => {
    const k = kept(sel, order)
    if (k !== sel) sel = k
  })

  function cardClick(e: MouseEvent, task: Task) {
    const m = mods(e)
    if (!selecting(m)) return void (sel = none)
    e.preventDefault()
    sel = select(sel, task.id, order, m)
  }

  const typing = (el: EventTarget | null) => el instanceof HTMLElement && (el.closest('input, textarea, select, [contenteditable]') !== null || el.tagName === 'BUTTON')

  /** Space marks the selected task done, Enter opens it in full; Escape clears the selection. */
  function onKey(e: KeyboardEvent) {
    if (e.defaultPrevented) return
    if (e.key === 'Escape' && sel.ids.length) return void (sel = none)
    if (!detail || typing(e.target) || e.ctrlKey || e.metaKey || e.altKey || document.querySelector('dialog[open], [role=dialog]')) return
    if (e.key === ' ') {
      e.preventDefault()
      toggle(detail)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      openDraft(TaskService.Edit(detail.id))
    }
  }

  async function toggle(task: { id: string; done: boolean }) {
    if (task.done) await attempt(TaskService.Reopen(task.id))
    else if (await attempt(TaskService.Complete(task.id))) app.notify(t('tasks.repeating_completed'))
  }

  async function remove() {
    if (!detail) return
    const n = detail.subtasks?.length ?? 0
    const ok = await confirmDialog({
      title: t('item.delete.title', { title: detail.summary }),
      message: n ? t('tasks.delete.with_subtasks', { n }) : t('item.delete.message'),
      confirm: t('common.delete'),
      danger: true,
    })
    if (!ok) return
    if ((await attempt(TaskService.Delete(detail.id), t('item.deleted'))) !== undefined) go(query('', ''))
  }

  function columnMenu(e: MouseEvent, list: Collection) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    menu = {
      x: r.left,
      y: r.bottom + 4,
      entries: [
        { label: t('tasks.new_in', { list: list.name }), action: () => openAdd(list.slug) },
        null,
        { label: t('tasks.column.hide'), action: () => attempt(TaskService.SetColumns(shown.filter((c) => c.id !== list.id).map((c) => c.id))), disabled: shown.length < 2 },
        { label: t('tasks.columns.title'), action: () => go(href('settings', 'tasks')) },
      ],
    }
  }

  const listOf = (slug: string) => lists.find((x) => x.slug === slug)
</script>

<svelte:window onkeydown={onKey} />

{#snippet card(task: Task, inBoard: boolean)}
  <TaskCard
    {task}
    {today}
    href={taskHref(task)}
    selected={task.id === selected}
    picked={sel.ids.includes(task.id)}
    dragging={dragging.includes(task.id)}
    draggable={inBoard}
    row={!inBoard}
    list={!inBoard && shown.length > 1 ? listOf(task.list) : undefined}
    ontoggle={() => toggle(task)}
    onclick={inBoard ? (e) => cardClick(e, task) : undefined}
    ondragstart={inBoard ? (e) => dragStart(e, task) : undefined}
    ondragend={inBoard ? dragEnd : undefined}
  />
{/snippet}

<div class="split" class:with-detail={!!detail} style:--details-w={app.columnWidths['task.details'] ? `${app.columnWidths['task.details']}px` : null}>
  <section class="screen list-pane" class:board-pane={!app.mobile} style:--content-max={app.mobile ? null : contentMax}>
    <header class="head">
      <h1>{t('tasks.title')}</h1>
      <span class="count">{t('tasks.open_count', { n: counts.open })}</span>
      <span class="spacer"></span>
      {#if !app.mobile && sel.ids.length}
        <SelectionBar count={sel.ids.length} collections={lists} onmove={(to) => moveTo(sel.ids, to)} onclear={() => (sel = none)} />
      {/if}
      {#if !app.mobile}
        <Segmented
          label={t('tasks.layout')}
          value={boardView}
          options={[
            { id: 'board', label: t('tasks.layout.board'), icon: Columns3, iconOnly: true },
            { id: 'list', label: t('tasks.layout.list'), icon: List, iconOnly: true },
          ]}
          onchange={setBoardView}
        />
        <button class="primary with-icon" onclick={newTask}><Plus size={16} />{t('tasks.new')}</button>
      {/if}
    </header>
    <div class="bar">
      <div class="tabs"><Tabs {tabs} value={view} label={t('tasks.views')} variant="pill" onchange={pickView} /></div>
      <span class="spacer"></span>
      <label class="filter">
        <Search size={14} />
        <input bind:value={text} placeholder={t('tasks.filter')} aria-label={t('tasks.filter')} type="search" />
      </label>
      <ChipSelect
        label={t('tasks.priority')}
        value={priority}
        options={[1, 2, 3, 4, 5].map((p) => ({ value: String(p), label: `P${p}` }))}
        onpick={(v) => (priority = v)}
      />
      {#if tags.length}
        <ChipSelect label={t('props.tags')} value={tag} options={tags.map((x) => ({ value: x, label: `#${x}` }))} onpick={(v) => (tag = v)} />
      {/if}
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    {#if board}
      <div class="board">
        {#each cols as col, i (col.list.id)}
          {@const done = doneCols[i]?.tasks ?? []}
          <section
            class="column"
            class:over={over === col.list.slug && dragFrom !== col.list.slug}
            aria-label={col.list.name}
            ondragover={(e) => dragOver(e, col.list)}
            ondragleave={(e) => dragLeave(e, col.list)}
            ondrop={(e) => drop(e, col.list)}
          >
            <header>
              <span class="dot" style:background={col.list.color || null}></span>
              <h2>{col.list.name}</h2>
              <span class="n">{col.tasks.length}</span>
              <span class="spacer"></span>
              <IconButton flat size={15} icon={Plus} label={t('tasks.new_in', { list: col.list.name })} onclick={() => openAdd(col.list.slug)} />
              <button type="button" class="more" aria-label={t('tasks.column.more', { list: col.list.name })} title={t('tasks.column.more', { list: col.list.name })} onclick={(e) => columnMenu(e, col.list)}><Ellipsis size={15} /></button>
            </header>
            <ul class="cards">
              {#if adding === col.list.slug}
                <li class="adding">
                  <form onsubmit={(e) => addTo(e, col.list)}>
                    <input
                      id="add-{col.list.slug}"
                      bind:value={quickIn}
                      placeholder={t('tasks.add_enter')}
                      aria-label={t('tasks.new_in', { list: col.list.name })}
                      onkeydown={(e) => e.key === 'Escape' && (e.preventDefault(), (adding = ''))}
                      onblur={() => !quickIn.trim() && (adding = '')}
                    />
                  </form>
                </li>
              {/if}
              {#each col.tasks as task (task.id)}{@render card(task, true)}{/each}
              {#if over === col.list.slug && dragFrom !== col.list.slug}
                <li class="placeholder">{t('tasks.drop_here')}</li>
              {:else if !col.tasks.length && adding !== col.list.slug}
                <li class="empty">{t('tasks.none')}</li>
              {/if}
              {#if done.length}
                <li class="fold">
                  <button type="button" class="fold-head" aria-expanded={!!unfolded[col.list.slug]} onclick={() => (unfolded[col.list.slug] = !unfolded[col.list.slug])}>
                    <span class="chev" class:open={unfolded[col.list.slug]}><ChevronRight size={14} /></span>
                    {t('tasks.done_this_week', { n: done.length })}
                  </button>
                </li>
                {#if unfolded[col.list.slug]}
                  {#each done as task (task.id)}{@render card(task, true)}{/each}
                {/if}
              {/if}
            </ul>
          </section>
        {:else}
          <p class="muted">{t('tasks.no_lists')}</p>
        {/each}
      </div>
    {:else}
      <div class="list-body">
      <form class="quick" onsubmit={async (e) => {
        e.preventDefault()
        const summary = quick.trim()
        if (!summary) return
        const due = { date: view === 'today' ? today : '', time: '' }
        const task = await attempt(withCollection((list) => TaskService.Save({ id: '', list, summary, due, priority: 0, body: '' }), quickList))
        if (task) quick = ''
      }}>
        <input
          bind:this={quickField}
          bind:value={quick}
          placeholder={app.mobile ? t('tasks.add') : t('tasks.add_enter')}
          aria-label={t('tasks.new')}
          enterkeyhint="send"
        />
        {#if shown.length > 1}
          <select bind:value={quickList} aria-label={t('tasks.list_for_new')}>
            <option value="">{t('event.default', { name: lists.find((l) => l.default)?.name ?? t('tasks.ask') })}</option>
            {#each shown as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
          </select>
        {/if}
        <!-- The phone's keyboard may keep Enter for a word suggestion: a button always adds. -->
        {#if app.mobile}<button type="submit" class="primary add" aria-label={t('tasks.add_the')} disabled={!quick.trim()}><Plus size={18} /></button>{/if}
      </form>
      <ul class="rows">
        {#each visible as task (task.id)}
          {#if app.mobile}
            <li class="swipe">
              <span class="behind" aria-hidden="true">{task.done ? t('tasks.reopen') : t('tasks.done')}</span>
              <div class="slide" use:swipeable={() => toggle(task)}>
                <ul class="one">{@render card(task, false)}</ul>
              </div>
            </li>
          {:else}
            {@render card(task, false)}
          {/if}
        {:else}
          <li class="empty">{t('tasks.none')}</li>
        {/each}
      </ul>
      </div>
    {/if}
  </section>
  {#if detail}
    <!-- in the grid, not the drawer: the drawer scrolls -->
    {#if !app.mobile}<Splitter column="task.details" label={t('tasks.resize')} gridColumn="2" target={aside} />{/if}
    <aside class="screen" bind:this={aside} aria-label={detail.summary}>
      {#if app.mobile}<a class="back" href={query('', '')}><ChevronLeft size={20} />{t('tasks.title')}</a>{/if}
      <TaskDrawer
        {detail}
        {lists}
        {today}
        onchange={(d) => (detail = d)}
        ontoggle={toggle}
        onremove={remove}
        onclose={app.mobile ? undefined : () => go(query('', ''))}
      />
    </aside>
  {/if}
</div>
{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .split {
    position: relative;
    display: grid;
    grid-template-columns: 1fr;
    height: 100%;
  }
  .split.with-detail {
    grid-template-columns: 1fr var(--details-w, minmax(22rem, 28rem));
  }
  /* Wide screens (1920×1080): a wider drawer. */
  @media (min-width: 1600px) {
    .split.with-detail {
      grid-template-columns: 1fr var(--details-w, minmax(28rem, 32rem));
    }
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }
  .head h1 {
    margin: 0;
  }
  .head .count {
    color: var(--fg-muted);
  }
  button.with-icon {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-top: 0.9rem;
  }
  .tabs {
    min-width: 0;
    overflow-x: auto;
  }
  .filter {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0 0.6rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    color: var(--fg-muted);
  }
  .filter input {
    width: 11rem;
    padding: 0.3rem 0;
    border: none;
    background: transparent;
  }
  .filter input:focus {
    outline: none;
  }
  .filter:focus-within {
    border-color: var(--accent);
  }

  /* The board: columns side by side, each scrolling on its own; more than
     fit scroll sideways. */
  .board-pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: hidden;
  }
  .board-pane .board,
  .board-pane .list-body {
    width: 100%;
    max-width: var(--content-max, none);
    margin-inline: auto;
  }
  .board-pane .list-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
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
    padding: 0.65rem 0.6rem 0.5rem 0.85rem;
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
  .more {
    display: inline-flex;
    padding: 0.3rem;
    border: none;
    background: none;
    color: var(--fg-muted);
  }
  .more:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .dot {
    flex: none;
    width: 0.6rem;
    height: 0.6rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .cards {
    flex: 1;
    min-height: 3rem;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0 0.6rem 0.75rem;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  .adding input {
    width: 100%;
    padding: 0.55rem 0.7rem;
    border: 1.5px solid var(--accent);
    border-radius: var(--radius-lg);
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
  .cards .empty {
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

  /* The list view. */
  form.quick {
    display: flex;
    align-items: stretch;
    gap: 0.5rem;
    margin: 0.9rem 0 0.5rem;
  }
  form.quick input {
    flex: 1;
    min-width: 0;
  }
  form.quick select {
    flex: none;
    width: auto;
  }
  form.quick .add {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 0.7rem;
  }
  .rows,
  .one {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .rows > .empty {
    padding: 1rem 0.5rem;
    color: var(--fg-muted);
  }
  .swipe {
    position: relative;
    overflow: hidden;
  }
  .slide {
    position: relative;
    background: var(--bg);
  }
  .behind {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    padding-left: 1rem;
    background: var(--accent);
    color: var(--accent-fg);
    font-weight: 600;
  }
  aside {
    border-left: 1px solid var(--border);
    background: var(--bg-alt);
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    margin-bottom: 0.5rem;
  }
  :global(html.mobile) .split.with-detail {
    grid-template-columns: 1fr;
  }
  :global(html.mobile) .split.with-detail > .list-pane {
    display: none;
  }
  :global(html.mobile) aside {
    border-left: none;
  }
  :global(html.mobile) .bar .filter input {
    width: 100%;
  }
  :global(html.mobile) .bar .filter {
    flex: 1;
  }
  @media (prefers-reduced-motion: reduce) {
    .chev,
    .column {
      transition: none;
    }
  }
</style>
