<script lang="ts">
  // Tasks: the list and the selected task's form beside it; on the phone,
  // one at a time, and a row swiped right is completed (or reopened).
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Markdown from '../components/Markdown.svelte'
  import { ItemService, TaskService, message, type Collection, type ItemSummary, type Task, type TaskDetail } from '../lib/api'
  import { href } from '../lib/route'
  import { swipeable } from '../lib/swipe'
  import { app, attempt, go, openDraft, withCollection } from '../lib/state.svelte'

  let { selected = '' }: { selected?: string } = $props()

  let tasks: Task[] = $state([])
  let projects: ItemSummary[] = $state([])
  let lists: Collection[] = $state([])
  /** The list quick add puts tasks in; "" = the default (asks when there is none). */
  let quickList = $state('')
  let detail: TaskDetail | null = $state(null)
  let error = $state('')
  let quick = $state('')

  let show = $derived(app.route.query.show ?? 'open')
  let project = $derived(app.route.query.project ?? '')

  // The form, filled from the selected task.
  let form = $state({ summary: '', date: '', time: '', priority: 0, project: '', body: '', list: '' })

  $effect(() => {
    void app.version
    TaskService.List({ show, project, lists: [], category: '' })
      .then((v) => ((tasks = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
    ItemService.List({ type: 'project', tags: [], status: '', category: '', notebook: '', archived: '', pinned: false, sort: 'title', limit: 500 }).then(
      (v) => (projects = v ?? []),
    )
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
          project: d.project ?? '',
          body: d.body,
          list: d.list,
        }
      })
      .catch((e) => app.notify(message(e), true))
  })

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
    const t = await attempt(
      withCollection(
        (list) => TaskService.Save({ id: '', list, summary, due: { date: '', time: '' }, priority: 0, project, body: '' }),
        quickList,
      ),
    )
    if (t) quick = ''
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
        project: form.project,
        body: form.body,
      }),
      'Saved',
    )
    if (d) detail = d
  }

  async function toggle(t: { id: string; done: boolean }) {
    if (t.done) await attempt(TaskService.Reopen(t.id))
    else if (await attempt(TaskService.Complete(t.id))) app.notify('A repeating task is completed as a whole')
  }

  async function remove() {
    if (!detail || !confirm(`Delete “${detail.summary}”?`)) return
    if ((await attempt(TaskService.Delete(detail.id), 'Deleted')) !== undefined) go(query('', ''))
  }

  const shows = [
    ['open', 'Open'],
    ['today', 'Due today'],
    ['overdue', 'Overdue'],
    ['all', 'All'],
  ]
</script>

<div class="split" class:with-detail={!!detail}>
  <section class="screen list-pane">
    <div class="toolbar">
      <h1>Tasks</h1>
      <span class="spacer"></span>
      <select value={project} onchange={(e) => go(query('project', e.currentTarget.value))} aria-label="Project">
        <option value="">All projects</option>
        {#each projects as p (p.id)}<option value={p.id}>{p.title}</option>{/each}
      </select>
    </div>
    <div class="row tabs">
      {#each shows as [v, label] (v)}
        <a href={query('show', v === 'open' ? '' : v)} class:active={show === v}>{label}</a>
      {/each}
    </div>
    <form class="quick" onsubmit={add}>
      <input bind:value={quick} placeholder="Add a task — Enter to save" aria-label="New task" />
      {#if lists.length > 1}
        <select bind:value={quickList} aria-label="List for new tasks">
          <option value="">{lists.find((l) => l.default)?.name ?? 'Ask'} (default)</option>
          {#each lists as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
        </select>
      {/if}
    </form>
    {#if error}<p class="error">{error}</p>{/if}
    <ul class="list">
      {#each tasks as t (t.id)}
        <li class="task" class:selected={t.id === selected}>
          <span class="behind" aria-hidden="true">{t.done ? 'Reopen' : 'Done'}</span>
          <div class="slide" use:swipeable={() => toggle(t)}>
            <input type="checkbox" checked={t.done} aria-label="Done: {t.summary}" onchange={() => toggle(t)} />
            <a href={href('task', t.id) + (app.route.query.show ? '?show=' + show : '')}>
              <span class:done={t.done}>{t.summary}</span>
              {#if t.priority}<span class="chip">P{t.priority}</span>{/if}
              {#if t.project_title}<span class="muted">· {t.project_title}</span>{/if}
              {#if t.due.date}<span class="due" class:overdue={t.overdue}>{t.due.date}{t.due.time ? ' ' + t.due.time : ''}</span>{/if}
            </a>
          </div>
        </li>
      {:else}
        <li class="empty">No tasks.</li>
      {/each}
    </ul>
  </section>
  {#if detail}
    <aside class="screen">
      {#if app.mobile}<a class="back" href={query('', '')}><ChevronLeft size={20} />Tasks</a>{/if}
      <form class="form" onsubmit={save}>
        <label>Summary <input bind:value={form.summary} required /></label>
        <div class="row">
          <label>Due <input type="date" bind:value={form.date} /></label>
          <label>Time <input type="time" bind:value={form.time} disabled={!form.date} /></label>
        </div>
        <div class="row">
          <label>
            Priority
            <select bind:value={form.priority}>
              <option value={0}>none</option>
              {#each [1, 2, 3, 4, 5, 6, 7, 8, 9] as p (p)}<option value={p}>{p}{p === 1 ? ' (highest)' : ''}</option>{/each}
            </select>
          </label>
          {#if lists.length > 1 || !lists.some((l) => l.slug === form.list)}
            <label>
              List
              <select bind:value={form.list}>
                {#if !lists.some((l) => l.slug === form.list)}<option value={form.list}>{form.list}</option>{/if}
                {#each lists as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
              </select>
            </label>
          {/if}
          <label>
            Project
            <select bind:value={form.project}>
              <option value="">none</option>
              {#each projects as p (p.id)}<option value={p.id}>{p.title}</option>{/each}
            </select>
          </label>
        </div>
        <label>Notes <textarea rows="6" bind:value={form.body}></textarea></label>
        <div class="row">
          <button class="primary" type="submit">Save</button>
          <button type="button" onclick={() => detail && toggle(detail)}>{detail.done ? 'Reopen' : 'Complete'}</button>
          <span class="spacer"></span>
          <button type="button" onclick={() => openDraft(TaskService.Edit(detail!.id))} title="Every property, as text">Edit as text</button>
          <button type="button" class="danger" onclick={remove}>Delete</button>
        </div>
      </form>
      <p class="muted small">
        {detail.status.toLowerCase()}{detail.repeats ? ' · repeats' : ''}{detail.completed ? ` · completed ${detail.completed}` : ''}
        · list {detail.list}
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
  .split {
    display: grid;
    grid-template-columns: 1fr;
    height: 100%;
  }
  .split.with-detail {
    grid-template-columns: 1fr minmax(20rem, 28rem);
  }

  /* Wide screens (1920×1080): a wider detail pane. */
  @media (min-width: 1600px) {
    .split.with-detail {
      grid-template-columns: 1fr minmax(28rem, 36rem);
    }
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
  :global(html.mobile) .toolbar select {
    max-width: 50%;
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
