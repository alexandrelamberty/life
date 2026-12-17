<script lang="ts">
  // A task on the board or in the list (decision 0100): a round check in
  // its priority's colour, the summary, then a line with the priority's
  // flag, the due date with how late it is (no raw times), subtask
  // progress and a notes mark. A task with none of these is one line.
  import { locale, t, tx } from '../../lib/i18n.svelte'
  import AlignLeft from '@lucide/svelte/icons/align-left'
  import Flag from '@lucide/svelte/icons/flag'
  import ListChecks from '@lucide/svelte/icons/list-checks'
  import type { Task } from '../../lib/api'
  import { parseDate } from '../../lib/dates'
  import { dueRel, priorityTone } from '../../lib/tasks'
  import TaskCheck from './TaskCheck.svelte'

  let {
    task,
    href,
    today,
    selected = false,
    picked = false,
    dragging = false,
    draggable = false,
    row = false,
    list,
    ontoggle,
    onclick,
    ondragstart,
    ondragend,
  }: {
    task: Task
    href: string
    today: string
    selected?: boolean
    picked?: boolean
    dragging?: boolean
    draggable?: boolean
    /** the list view: one row, the list's name before the date */
    row?: boolean
    list?: { name: string; color?: string }
    ontoggle: () => void
    onclick?: (e: MouseEvent) => void
    ondragstart?: (e: DragEvent) => void
    ondragend?: () => void
  } = $props()

  let rel = $derived(dueRel(task, today))
  let tone = $derived(priorityTone(task.priority))

  /** The due date as "Nov 8", the year when it is not this one. */
  function day(date: string): string {
    const d = parseDate(date)
    const sameYear = date.slice(0, 4) === today.slice(0, 4)
    return d.toLocaleDateString(locale(), { month: 'short', day: 'numeric', year: sameYear ? undefined : 'numeric' })
  }

  // i18n: today.age.*
  // i18n: tasks.due.*
  function relText(): string {
    switch (rel.kind) {
      case 'late':
        return rel.age.n ? t('tasks.due.late', { age: tx(`today.age.${rel.age.unit}`, { n: rel.age.n }) }) : t('tasks.due.late_today')
      case 'today':
        return t('tasks.due.today')
      case 'tomorrow':
        return t('tasks.due.tomorrow')
      case 'in':
        return t('tasks.due.in', { n: rel.days })
    }
    return ''
  }
</script>

<li
  class="card"
  class:row
  class:selected
  class:picked
  class:dragging
  class:done={task.done}
  {draggable}
  {ondragstart}
  {ondragend}
>
  <TaskCheck done={task.done} {tone} label={t('tasks.done_label', { title: task.summary })} onclick={ontoggle} />
  <a {href} draggable="false" {onclick}>
    <span class="summary">{task.summary}</span>
    {#if task.priority || task.due.date || task.subtasks || task.notes || list}
      <span class="meta">
        {#if task.priority}
          <span class="flag {tone}"><Flag size={12} />P{task.priority}</span>
        {/if}
        {#if list}<span class="list"><span class="dot" style:background={list.color || null}></span>{list.name}</span>{/if}
        {#if task.due.date}
          <span class="due" class:late={rel.kind === 'late'} title={task.due.time ? `${task.due.date} ${task.due.time}` : task.due.date}>
            {day(task.due.date)}{#if relText()}<span class="rel">{' · '}{relText()}</span>{/if}
          </span>
        {/if}
        {#if task.subtasks}
          <span class="icon" title={t('tasks.subtasks.progress', { done: task.subtasks.done, total: task.subtasks.total })}>
            <ListChecks size={13} />{task.subtasks.done}/{task.subtasks.total}
          </span>
        {/if}
        {#if task.notes}<span class="icon" title={t('tasks.has_notes')}><AlignLeft size={13} /></span>{/if}
      </span>
    {/if}
  </a>
</li>

<style>
  .card {
    display: flex;
    align-items: flex-start;
    gap: 0.55rem;
    padding: 0.6rem 0.7rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg, var(--radius));
    background: var(--panel, var(--bg));
    box-shadow: 0 1px 1px rgb(0 0 0 / 0.03);
    cursor: grab;
  }
  .card.row {
    align-items: center;
    border-radius: 0;
    border-width: 0 0 1px;
    box-shadow: none;
    background: transparent;
    cursor: default;
  }
  .card:hover {
    border-color: var(--border-strong);
  }
  .card.row:hover {
    border-color: var(--border);
    background: var(--bg-hover);
  }
  .card.selected {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .card.row.selected {
    box-shadow: inset 3px 0 0 var(--accent);
    background: var(--accent-soft);
  }
  .card.picked {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  .card.dragging {
    opacity: 0.4;
  }
  a {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    color: inherit;
    text-decoration: none;
  }
  .row a {
    flex-direction: row;
    align-items: center;
    gap: 0.75rem;
  }
  .summary {
    overflow-wrap: anywhere;
    line-height: 1.35;
  }
  .row .summary {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .done .summary {
    text-decoration: line-through;
    color: var(--fg-muted);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem 0.6rem;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }
  .row .meta {
    flex: none;
    flex-wrap: nowrap;
  }
  .flag,
  .icon,
  .list {
    display: inline-flex;
    align-items: center;
    gap: 0.2rem;
    font-weight: 600;
  }
  .icon,
  .list {
    font-weight: 400;
  }
  .flag.p1 {
    color: var(--danger);
  }
  .flag.p2 {
    color: var(--warn);
  }
  .flag.p3 {
    color: var(--accent);
  }
  .list .dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .due {
    padding: 0.05rem 0.45rem;
    border-radius: var(--radius-sm, 4px);
    background: var(--bg-alt);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .due.late {
    background: var(--danger-soft, color-mix(in srgb, var(--danger) 12%, transparent));
    color: var(--danger);
  }
  .done .due {
    background: none;
    color: var(--fg-faint);
  }
  :global(html.mobile) .card.row {
    padding: 0.75rem 0.6rem;
  }
  :global(html.mobile) .row a {
    flex-wrap: wrap;
    row-gap: 0.2rem;
  }
</style>
