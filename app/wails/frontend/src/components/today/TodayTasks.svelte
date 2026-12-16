<script lang="ts">
  // Today's tasks (v0.9 phase C): Overdue, Today and Upcoming tabs, one
  // line each with its date and how late it is; on hover, move to today,
  // snooze to tomorrow and more; "Move all to today" for the overdue pile
  // (TaskService.Reschedule, decision 0106).
  import { locale, t, tx } from '../../lib/i18n.svelte'
  import AlarmClock from '@lucide/svelte/icons/alarm-clock'
  import CalendarCheck from '@lucide/svelte/icons/calendar-check'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Plus from '@lucide/svelte/icons/plus'
  import ContextMenu, { type MenuEntry } from '../ContextMenu.svelte'
  import IconButton from '../IconButton.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import { TaskService, type Task } from '../../lib/api'
  import { addDays, isoDate, parseDate } from '../../lib/dates'
  import { href } from '../../lib/route'
  import { app, attempt, go, openDraft, withCollection } from '../../lib/state.svelte'
  import { ageOf, firstTab, splitTasks, type TaskTab } from '../../lib/today'

  let { tasks, today }: { tasks: Task[]; today: string } = $props()

  let split = $derived(splitTasks(tasks, today))
  let picked: TaskTab | null = $state(null)
  let tab = $derived(picked ?? firstTab(split))
  let shown = $derived(split[tab])
  let entry = $state('')
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  // Ticked or moved rows leave at once; the next load confirms it.
  let gone: string[] = $state([])
  $effect(() => {
    void tasks
    gone = []
  })

  let tomorrow = $derived(isoDate(addDays(parseDate(today), 1)))
  let nextWeek = $derived(isoDate(addDays(parseDate(today), 7)))
  let order = $derived(tab === 'overdue' ? t('today.tasks.oldest_first') : tab === 'today' ? t('today.tasks.by_time') : t('today.tasks.soonest_first'))

  async function complete(task: Task) {
    gone = [...gone, task.id]
    const repeats = await attempt(TaskService.Complete(task.id))
    if (repeats) app.notify(t('tasks.repeating_completed'))
  }

  /** move reschedules tasks to date; done is the message for n moved. */
  async function move(ids: string[], date: string, done: (n: number) => string) {
    gone = [...gone, ...ids]
    const n = await attempt(TaskService.Reschedule(ids, date))
    if (n === undefined) gone = gone.filter((id) => !ids.includes(id))
    else if (n > 0) app.notify(done(n))
  }
  const toToday = (n: number) => t('today.tasks.moved_today', { n })
  const snoozed = () => t('today.tasks.snoozed')

  // Where the pointer last went down: the menu opens there.
  let point = { x: 0, y: 0 }

  function more(task: Task, at = point) {
    menu = {
      x: at.x,
      y: at.y,
      entries: [
        { label: t('common.open'), action: () => go(href('task', task.id)) },
        { label: t('common.edit'), action: () => openDraft(TaskService.Edit(task.id)) },
        null,
        { label: t('today.tasks.to_today'), action: () => move([task.id], today, toToday), disabled: task.due.date === today && !task.overdue },
        { label: t('today.tasks.to_tomorrow'), action: () => move([task.id], tomorrow, snoozed) },
        { label: t('today.tasks.to_next_week'), action: () => move([task.id], nextWeek, snoozed) },
      ],
    }
  }

  async function add(e: SubmitEvent) {
    e.preventDefault()
    const summary = entry.trim()
    if (!summary) return
    entry = ''
    const done = await attempt(
      withCollection((list) => TaskService.Save({ id: '', list, summary, due: { date: today, time: '' }, priority: 0, body: '' })),
    )
    if (!done) entry = summary
  }

  function dateLabel(task: Task): string {
    if (tab === 'today' || task.due.date === today) return task.due.time ?? ''
    const d = parseDate(task.due.date)
    if (tab === 'upcoming') return d.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric' })
    return d.toLocaleDateString(locale(), { month: 'short', day: 'numeric' })
  }

  function ageLabel(task: Task): string {
    const a = ageOf(task.due.date, today)
    // i18n: today.age.*
    return a ? tx(`today.age.${a.unit}`, { n: a.n }) : ''
  }
</script>

