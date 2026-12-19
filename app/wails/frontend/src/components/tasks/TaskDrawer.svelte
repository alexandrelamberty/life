<script lang="ts">
  // The selected task beside the board (decision 0100): its list, the
  // title, priority, due date with quick picks, repeat, tags, subtasks
  // with their progress, notes and what links to it. Each change saves at
  // once (TaskService.Save); "Open in full" edits every field as text.
  import { locale, t, tx } from '../../lib/i18n.svelte'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Maximize2 from '@lucide/svelte/icons/maximize-2'
  import Plus from '@lucide/svelte/icons/plus'
  import Repeat from '@lucide/svelte/icons/repeat'
  import X from '@lucide/svelte/icons/x'
  import ContextMenu, { type MenuEntry } from '../ContextMenu.svelte'
  import IconButton from '../IconButton.svelte'
  import Links from '../Links.svelte'
  import Chip from '../ui/Chip.svelte'
  import Property from '../ui/Property.svelte'
  import PropertyGrid from '../ui/PropertyGrid.svelte'
  import Section from '../ui/Section.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import TaskCheck from './TaskCheck.svelte'
  import { TaskService, type Collection, type TaskDetail, type TaskInput } from '../../lib/api'
  import { addDays, isoDate, parseDate } from '../../lib/dates'
  import { autosize, oneLine } from '../../lib/autosize'
  import { tagList } from '../../lib/fields'
  import { href } from '../../lib/route'
  import { app, attempt, openDraft } from '../../lib/state.svelte'
  import { dueRel, priorities, priorityTone, repeatFreq } from '../../lib/tasks'

  let {
    detail,
    lists,
    today,
    onchange,
    ontoggle,
    onremove,
    onclose,
  }: {
    detail: TaskDetail
    lists: Collection[]
    today: string
    onchange: (d: TaskDetail) => void
    ontoggle: (task: { id: string; done: boolean }) => void
    onremove: () => void
    onclose?: () => void
  } = $props()

  let summary = $state('')
  let notes = $state('')
  let notesFocused = $state(false)
  let newTag = $state('')
  let addingTag = $state(false)
  let newSub = $state('')
  let menu: { x: number; y: number; entries: MenuEntry[] } | null = $state(null)
  let moreAt: HTMLElement | undefined = $state()

  // The fields follow the task, but not while they are being typed in.
  let shownId = ''
  $effect(() => {
    const d = detail
    if (d.id !== shownId || document.activeElement?.id !== 'task-title') summary = d.summary
    if (d.id !== shownId || !notesFocused) notes = d.body
    shownId = d.id
  })

  let list = $derived(lists.find((l) => l.slug === detail.list))
  let rel = $derived(dueRel(detail, today))
  let freq = $derived(repeatFreq(detail.rrule))
  let progress = $derived(detail.subtasks?.length ? detail.subtasks.filter((s) => s.done).length / detail.subtasks.length : 0)
  let quick = $derived([
    { id: 'today', date: today },
    { id: 'tomorrow', date: isoDate(addDays(parseDate(today), 1)) },
    { id: 'next_week', date: isoDate(addDays(parseDate(today), 7)) },
  ])

  /** save sends the form with a change; list "" keeps the task's list. */
  async function save(change: Partial<TaskInput>, done?: string) {
    const d = detail
    const input: TaskInput = {
      id: d.id,
      list: '',
      summary: d.summary,
      due: { date: d.due.date, time: d.due.time, zone: d.due.zone },
      priority: d.priority,
      body: d.body,
      ...change,
    }
    const nd = await attempt(TaskService.Save(input), done)
    if (nd) onchange(nd)
  }

  function saveSummary() {
    const s = summary.trim()
    if (!s) summary = detail.summary
    else if (s !== detail.summary) save({ summary: s })
  }

  function saveNotes() {
    notesFocused = false
    if (notes !== detail.body) save({ body: notes })
  }

  const setDate = (date: string) => save({ due: { date, time: date ? detail.due.time : '', zone: detail.due.zone } })
  const setTime = (time: string) => save({ due: { date: detail.due.date, time, zone: detail.due.zone } })

  function addTags(e: SubmitEvent) {
    e.preventDefault()
    const add = tagList(newTag)
    newTag = ''
    addingTag = false
    if (add.length) save({ tags: [...(detail.categories ?? []), ...add] })
  }

  async function addSub(e: SubmitEvent) {
    e.preventDefault()
    const s = newSub.trim()
    if (!s) return
    newSub = ''
    const made = await attempt(TaskService.Save({ id: '', list: '', summary: s, due: { date: '', time: '' }, priority: 0, body: '', parent: detail.id }))
    if (made) {
      const d = await attempt(TaskService.Get(detail.id))
      if (d) onchange(d)
    }
  }

  function more() {
    if (!moreAt) return
    const r = moreAt.getBoundingClientRect()
    menu = {
      x: r.left,
      y: r.bottom + 4,
      entries: [
        { label: t('event.edit_text'), action: () => openDraft(TaskService.Edit(detail.id)) },
        null,
        { label: t('common.delete'), action: onremove, danger: true },
      ],
    }
  }

  function when(iso: string): string {
    return iso ? new Date(iso).toLocaleDateString(locale(), { day: 'numeric', month: 'short' }) : ''
  }

  // i18n: tasks.quick.*
  // i18n: tasks.repeat.*
