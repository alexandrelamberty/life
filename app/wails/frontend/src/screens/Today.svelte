<script lang="ts">
  // Today (v0.9 redesign, phase C): the day at a glance in the header
  // (overdue tasks, events, things to buy, the last journal entry), a quick
  // capture of any type, unsaved edits as banners, then three columns that
  // fill the window: tasks; agenda and journal; shopping and pinned items.
  // The phone stacks them.
  import { locale, t, typeName, upperFirst } from '../lib/i18n.svelte'
  import AlertTriangle from '@lucide/svelte/icons/triangle-alert'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import CalendarIcon from '@lucide/svelte/icons/calendar'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import ShoppingCart from '@lucide/svelte/icons/shopping-cart'
  import { CalendarService, ItemService, JournalService, TaskService, type ItemSummary, type Journal, type JournalSummary, type Occurrence, type Pending, type Task } from '../lib/api'
  import ShoppingList from '../components/ShoppingList.svelte'
  import CaptureBar from '../components/today/CaptureBar.svelte'
  import TodayAgenda from '../components/today/TodayAgenda.svelte'
  import TodayJournal from '../components/today/TodayJournal.svelte'
  import TodayTasks from '../components/today/TodayTasks.svelte'
  import Banner from '../components/ui/Banner.svelte'
  import TypeIcon from '../components/ui/TypeIcon.svelte'
  import { addDays, isoDate } from '../lib/dates'
  import { href, itemHref } from '../lib/route'
  import { app, attempt, confirmDialog, draftHref, go } from '../lib/state.svelte'
  import { firstOverdue } from '../lib/tasks'
  import { daysBetween, onDay } from '../lib/today'

  let events: Occurrence[] = $state([])
  let tomorrow: Occurrence[] = $state([])
  let tasks: Task[] = $state([])
  let journal: Journal | null = $state(null)
  let journals: JournalSummary[] = $state([])
  let pinned: ItemSummary[] = $state([])
  let drafts: Pending[] = $state([])
  let toBuy = $state(0)

  let today = $derived.by(() => {
    void app.version
    return new Date()
  })
  let day = $derived(isoDate(today))

  $effect(() => {
    void app.version
    const d = day
    const now = today
    const next = addDays(now, 1)
    CalendarService.Agenda(d, isoDate(addDays(now, 2)), []).then((v) => {
      // An occurrence shows on every day it touches.
      events = (v ?? []).filter((o) => onDay(o, now))
      tomorrow = (v ?? []).filter((o) => onDay(o, next))
    })
    TaskService.List({ show: 'open', lists: [], category: '' }).then((v) => (tasks = v ?? []))
    JournalService.ForDate(d).then((v) => (journal = v))
    JournalService.List('', isoDate(addDays(today, 1))).then((v) => (journals = v ?? []))
    ItemService.List({
      type: '',
      boards: '',
      tags: [],
      status: '',
      category: '',
      no_category: false,
      notebook: '',
      archived: '',
      pinned: true,
      pinned_first: false,
      sort: '',
      limit: 50,
      updated_from: '',
      updated_before: '',
    }).then((v) => (pinned = v ?? []))
    ItemService.Drafts().then((v) => (drafts = v ?? []))
  })

  let overdue = $derived(tasks.filter((x) => x.overdue).length)
  // The chip opens the Overdue tab with the most overdue task selected.
  let late = $derived(firstOverdue(tasks))
  let overdueHref = $derived(late ? href('task', late.id) + '?show=overdue' : href('tasks') + '?show=overdue')
  let lastEntry = $derived(journals[0]?.date ?? '')
  let journalAgo = $derived(lastEntry ? daysBetween(lastEntry, day) : -1)

  function draftTitle(p: Pending): string {
    const type = typeName(p.kind || p.type || '').toLowerCase()
    if (p.title) return p.title
    return p.new ? t('today.draft.new', { type }) : t('today.draft.untitled', { type })
  }

  async function discard(p: Pending) {
    const ok = await confirmDialog({
      title: t('today.draft.discard.title', { name: draftTitle(p) }),
      message: t('today.draft.discard.message'),
      confirm: t('edit.discard'),
      cancel: t('common.cancel'),
      danger: true,
    })
    if (!ok) return
    if ((await attempt(ItemService.Discard(p.id), t('today.draft.discarded'))) !== undefined) app.changed()
  }

  const short = (iso: string) => new Date(iso).toLocaleDateString(locale(), { month: 'short', day: 'numeric' })
</script>

