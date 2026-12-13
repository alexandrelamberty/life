<script lang="ts">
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
    TaskService.List({ show: 'today', project: '', lists: [], category: '' }).then((v) => (tasks = v ?? []))
    JournalService.ForDate(d).then((v) => (journal = v))
    ItemService.List({ type: '', tags: [], status: '', category: '', notebook: '', archived: '', pinned: true, pinned_first: false, sort: '', limit: 20 }).then(
      (v) => (pinned = v ?? []),
    )
    ItemService.Drafts().then((v) => (drafts = v ?? []))
  })

  async function capture(e: SubmitEvent) {
    e.preventDefault()
    const text = memo.trim()
    if (!text) return
    if (await attempt(ItemService.Create({ type: 'memo', title: text, body: '', notebook: '', tags: [] }), 'Memo saved')) memo = ''
  }

  async function complete(t: Task) {
    const repeats = await attempt(TaskService.Complete(t.id))
    if (repeats) app.notify('A repeating task is completed as a whole')
  }

  function draftLabel(p: Pending): string {
    return p.title || (p.new ? `new ${p.kind || p.type}` : p.id)
  }
</script>

<div class="screen">
  <h1>{today.toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</h1>

  <form class="capture" onsubmit={capture}>
    <input bind:value={memo} placeholder="Quick memo — Enter to save" aria-label="Quick memo" />
  </form>

  {#if drafts.length}
    <section>
      <h2>Edits in progress</h2>
      <ul class="list">
        {#each drafts as p (p.id)}
          <li>
            {#if p.in_use}
              <span class="entry muted">{draftLabel(p)} — open in {p.in_use.program} (pid {p.in_use.pid})</span>
            {:else}
              <a href={draftHref(p)}>{draftLabel(p)} <span class="muted">· {p.changed ? 'unsaved text' : 'unchanged'}</span></a>
            {/if}
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <div class="grid">
    <section>
      <div class="toolbar"><h2>Agenda</h2><span class="spacer"></span><a href={href('calendar', 'day', day)}>Day view</a></div>
      <ul class="list">
        {#each agenda as o (o.id + o.start)}
          <li>
            <a href={href('event', o.id)}>
              <span class="time">{o.all_day ? 'all day' : `${timeOf(o.start)}–${timeOf(o.end)}`}</span>
              {o.summary}
              {#if o.location}<span class="muted">· {o.location}</span>{/if}
            </a>
          </li>
        {:else}
          <li class="muted pad">Nothing planned.</li>
        {/each}
      </ul>
    </section>

    <section>
      <div class="toolbar"><h2>Tasks</h2><span class="spacer"></span><a href={href('tasks')}>All tasks</a></div>
      <ul class="list">
        {#each tasks as t (t.id)}
          <li class="task">
            <input type="checkbox" aria-label="Complete {t.summary}" onchange={() => complete(t)} />
            <a href={href('task', t.id)} class:overdue={t.overdue}>
              {t.summary}
              {#if t.due.date}<span class="muted">· {t.due.date}{t.due.time ? ' ' + t.due.time : ''}</span>{/if}
            </a>
          </li>
        {:else}
          <li class="muted pad">Nothing due.</li>
        {/each}
      </ul>
    </section>

    <ShoppingList />

    <section>
      <h2>Journal</h2>
      {#if journal}
        <a href={href('journal', day)}>{journal.summary || 'Today’s entry'}</a>
      {:else}
        <button onclick={() => openDraft(withCollection((j) => JournalService.New(day, j)))}>Write today’s entry</button>
      {/if}
    </section>

    <section>
      <h2>Pinned</h2>
      <ul class="list">
        {#each pinned as it (it.id)}
          <li><a href={itemHref(it.type, it.id)}><span class="chip">{it.type}</span> {it.title}</a></li>
        {:else}
          <li class="muted pad">Pin items to keep them here.</li>
        {/each}
      </ul>
    </section>
  </div>
  <p class="muted"><button class="link" onclick={() => go(href('items', 'memo'))}>All memos</button></p>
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