</script>

<div class="drawer">
  <header class="top">
    <label class="list-pick">
      <span class="dot" style:background={list?.color || null}></span>
      <select value={detail.list} aria-label={t('tasks.list')} onchange={(e) => save({ list: e.currentTarget.value }, t('tasks.moved_to', { list: e.currentTarget.selectedOptions[0]?.text ?? '' }))}>
        {#if !list}<option value={detail.list}>{detail.list}</option>{/if}
        {#each lists as l (l.id)}<option value={l.slug}>{l.name}</option>{/each}
      </select>
    </label>
    <span class="spacer"></span>
    <IconButton flat icon={Maximize2} size={16} label={t('tasks.drawer.full')} onclick={() => openDraft(TaskService.Edit(detail.id))} />
    <span class="anchor" bind:this={moreAt}><IconButton flat icon={Ellipsis} size={16} label={t('item.more')} onclick={more} /></span>
    {#if onclose}<IconButton flat icon={X} size={16} label={t('common.close')} onclick={onclose} />{/if}
  </header>

  {#if detail.parent}
    <a class="parent" href={href('task', detail.parent.id)}>{t('tasks.drawer.subtask_of', { title: detail.parent.summary })}</a>
  {/if}
  <div class="title">
    <TaskCheck done={detail.done} tone={priorityTone(detail.priority)} size={24} label={t('tasks.done_label', { title: detail.summary })} onclick={() => ontoggle(detail)} />
    <div class="title-text">
      <textarea
        id="task-title"
        class="title-input"
        class:done={detail.done}
        rows="1"
        bind:value={summary}
        use:autosize={summary}
        aria-label={t('tasks.summary')}
        oninput={() => (summary = oneLine(summary))}
        onblur={saveSummary}
        onkeydown={(e) => e.key === 'Enter' && (e.preventDefault(), e.currentTarget.blur())}
      ></textarea>
      {#if !app.mobile}<p class="hint">{t('tasks.drawer.hint')}</p>{/if}
    </div>
  </div>

  <PropertyGrid labelWidth="6rem">
    <Property label={t('tasks.priority')}>
      <Segmented
        label={t('tasks.priority')}
        value={String(detail.priority)}
        options={priorities.map((p) => ({ id: String(p), label: `P${p}` }))}
        onchange={(p) => save({ priority: Number(p) })}
      />
      {#if detail.priority > 5}<span class="muted small">P{detail.priority}</span>{/if}
      {#if detail.priority}<IconButton flat icon={X} size={14} label={t('tasks.priority.clear')} onclick={() => save({ priority: 0 })} />{/if}
    </Property>
    <Property label={t('tasks.due')}>
      <div class="due">
        <div class="due-row">
          <input type="date" value={detail.due.date} aria-label={t('tasks.due')} class:late={rel.kind === 'late'} onchange={(e) => setDate(e.currentTarget.value)} />
          {#if detail.due.date}
            <input type="time" value={detail.due.time} aria-label={t('tasks.time')} onchange={(e) => setTime(e.currentTarget.value)} />
            {#if rel.kind === 'late'}
              <span class="late-chip">{rel.age.n ? t('tasks.due.late', { age: tx(`today.age.${rel.age.unit}`, { n: rel.age.n }) }) : t('tasks.due.late_today')}</span>
            {/if}
            <IconButton flat icon={X} size={14} label={t('tasks.due.clear')} onclick={() => setDate('')} />
          {/if}
        </div>
        <div class="quick">
          {#each quick as q (q.id)}
            <Chip label={tx(`tasks.quick.${q.id}`)} active={detail.due.date === q.date} onclick={() => setDate(q.date)} />
          {/each}
        </div>
      </div>
    </Property>
    <Property label={t('tasks.repeat')}>
      <span class="repeat" title={detail.rrule ? detail.rrule : t('tasks.repeat.help')}>
        <Repeat size={14} />
        {freq === 'custom' ? detail.rrule : freq ? tx(`tasks.repeat.${freq}`) : t('tasks.repeat.never')}
      </span>
    </Property>
    <Property label={t('props.tags')}>
      <div class="tags">
        {#each detail.categories ?? [] as tag (tag)}
          <Chip tone="tag" label={`#${tag}`} onremove={() => save({ tags: (detail.categories ?? []).filter((x) => x !== tag) })} />
        {/each}
        {#if addingTag}
          <form onsubmit={addTags}>
            <!-- svelte-ignore a11y_autofocus -->
            <input class="tag-input" bind:value={newTag} autofocus placeholder={t('props.add_tags')} aria-label={t('props.add_tags')} onblur={() => !newTag.trim() && (addingTag = false)} />
          </form>
        {:else}
          <Chip icon={Plus} label={t('item.tag.add')} onclick={() => (addingTag = true)} />
        {/if}
      </div>
    </Property>
  </PropertyGrid>

  <Section title={t('tasks.subtasks')} count={detail.subtasks?.length ?? 0}>
    {#snippet actions()}
      {#if detail.subtasks?.length}
        <span class="bar" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(progress * 100)} aria-label={t('tasks.subtasks')}>
          <span style:width={`${progress * 100}%`}></span>
        </span>
      {/if}
    {/snippet}
    <ul class="subs">
      {#each detail.subtasks ?? [] as s (s.id)}
        <li>
          <TaskCheck done={s.done} size={16} label={t('tasks.done_label', { title: s.summary })} onclick={() => ontoggle(s)} />
          <a href={href('task', s.id)} class:done={s.done}>{s.summary}</a>
        </li>
      {/each}
    </ul>
    <form class="add-sub" onsubmit={addSub}>
      <Plus size={14} />
      <input bind:value={newSub} placeholder={t('tasks.subtasks.add')} aria-label={t('tasks.subtasks.add')} />
    </form>
  </Section>

  <Section title={t('event.notes')}>
    <textarea rows="5" bind:value={notes} aria-label={t('event.notes')} onfocus={() => (notesFocused = true)} onblur={saveNotes}></textarea>
  </Section>

  <Links refId={detail.id} />

  <footer>
    <span class="muted">{t('tasks.drawer.dates', { created: when(detail.created), updated: when(detail.updated) })}</span>
    <span class="spacer"></span>
    <button type="button" class="link danger" onclick={onremove}>{t('common.delete')}</button>
  </footer>
</div>
{#if menu}<ContextMenu x={menu.x} y={menu.y} entries={menu.entries} onclose={() => (menu = null)} />{/if}

<style>
  .drawer {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    min-height: 100%;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 0.25rem;
  }
  .anchor {
    display: inline-flex;
  }
  .list-pick {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
  }
  .list-pick select {
    width: auto;
    padding-block: 0.25rem;
    border-radius: 999px;
    font-weight: 600;
  }
  .dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  .parent {
    margin-bottom: -0.75rem;
    font-size: var(--text-sm);
    color: var(--fg-muted);
  }
  .title {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
  }
  .title-text {
    flex: 1;
    min-width: 0;
  }
  .title-input {
    width: 100%;
    padding: 0.05rem 0.2rem;
    margin-left: -0.2rem;
    border: 1px solid transparent;
    background: transparent;
    font-size: var(--text-xl, 1.4rem);
    font-weight: 650;
    line-height: 1.25;
    resize: none;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  .title-input:hover {
    border-color: var(--border);
  }
  .title-input.done {
    text-decoration: line-through;
    color: var(--fg-muted);
  }
  .hint {
    margin: 0.15rem 0 0;
    font-size: var(--text-xs);
    color: var(--fg-faint);
  }
  .due {
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
  }
  .due-row {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    flex-wrap: wrap;
  }
  .due-row input {
    width: auto;
  }
  .due-row input.late {
    color: var(--danger);
    font-weight: 600;
  }
  .late-chip {
    padding: 0.05rem 0.45rem;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: var(--text-xs);
    white-space: nowrap;
  }
  .quick,
  .tags {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  .tag-input {
    width: 10rem;
    padding: 0.15rem 0.5rem;
    font-size: var(--text-sm);
  }
  .repeat {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
  }
  .bar {
    display: inline-block;
    width: 7rem;
    height: 0.3rem;
    margin-right: 0.25rem;
    border-radius: 999px;
    background: var(--border);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    background: var(--accent);
  }
  .subs {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  .subs li {
    display: flex;
    align-items: center;
    gap: 0.55rem;
  }
  .subs a {
    color: inherit;
  }
  .subs a.done {
    text-decoration: line-through;
    color: var(--fg-muted);
  }
  .add-sub {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin-top: 0.5rem;
    color: var(--fg-muted);
  }
  .add-sub input {
    flex: 1;
    padding: 0.2rem 0.3rem;
    border-color: transparent;
    background: transparent;
  }
  .add-sub input:focus {
    border-color: var(--border);
    background: var(--bg);
  }
  textarea {
    width: 100%;
    resize: vertical;
  }
  footer {
    display: flex;
    align-items: center;
    margin-top: auto;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
    font-size: var(--text-sm);
  }
  .small {
    font-size: var(--text-xs);
  }
</style>