<div class="screen today-screen">
  <header class="head">
    <div>
      <div class="section-label">{upperFirst(today.toLocaleDateString(locale(), { weekday: 'long' }))}</div>
      <h1>{upperFirst(today.toLocaleDateString(locale(), { day: 'numeric', month: 'long', year: 'numeric' }))}</h1>
    </div>
    <span class="spacer"></span>
    <nav class="stats" aria-label={t('today.glance')}>
      {#if overdue}
        <a class="stat danger" href={overdueHref}><AlertTriangle size={15} />{t('today.stat.overdue', { n: overdue })}</a>
      {/if}
      <a class="stat" href={href('calendar', 'day', day)}><CalendarIcon size={15} />{events.length ? t('today.stat.events', { n: events.length }) : t('today.stat.no_events')}</a>
      {#if toBuy}
        <a class="stat" href={href('shopping')}><ShoppingCart size={15} />{t('today.stat.to_buy', { n: toBuy })}</a>
      {/if}
      <a class="stat" href={href('journal', lastEntry || day)}>
        <BookOpen size={15} />
        {journalAgo < 0 ? t('today.stat.journal_none') : journalAgo === 0 ? t('today.stat.journal_today') : t('today.stat.journal_ago', { n: journalAgo })}
      </a>
    </nav>
  </header>

  <CaptureBar />

  {#each drafts as p (p.id)}
    <Banner icon={Pencil}>
      {#if p.in_use}
        {t('today.draft.in_use', { name: draftTitle(p), program: p.in_use.program, pid: String(p.in_use.pid) })}
      {:else}
        <strong>{p.changed ? t('today.draft.unsaved_edit') : t('today.draft.open_edit')}</strong>
        · {draftTitle(p)}
        {#if !p.title && !p.new}<code title={p.id}>{p.id.slice(0, 10)}…</code>{/if}
        · {t('today.draft.since', { date: short(p.modified) })}
      {/if}
      {#snippet actions()}
        {#if !p.in_use}
          <button class="link" onclick={() => discard(p)}>{t('edit.discard')}</button>
          <button onclick={() => go(draftHref(p))}>{t('today.draft.resume')}</button>
        {/if}
      {/snippet}
    </Banner>
  {/each}

  <div class="columns">
    <TodayTasks {tasks} today={day} />
    <div class="stack">
      <TodayAgenda {events} {tomorrow} day={today} />
      <TodayJournal entries={journals} entry={journal} today={day} />
    </div>
    <div class="stack">
      <div id="shopping" class="shop"><ShoppingList bind:count={toBuy} /></div>
      <section class="card pinned">
        <header>
          <h2>{t('today.pinned')}</h2>
          <span class="n">{pinned.length}</span>
          <span class="spacer"></span>
          <Pin size={15} />
        </header>
        <ul>
          {#each pinned as it (it.id)}
            <li>
              <a href={itemHref(it.board ? 'board' : it.type, it.id)} title={it.title}>
                <TypeIcon type={it.board ? 'board' : it.type} boxed size={15} />
                <span class="title">{it.title}</span>
                <span class="type">{typeName(it.board ? 'board' : it.type).toLowerCase()}</span>
              </a>
            </li>
          {:else}
            <li class="muted hint">{t('today.pin_hint')}</li>
          {/each}
        </ul>
      </section>
    </div>
  </div>
</div>

<style>
  /* The desktop: three columns that fill the window, nothing below it. */
  .today-screen {
    display: flex;
    flex-direction: column;
    gap: 1rem;
    height: 100%;
    min-height: 0;
    box-sizing: border-box;
  }
  .head {
    display: flex;
    align-items: flex-end;
    gap: 1rem;
  }
  .head h1 {
    margin: 0.1rem 0 0;
  }
  .stats {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 0.5rem;
  }
  .stat {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.3rem 0.8rem;
    border-radius: 999px;
    background: var(--control);
    color: var(--fg);
    font-weight: 500;
    white-space: nowrap;
  }
  .stat:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .stat.danger {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .columns {
    display: grid;
    flex: 1;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 1.25rem;
    min-height: 0;
  }
  .columns > :global(*) {
    min-height: 0;
  }
  .stack {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
    min-height: 0;
  }
  .stack > :global(*) {
    flex: 1 1 0;
  }
  .shop {
    display: flex;
    min-height: 0;
  }
  .shop > :global(*) {
    flex: 1;
  }
  .pinned {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 1rem 1.25rem 0.5rem;
  }
  .pinned header {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin-bottom: 0.5rem;
    color: var(--fg-faint);
  }
  .pinned h2 {
    margin: 0;
    color: var(--fg);
  }
  .pinned ul {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .pinned li a {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.35rem 0;
    color: var(--fg);
  }
  .pinned .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .pinned .type {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .hint {
    padding: 0.5rem 0;
  }
  code {
    font-size: var(--text-sm);
  }
  /* Narrower windows: the three columns wrap. */
  /* The screen keeps the window's height and scrolls (.screen); the
     columns take their own height instead of shrinking into it. */
  @media (max-width: 1100px) {
    .columns {
      flex: none;
      grid-template-columns: minmax(0, 1fr);
    }
    .stack > :global(*),
    .columns > :global(*) {
      flex: none;
      min-height: 0;
    }
    :global(.today-screen .card .rows),
    :global(.today-screen .card ul) {
      max-height: none;
    }
  }
  /* The phone: one column, the page scrolls. */
  :global(html.mobile) .head {
    flex-direction: column;
    align-items: flex-start;
  }
  :global(html.mobile) .stats {
    justify-content: flex-start;
  }
  :global(html.mobile) .columns {
    flex: none;
    grid-template-columns: minmax(0, 1fr);
  }
  :global(html.mobile) .stack > :global(*) {
    flex: none;
  }
</style>