<section class="card tasks">
  <header>
    <h2>{t('nav.tasks')}</h2>
    <span class="n">{split.overdue.length + split.today.length}</span>
    <span class="spacer"></span>
    <a class="more" href={href('tasks')}>{t('today.all_tasks')}</a>
  </header>
  <Tabs
    label={t('today.tasks.tabs')}
    value={tab}
    onchange={(id) => (picked = id as TaskTab)}
    tabs={[
      { id: 'overdue', label: t('today.tasks.overdue'), count: split.overdue.length, danger: split.overdue.length > 0 },
      { id: 'today', label: t('today.tasks.today'), count: split.today.length },
      { id: 'upcoming', label: t('today.tasks.upcoming'), count: split.upcoming.length },
    ]}
  />
  {#if shown.length}
    <div class="sub">
      <span class="section-label">{order}</span>
      <span class="spacer"></span>
      {#if tab === 'overdue'}
        <button
          class="link strong"
          onclick={() =>
            move(
              shown.map((x) => x.id),
              today,
              toToday,
            )}><CalendarCheck size={15} /> {t('today.tasks.all_to_today')}</button
        >
      {/if}
    </div>
  {/if}
  <ul class="rows">
    {#each shown.filter((x) => !gone.includes(x.id)) as task (task.id)}
      <li
        onpointerdown={(e) => (point = { x: e.clientX, y: e.clientY })}
        oncontextmenu={(e) => {
          e.preventDefault()
          more(task, { x: e.clientX, y: e.clientY })
        }}
      >
        <input type="checkbox" class="round" aria-label={t('tasks.complete', { task: task.summary })} onchange={() => complete(task)} />
        <a class="title" href={href('task', task.id)} title={task.summary}>{task.summary}</a>
        <span class="actions">
          <span class="quick">
            {#if tab !== 'today'}
              <IconButton flat size={15} icon={CalendarCheck} label={t('today.tasks.to_today')} onclick={() => move([task.id], today, toToday)} />
            {/if}
            <IconButton flat size={15} icon={AlarmClock} label={t('today.tasks.to_tomorrow')} onclick={() => move([task.id], tomorrow, snoozed)} />
          </span>
          <IconButton flat size={15} icon={Ellipsis} label={t('today.tasks.more')} onclick={() => more(task)} />
        </span>
        <span class="when">
          <span class="date">{dateLabel(task)}</span>
          {#if tab === 'overdue'}<span class="age">{ageLabel(task)}</span>{/if}
        </span>
      </li>
    {:else}
      <li class="empty">
        {tab === 'overdue' ? t('today.tasks.none_overdue') : tab === 'today' ? t('today.nothing_due') : t('today.tasks.none_upcoming')}
      </li>
    {/each}
  </ul>
  <form class="add" onsubmit={add}>
    <Plus size={15} />
    <input bind:value={entry} placeholder={t('today.tasks.add')} aria-label={t('today.tasks.add')} enterkeyhint="done" />
  </form>
</section>

{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .tasks {
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 0.6rem;
    padding: 1rem 1.25rem 0.25rem;
  }
  header h2 {
    margin: 0;
  }
  .n {
    color: var(--fg-faint);
  }
  .more {
    font-weight: 600;
  }
  .tasks :global(.tabs) {
    padding: 0 1.25rem;
  }
  .sub {
    display: flex;
    align-items: center;
    padding: 0.75rem 1.25rem 0.25rem;
  }
  .strong {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    font-weight: 600;
  }
  .rows {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    margin: 0;
    padding: 0 0.5rem;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-height: 2.4rem;
    padding: 0 0.75rem;
    border-radius: var(--radius);
  }
  li:hover {
    background: var(--bg-hover);
  }
  /* A round tick box, drawn here: WebKitGTK keeps its own square one. */
  .round {
    display: grid;
    flex: none;
    width: 1.1rem;
    height: 1.1rem;
    margin: 0;
    place-items: center;
    border: 1.5px solid var(--border-strong);
    border-radius: 50%;
    background: var(--panel);
    appearance: none;
    cursor: pointer;
  }
  .round:hover {
    border-color: var(--accent);
  }
  .round:checked {
    border-color: var(--accent);
    background: var(--accent);
  }
  .round:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--fg);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions,
  .quick {
    display: none;
    gap: 0.1rem;
  }
  .quick {
    display: inline-flex;
  }
  li:hover .actions,
  li:focus-within .actions {
    display: inline-flex;
  }
  li:hover .when,
  li:focus-within .when {
    display: none;
  }
  .when {
    display: inline-flex;
    gap: 0.9rem;
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .date {
    color: var(--fg-muted);
  }
  .age {
    min-width: 2.2em;
    color: var(--danger);
    font-weight: 600;
    text-align: right;
  }
  .empty {
    color: var(--fg-muted);
  }
  .empty:hover {
    background: none;
  }
  .add {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin: 0.25rem 1.25rem 0.75rem;
    padding-top: 0.5rem;
    border-top: 1px solid var(--border);
    color: var(--fg-faint);
  }
  .add input {
    flex: 1;
    border: none;
    background: transparent;
    box-shadow: none;
    outline: none;
  }
  /* The phone: no hover; the date stays, and ⋯ holds the actions. */
  :global(html.mobile) .actions {
    display: inline-flex;
  }
  :global(html.mobile) .quick {
    display: none;
  }
  :global(html.mobile) .when {
    display: inline-flex !important;
  }
</style>
