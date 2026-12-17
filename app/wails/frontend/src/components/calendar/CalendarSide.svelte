<script lang="ts">
  // The calendar's side column (decision 0103): the mini month; the
  // calendars with their colours, each shown or hidden on this device, and
  // the task due dates as a layer of their own; the next events; the open
  // tasks to drag onto the week as time blocks. Events dropped on a
  // calendar move to it (decision 0079).
  import { holdDragImage } from '../../lib/dragimage'
  import { locale, t } from '../../lib/i18n.svelte'
  import GripVertical from '@lucide/svelte/icons/grip-vertical'
  import Plus from '@lucide/svelte/icons/plus'
  import IconButton from '../IconButton.svelte'
  import Section from '../ui/Section.svelte'
  import MiniMonth from './MiniMonth.svelte'
  import type { Collection, Occurrence, Task } from '../../lib/api'
  import { addDays, sameDay, timeOf, type WeekStart } from '../../lib/dates'
  import { moveData, moveType, readMove } from '../../lib/move'
  import { href } from '../../lib/route'
  import { go } from '../../lib/state.svelte'

  let {
    day,
    shown,
    ws,
    calendars,
    hidden,
    dueLayer,
    counts,
    dueCount,
    next,
    schedule,
    onpick,
    onhide,
    ondue,
    onmove,
  }: {
    day: Date
    shown: Date[]
    ws: WeekStart
    calendars: Collection[]
    hidden: string[]
    dueLayer: boolean
    /** events per calendar in the days shown */
    counts: Record<string, number>
    /** dated open tasks in the days shown */
    dueCount: number
    next: Occurrence[]
    schedule: Task[]
    onpick: (d: Date) => void
    onhide: (slug: string, hide: boolean) => void
    ondue: (on: boolean) => void
    onmove: (ids: string[], to: Collection) => void
  } = $props()

  let over = $state('')

  function dragTask(e: DragEvent, task: Task) {
    if (!e.dataTransfer) return
    holdDragImage(e)
    e.dataTransfer.setData(moveType('task'), moveData('task', [task.id]))
    e.dataTransfer.setData('text/plain', task.summary)
    e.dataTransfer.effectAllowed = 'copy'
  }

  function dropOn(e: DragEvent, c: Collection) {
    e.preventDefault()
    over = ''
    const d = readMove(e.dataTransfer?.getData(moveType('event')) ?? '', 'event')
    if (d) onmove(d.ids, c)
  }

  function nextWhen(o: Occurrence): string {
    const s = new Date(o.start)
    const now = new Date()
    const label = sameDay(s, now)
      ? t('calendar.today')
      : sameDay(s, addDays(now, 1))
        ? t('calendar.tomorrow')
        : s.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' })
    return o.all_day ? label : `${label} ${timeOf(o.start)}`
  }
</script>

<div class="side">
  <MiniMonth {day} {shown} {hidden} {ws} {onpick} />

  <Section title={t('calendar.calendars')}>
    {#snippet actions()}
      <IconButton flat size={15} icon={Plus} label={t('calendar.add_calendar')} onclick={() => go(href('settings', 'collections'))} />
    {/snippet}
    <ul class="cals">
      {#each calendars as c (c.id)}
        <li
          class:over={over === c.slug}
          ondragover={(e) => {
            if (!e.dataTransfer?.types.includes(moveType('event'))) return
            e.preventDefault()
            over = c.slug
          }}
          ondragleave={() => over === c.slug && (over = '')}
          ondrop={(e) => dropOn(e, c)}
        >
          <label>
            <input type="checkbox" checked={!hidden.includes(c.slug)} style:--c={c.color || 'var(--accent)'} onchange={(e) => onhide(c.slug, !e.currentTarget.checked)} />
            <span class="name">{c.name || c.slug}</span>
            <span class="n">{counts[c.slug] ?? 0}</span>
          </label>
        </li>
      {/each}
      <li>
        <label>
          <input type="checkbox" checked={dueLayer} style:--c="var(--warn)" onchange={(e) => ondue(e.currentTarget.checked)} />
          <span class="name">{t('calendar.due_layer')}</span>
          <span class="n">{dueCount}</span>
        </label>
      </li>
    </ul>
  </Section>

  <Section title={t('calendar.upcoming')}>
    {#if next.length}
      <ul class="next">
        {#each next as o (o.id + o.start)}
          <li style:--c={o.color || 'var(--accent)'}>
            <a href={href('event', o.id)}>
              <strong>{o.summary}</strong>
              <span>{nextWhen(o)}</span>
            </a>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted small">{t('calendar.nothing_two_weeks')}</p>
    {/if}
  </Section>

  <Section title={t('calendar.to_schedule')}>
    <p class="hint">{t('calendar.to_schedule.hint')}</p>
    {#if schedule.length}
      <ul class="todo">
        {#each schedule as task (task.id)}
          <li draggable="true" ondragstart={(e) => dragTask(e, task)} title={t('calendar.to_schedule.drag')}>
            <GripVertical size={13} />
            <span class="ring"></span>
            <a href={href('task', task.id)} draggable="false">{task.summary}</a>
            {#if task.overdue}<span class="late" title={t('tasks.view.overdue')}></span>{/if}
          </li>
        {/each}
      </ul>
    {:else}
      <p class="muted small">{t('tasks.none')}</p>
    {/if}
  </Section>
</div>

<style>
  .side {
    display: flex;
    flex-direction: column;
    gap: 1.4rem;
  }
  .cals,
  .next,
  .todo {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .cals li {
    border-radius: var(--radius);
  }
  .cals li.over {
    background: var(--accent-soft);
    outline: 1px dashed var(--accent);
  }
  .cals label {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 0.55rem;
    padding: 0.25rem 0.2rem;
    color: var(--fg);
    cursor: pointer;
  }
  .cals input {
    width: 1rem;
    height: 1rem;
    margin: 0;
    accent-color: var(--c);
  }
  .cals .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .cals input:not(:checked) + .name {
    color: var(--fg-muted);
  }
  .n {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .next {
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }
  .next a {
    display: flex;
    flex-direction: column;
    padding-left: 0.6rem;
    border-left: 3px solid var(--c);
    color: var(--fg);
    text-decoration: none;
  }
  .next a:hover strong {
    text-decoration: underline;
  }
  .next span {
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .hint {
    margin: -0.2rem 0 0.5rem;
    font-size: var(--text-xs);
    color: var(--fg-faint);
  }
  .todo {
    display: flex;
    flex-direction: column;
    gap: 0.35rem;
  }
  .todo li {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.4rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-faint);
    cursor: grab;
  }
  .todo li:hover {
    border-color: var(--border-strong);
  }
  .ring {
    flex: none;
    width: 0.85rem;
    height: 0.85rem;
    border: 1.5px solid var(--border-strong);
    border-radius: 50%;
  }
  .todo a {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg);
    text-decoration: none;
  }
  .late {
    flex: none;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--danger);
  }
  .small {
    font-size: var(--text-sm);
  }
</style>
