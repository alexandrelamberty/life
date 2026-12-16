<script lang="ts">
  import { locale, t, typeName, upperFirst } from '../lib/i18n.svelte'
  import {
    CalendarService,
    ItemService,
    JournalService,
    TaskService,
    type ItemSummary,
    type Journal,
    type Occurrence,
    type Pending,
    type Task,
  } from '../lib/api'
  import ShoppingList from '../components/ShoppingList.svelte'
  import { addDays, isoDate, timeOf } from '../lib/dates'
  import { href, itemHref } from '../lib/route'
  import { app, attempt, draftHref, go, openDraft, withCollection } from '../lib/state.svelte'

  let agenda: Occurrence[] = $state([])
  let tasks: Task[] = $state([])
  let journal: Journal | null = $state(null)
  let pinned: ItemSummary[] = $state([])
  let drafts: Pending[] = $state([])
  let memo = $state('')

  let today = $derived.by(() => {
    void app.version
    return new Date()
  })
  let day = $derived(isoDate(today))

  $effect(() => {
    void app.version
    const d = day
    CalendarService.Agenda(d, isoDate(addDays(today, 1)), []).then((v) => (agenda = v ?? []))
    TaskService.List({ show: 'today', lists: [], category: '' }).then((v) => (tasks = v ?? []))
    JournalService.ForDate(d).then((v) => (journal = v))
    ItemService.List({ type: '', boards: '', tags: [], status: '', category: '', notebook: '', archived: '', pinned: true, pinned_first: false, sort: '', limit: 20 }).then(
      (v) => (pinned = v ?? []),
    )
    ItemService.Drafts().then((v) => (drafts = v ?? []))
  })

  async function capture(e: SubmitEvent) {
    e.preventDefault()
    const text = memo.trim()
    if (!text) return
    if (await attempt(ItemService.Create({ type: 'memo', title: text, body: '', notebook: '', tags: [] }), t('today.memo_saved'))) memo = ''
  }

  async function complete(task: Task) {
    const repeats = await attempt(TaskService.Complete(task.id))
    if (repeats) app.notify(t('tasks.repeating_completed'))
  }

  function draftLabel(p: Pending): string {
    return p.title || (p.new ? t('today.draft.new', { type: typeName(p.kind || p.type || '') }) : p.id)
  }
</script>

<div class="screen">
  <h1>{upperFirst(today.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }))}</h1>

  <form class="capture" onsubmit={capture}>
    <input bind:value={memo} placeholder={t('today.quick_memo')} aria-label={t('today.quick_memo.label')} />
  </form>

  {#if drafts.length}
    <section>
      <h2>{t('today.edits')}</h2>
      <ul class="list">
        {#each drafts as p (p.id)}
          <li>
            {#if p.in_use}
              <span class="entry muted">{t('today.draft.in_use', { name: draftLabel(p), program: p.in_use.program, pid: String(p.in_use.pid) })}</span>
            {:else}
              <a href={draftHref(p)}>{draftLabel(p)} <span class="muted">· {p.changed ? t('today.draft.unsaved') : t('today.draft.unchanged')}</span></a>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <div class="grid">
    <section>
      <div class="toolbar"><h2>{t('today.agenda')}</h2><span class="spacer"></span><a href={href('calendar', 'day', day)}>{t('today.day_view')}</a></div>
      <ul class="list">
        {#each agenda as o (o.id + o.start)}
          <li>
            <a href={href('event', o.id)}>
              <span class="time">{o.all_day ? t('common.all_day') : `${timeOf(o.start)}–${timeOf(o.end)}`}</span>
              {o.summary}
              {#if o.location}<span class="muted">· {o.location}</span>{/if}
            </a>
          </li>
        {:else}
          <li class="muted pad">{t('today.nothing_planned')}</li>
        {/each}
      </ul>
    </section>

    <section>
      <div class="toolbar"><h2>{t('nav.tasks')}</h2><span class="spacer"></span><a href={href('tasks')}>{t('today.all_tasks')}</a></div>
      <ul class="list">
        {#each tasks as task (task.id)}
          <li class="task">
            <input type="checkbox" aria-label={t('tasks.complete', { task: task.summary })} onchange={() => complete(task)} />
            <a href={href('task', task.id)} class:overdue={task.overdue}>
              {task.summary}
              {#if task.due.date}<span class="muted">· {task.due.date}{task.due.time ? ' ' + task.due.time : ''}</span>{/if}
            </a>
          </li>
        {:else}
          <li class="muted pad">{t('today.nothing_due')}</li>
        {/each}
      </ul>
    </section>

    <ShoppingList />

    <section>
      <h2>{t('nav.journal')}</h2>
      {#if journal}
        <a href={href('journal', day)}>{journal.summary || 'Today’s entry'}</a>
      {:else}
        <button onclick={() => openDraft(withCollection((j) => JournalService.New(day, j)))}>{t('today.write_entry')}</button>
      {/if}
    </section>

    <section>
      <h2>{t('today.pinned')}</h2>
      <ul class="list">
        {#each pinned as it (it.id)}
          <li><a href={itemHref(it.type, it.id)}><span class="chip">{it.type}</span> {it.title}</a></li>
        {:else}
          <li class="muted pad">{t('today.pin_hint')}</li>
        {/each}
      </ul>
    </section>
  </div>
  <p class="muted"><button class="link" onclick={() => go(href('items', 'memo'))}>{t('today.all_memos')}</button></p>
</div>

<style>
  .capture input {
    width: 100%;
    font-size: 1.05rem;
    padding: 0.6em 0.8em;
    margin: 0.5rem 0 1.5rem;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(20rem, 100%), 1fr));
    gap: 1.5rem 2rem;
  }
  section {
    margin-bottom: 1rem;
  }
  .toolbar {
    margin-bottom: 0.25rem;
  }
  .toolbar h2 {
    margin: 0;
  }
  .time {
    display: inline-block;
    min-width: 7.5em;
    font-variant-numeric: tabular-nums;
    color: var(--fg-muted);
  }
  .task {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding-left: 0.4rem;
  }
  .task a {
    flex: 1;
  }
  .overdue {
    color: var(--danger);
  }
  .pad,
  .entry {
    display: block;
    padding: 0.5rem 0.6rem;
  }
</style>
