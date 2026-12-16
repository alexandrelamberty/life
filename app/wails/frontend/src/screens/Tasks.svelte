<script lang="ts">
  // Tasks: on the desktop a board, one column per task list this device
  // shows (Settings → Tasks, decision 0043), a task dragged to another
  // column moves to that list; the selected task's form beside it. On the
  // phone, one list of those tasks and the form, one at a time, and a row
  // swiped right is completed (or reopened).
  import { t, tx } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Columns3 from '@lucide/svelte/icons/columns-3'
  import Plus from '@lucide/svelte/icons/plus'
  import Markdown from '../components/Markdown.svelte'
  import Splitter from '../components/Splitter.svelte'
  import { TaskService, message, type Collection, type Task, type TaskDetail } from '../lib/api'
  import { columns } from '../lib/board'
  import { dragged, kept, moveData, moveMessage, moveType, mods, none, readMove, select, selecting, type Selection } from '../lib/move'
  import SelectionBar from '../components/SelectionBar.svelte'
  import { href } from '../lib/route'
  import { swipeable } from '../lib/swipe'
  import { app, attempt, confirmDialog, go, openDraft, withCollection } from '../lib/state.svelte'

  let { selected = '' }: { selected?: string } = $props()

  let tasks: Task[] = $state([])
  let lists: Collection[] = $state([])
  /** The board's columns: the task lists shown on this device. */
  let shown: Collection[] = $state([])
  /** Quick add per column, by list slug. */
  let quickIn: Record<string, string> = $state({})
  /** The column a task is dragged over, and the task dragged. */
  let over = $state('')
  let dragging: string[] = $state([])
  /** The tasks selected on the board (Ctrl/Shift+click, decision 0079). */
  let sel: Selection = $state(none)
  /** The list quick add puts tasks in; "" = the default (asks when there is none). */
  let quickList = $state('')
  let detail: TaskDetail | null = $state(null)
  let aside: HTMLElement | undefined = $state()
  let error = $state('')
  let quick = $state('')

  let show = $derived(app.route.query.show ?? 'open')

  // The form, filled from the selected task.
  let form = $state({ summary: '', date: '', time: '', priority: 0, body: '', list: '' })

  $effect(() => {
    void app.version
    load(show)
    TaskService.Lists().then((v) => (lists = v ?? []))
  })

  $effect(() => {
    void app.version
    const id = selected
    if (!id) return void (detail = null)
    TaskService.Get(id)
      .then((d) => {
        if (id !== selected || !d) return
        detail = d
        form = {
          summary: d.summary,
          date: d.due.date,
          time: d.due.time,
          priority: d.priority,
          body: d.body,
          list: d.list,
        }
      })
      .catch((e) => app.notify(message(e), true))
  })

  /** load reads the shown lists, then their tasks. */
  async function load(show: string) {
    try {
      const cols = await TaskService.Columns()
      shown = cols?.columns ?? []
      const v = await TaskService.List({ show, lists: shown.map((c) => c.slug), category: '' })
      tasks = v ?? []
      error = ''
    } catch (e) {
      error = message(e)
    }
  }

  let board = $derived(columns(shown, tasks))

  function taskHref(task: Task): string {
    return href('task', task.id) + (app.route.query.show ? '?show=' + show : '')
  }

  async function addTo(e: SubmitEvent, list: Collection) {
    e.preventDefault()
    const summary = (quickIn[list.slug] ?? '').trim()
    if (!summary) return
    const task = await attempt(TaskService.Save({ id: '', list: list.slug, summary, due: { date: '', time: '' }, priority: 0, body: '' }))
    if (task) quickIn[list.slug] = ''
  }

  function dragStart(e: DragEvent, task: Task) {
    if (!e.dataTransfer) return
    dragging = dragged(sel, task.id)
    e.dataTransfer.setData(moveType('task'), moveData('task', dragging))
    e.dataTransfer.effectAllowed = 'move'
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
    dragging = []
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
    if (n === undefined) return load(show)
    app.notify(moveMessage(n, ids.length, list.name || list.slug))
    sel = none
  }

  // The board's order, for Shift+click ranges; tasks no longer shown leave
  // the selection.
  let order = $derived(board.flatMap((c) => c.tasks.map((task) => task.id)))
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

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape' && sel.ids.length && !e.defaultPrevented) sel = none
  }

  function dot(l: Collection): string {
    return l.color ? `background: ${l.color}` : ''
  }

  function query(key: string, value: string): string {
    const p = new URLSearchParams(app.route.query)
    if (value) p.set(key, value)
    else p.delete(key)
    const s = p.toString()
    return href('tasks') + (s ? '?' + s : '')
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const summary = quick.trim()
    if (!summary) return
    const task = await attempt(
      withCollection(
        (list) => TaskService.Save({ id: '', list, summary, due: { date: '', time: '' }, priority: 0, body: '' }),
        quickList,
      ),
    )
    if (task) quick = ''
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    if (!detail) return
    const d = await attempt(
      TaskService.Save({
        id: detail.id,
        list: form.list,
        summary: form.summary,
        due: { date: form.date, time: form.date ? form.time : '', zone: detail.due.zone },
        priority: Number(form.priority) || 0,
        body: form.body,
      }),
      t('item.saved'),
    )
    if (d) detail = d
  }

  async function toggle(task: { id: string; done: boolean }) {
    if (task.done) await attempt(TaskService.Reopen(task.id))
    else if (await attempt(TaskService.Complete(task.id))) app.notify(t('tasks.repeating_completed'))
  }

  async function remove() {
    if (!detail) return
    if (!(await confirmDialog({ title: t('item.delete.title', { title: detail.summary }), message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(TaskService.Delete(detail.id), t('item.deleted'))) !== undefined) go(query('', ''))
  }

  // i18n: tasks.show.*
  // i18n: tasks.status.*
  const shows = ['open', 'today', 'overdue', 'all']
</script>

<svelte:window onkeydown={onKey} />

<div class="split" class:with-detail={!!detail} style:--details-w={app.columnWidths['task.details'] ? `${app.columnWidths['task.details']}px` : null}>
  <section class="screen list-pane" class:board-pane={!app.mobile}>
    <div class="toolbar">
      <h1>{t('tasks.title')}</h1>
      <span class="spacer"></span>
      {#if !app.mobile && sel.ids.length}
        <SelectionBar count={sel.ids.length} collections={lists} onmove={(to) => moveTo(sel.ids, to)} onclear={() => (sel = none)} />
      {/if}
      {#if !app.mobile}
        <button class="with-icon" onclick={() => go(href('settings', 'tasks'))} title={t('tasks.columns.title')}><Columns3 size={16} />{t('tasks.columns')}</button>
      {/if}
    </div>
    <div class="row tabs">
      {#each shows as v (v)}
        <a href={query('show', v === 'open' ? '' : v)} class:active={show === v}>{tx(`tasks.show.${v}`)}</a>
      {/each}
    </div>
    {#if error}<p class="error">{error}</p>{/if}
    {#if !app.mobile}
      <div class="board">
        {#each board as col (col.list.id)}
          <section
            class="column"
            class:over={over === col.list.slug}
            aria-label={col.list.name}
            ondragover={(e) => dragOver(e, col.list)}
            ondragleave={(e) => dragLeave(e, col.list)}
            ondrop={(e) => drop(e, col.list)}
          >
            <header>
              <span class="dot" style={dot(col.list)}></span>
              <h2>{col.list.name}</h2>
              <span class="count">{col.tasks.length}</span>
            </header>
            <form class="quick" onsubmit={(e) => addTo(e, col.list)}>
              <input bind:value={quickIn[col.list.slug]} placeholder={t('tasks.add')} aria-label={t('tasks.new_in', { list: col.list.name })} />
            </form>
            <ul class="cards">
              {#each col.tasks as task (task.id)}
                <li
                  class="card"
                  class:selected={task.id === selected}
                  class:dragging={dragging.includes(task.id)}
                  class:picked={sel.ids.includes(task.id)}
                  draggable="true"
                  ondragstart={(e) => dragStart(e, task)}
                  ondragend={dragEnd}
                >
                  <input type="checkbox" checked={task.done} aria-label={t('tasks.done_label', { title: task.summary })} onchange={() => toggle(task)} />
                  <a href={taskHref(task)} draggable="false" onclick={(e) => cardClick(e, task)}>
                    <span class="summary" class:done={task.done}>{task.summary}</span>
                    <span class="meta">
                      {#if task.priority}<span class="chip">P{task.priority}</span>{/if}
                      {#if task.due.date}<span class="due" class:overdue={task.overdue}>{task.due.date}{task.due.time ? ' ' + task.due.time : ''}</span>{/if}
                    </span>
                  </a>
                </li>
              {:else}
                <li class="empty">{over === col.list.slug ? t('tasks.drop_here') : t('tasks.none')}</li>
              {/each}
            </ul>
          </section>
        {:else}
          <p class="muted">{t('tasks.no_lists')}</p>
        {/each}
      </div>
    {:else}
      <form class="quick" onsubmit={add}>
        <input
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
      <ul class="list">
        {#each tasks as task (task.id)}
          <li class="task" class:selected={task.id === selected}>
            <span class="behind" aria-hidden="true">{task.done ? t('tasks.reopen') : t('tasks.done')}</span>
            <div class="slide" use:swipeable={() => toggle(task)}>
              <input type="checkbox" checked={task.done} aria-label={t('tasks.done_label', { title: task.summary })} onchange={() => toggle(task)} />
              <a href={taskHref(task)}>
                <span class:done={task.done}>{task.summary}</span>
                {#if task.priority}<span class="chip">P{task.priority}</span>{/if}
                <!-- The task's list, when the phone's one list mixes several (decision 0064). -->
                {#if shown.length > 1}
                  {@const l = lists.find((x) => x.slug === task.list)}
                  {#if l}<span class="list-name"><span class="dot" style={dot(l)}></span>{l.name}</span>{/if}
                {/if}
                {#if task.due.date}<span class="due" class:overdue={task.overdue}>{task.due.date}{task.due.time ? ' ' + task.due.time : ''}</span>{/if}
              </a>
            </div>
          </li>
        {:else}
          <li class="empty">{t('tasks.none')}</li>
        {/each}
      </ul>
    {/if}
  </section>
  {#if detail}
    <!-- in the grid, not the form: the form scrolls -->
    {#if !app.mobile}<Splitter column="task.details" label={t('tasks.resize')} gridColumn="2" target={aside} />{/if}
    <aside class="screen" bind:this={aside}>
      {#if app.mobile}<a class="back" href={query('', '')}><ChevronLeft size={20} />{t('tasks.title')}</a>{/if}
      <form class="form" onsubmit={save}>
        <label>{t('tasks.summary')} <input bind:value={form.summary} required /></label>
        <div class="row">
          <label>{t('tasks.due')} <input type="date" bind:value={form.date} /></label>
          <label>{t('tasks.time')} <input type="time" bind:value={form.time} disabled={!form.date} /></label>
        </div>
        <div class="row">
          <label>
            {t('tasks.priority')}
            <select bind:value={form.priority}>
              <option value={0}>{t('tasks.priority.none')}</option>
              {#each [1, 2, 3, 4, 5, 6, 7, 8, 9] as p (p)}<option value={p}>{p === 1 ? t('tasks.priority.highest', { n: p }) : p}</option>{/each}
            </select>
          </label>
          {#if lists.length > 1 || !lists.some((l) => l.slug === form.list)}
            <label>
              {t('tasks.list')}
              <select bind:value={form.list}>
                {#if !lists.some((l) => l.slug === form.list)}<option value={form.list}>{form.list}</option>{/if}
                {#each lists as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
              </select>
            </label>
          {/if}
        </div>
        <label>{t('event.notes')} <textarea rows="6" bind:value={form.body}></textarea></label>
        <div class="row">
          <button class="primary" type="submit">{t('common.save')}</button>
          <button type="button" onclick={() => detail && toggle(detail)}>{detail.done ? t('tasks.reopen') : t('tasks.complete_button')}</button>
          <span class="spacer"></span>
          <button type="button" onclick={() => openDraft(TaskService.Edit(detail!.id))} title={t('event.edit_text.title')}>{t('event.edit_text')}</button>
          <button type="button" class="danger" onclick={remove}>{t('common.delete')}</button>
        </div>
      </form>
      <p class="muted small">
        {tx(`tasks.status.${detail.status.toLowerCase().replace('-', '_')}`, undefined, detail.status.toLowerCase())}{detail.repeats ? t('tasks.repeats') : ''}{detail.completed ? t('tasks.completed', { date: detail.completed }) : ''}
        {t('tasks.in_list', { list: detail.list })}
      </p>
      {#if detail.html.trim()}<Markdown html={detail.html} />{/if}
    </aside>
  {/if}
</div>

<style>
  form.quick {
    display: flex;
    align-items: stretch;
    gap: 0.5rem;
    margin: 0.75rem 0;
  }
  form.quick input {
    flex: 1;
    min-width: 0;
  }
  form.quick select {
    flex: none;
  }
  form.quick .add {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 0 0.7rem;
  }
  .split {
    display: grid;
    grid-template-columns: 1fr;
    height: 100%;
  }

  /* The board: columns side by side, each scrolling on its own; more than
     fit scroll sideways. */
  .board-pane {
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: hidden;
  }
  .board {
    flex: 1;
    min-height: 0;
    display: flex;
    gap: 0.75rem;
    margin-top: 0.75rem;
    overflow-x: auto;
    padding-bottom: 0.5rem;
  }
  .column {
    flex: 1 0 17rem;
    max-width: 26rem;
    display: flex;
    flex-direction: column;
    min-height: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-alt);
    transition: border-color 0.12s, background 0.12s;
  }
  .column.over {
    border-color: var(--accent);
    background: var(--bg-hover);
  }
  .column header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.6rem 0.75rem 0.4rem;
  }
  .column h2 {
    margin: 0;
    font-size: 1em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .count {
    margin-left: auto;
    color: var(--fg-muted);
    font-size: 0.85em;
    font-variant-numeric: tabular-nums;
  }
  .dot {
    flex: none;
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .column form.quick {
    margin: 0 0.6rem 0.5rem;
  }
  .cards {
    flex: 1;
    min-height: 3rem;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 0 0.6rem 0.6rem;
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
  }
  .card {
    display: flex;
    align-items: flex-start;
    gap: 0.4rem;
    padding: 0.45rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    cursor: grab;
  }
  .card:hover {
    border-color: var(--fg-muted);
  }
  .card.selected {
    border-color: var(--accent);
    background: var(--bg-hover);
  }
  .card.picked {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 14%, var(--bg));
  }
  .card.dragging {
    opacity: 0.45;
  }
  .card input {
    margin-top: 0.2rem;
  }
  .card a {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    color: inherit;
  }
  .card a:hover {
    text-decoration: none;
  }
  .card .summary {
    overflow-wrap: anywhere;
  }
  .card .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.85em;
  }
  .card .meta:empty {
    display: none;
  }
  .card .due {
    margin-left: 0;
  }
  .cards .empty {
    padding: 0.75rem 0.25rem;
    color: var(--fg-muted);
    font-size: 0.9em;
    text-align: center;
  }
  button.with-icon {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .split.with-detail {
    grid-template-columns: 1fr var(--details-w, minmax(20rem, 28rem));
  }

  /* Wide screens (1920×1080): a wider detail pane. */
  @media (min-width: 1600px) {
    .split.with-detail {
      grid-template-columns: 1fr var(--details-w, minmax(28rem, 36rem));
    }
  }
  .split {
    position: relative;
  }
  aside {
    border-left: 1px solid var(--border);
    background: var(--bg-alt);
  }
  .tabs a {
    padding: 0.2rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
  }
  .tabs a.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  .task {
    position: relative;
    overflow: hidden;
  }
  .slide {
    position: relative;
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding-left: 0.4rem;
    background: var(--bg);
  }
  .task.selected .slide {
    background: var(--bg-hover);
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
  .task a {
    flex: 1;
    display: flex;
    gap: 0.4rem;
    align-items: center;
    padding: 0.5rem 0.6rem;
    color: inherit;
  }
  .task a:hover {
    text-decoration: none;
  }
  .slide:hover {
    background: var(--bg-hover);
  }
  :global(html.mobile) .task a {
    padding: 0.75rem 0.6rem;
    flex-wrap: wrap; /* a long summary leaves the list's name and the date on a line below */
    row-gap: 0.15rem;
  }
  .list-name {
    display: inline-flex;
    align-items: center;
    gap: 0.3em;
    color: var(--fg-muted);
    font-size: 0.85em;
    white-space: nowrap;
  }
  .list-name .dot {
    width: 0.55rem;
    height: 0.55rem;
  }
  .due {
    margin-left: auto;
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }
  .overdue {
    color: var(--danger);
  }
  .done {
    text-decoration: line-through;
    color: var(--fg-muted);
  }
  .small {
    font-size: 0.85em;
  }
</style>
