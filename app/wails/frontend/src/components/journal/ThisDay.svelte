<script lang="ts">
  // "This day" beside a journal entry (decision 0101): the day's activity in
  // the app (tasks done, items edited, memos, events; Insert writes it into
  // the entry), the entry's links, entries of earlier years on this day, and
  // the last entry before it. Empty parts say what will show there.
  import { locale, t, tx, typeName } from '../../lib/i18n.svelte'
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import ArrowLeftRight from '@lucide/svelte/icons/arrow-left-right'
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import FileText from '@lucide/svelte/icons/file-text'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import StickyNote from '@lucide/svelte/icons/sticky-note'
  import X from '@lucide/svelte/icons/x'
  import IconButton from '../IconButton.svelte'
  import { ItemService, JournalService, type DayRef, type JournalSummary, type LinkedObject } from '../../lib/api'
  import { dayOf, type Day } from '../../lib/journal'
  import { mergeLinks } from '../../lib/itemview'
  import { daysBetween } from '../../lib/today'
  import { parseDate } from '../../lib/dates'
  import { href, routeFor } from '../../lib/route'
  import { app } from '../../lib/state.svelte'

  let {
    day,
    entryId,
    oninsert,
    onclose,
  }: {
    day: string
    /** the entry shown, for its links; "" when the day has none */
    entryId: string
    /** oninsert writes the activity into the entry; without it there is no Insert */
    oninsert?: (d: Day) => void
    onclose?: () => void
  } = $props()

  let data = $state<Day | null>(null)
  let out: LinkedObject[] = $state([])
  let back: LinkedObject[] = $state([])
  let open = $state(new Set<string>())
  let links = $derived(mergeLinks(out, back, locale()))
  // i18n: links.dir.*
  const arrows = { both: ArrowLeftRight, to: ArrowRight, from: ArrowLeft }
  const shown = 3

  $effect(() => {
    void app.version
    const d = day
    JournalService.Day(d).then((v) => d === day && (data = v ? dayOf(v) : null))
  })
  $effect(() => {
    void app.version
    const id = entryId
    if (!id) {
      out = back = []
      return
    }
    ItemService.Outgoing(id).then((v) => id === entryId && (out = v ?? []))
    ItemService.Backlinks(id).then((v) => id === entryId && (back = v ?? []))
  })
  $effect(() => {
    void day
    open = new Set()
  })

  let hasActivity = $derived(!!data && data.done.length + data.edited.length + data.memos.length + data.events.length > 0)
  let editedLabel = $derived.by(() => {
    const e = data?.edited ?? []
    const types = new Set(e.map((r) => r.type))
    return types.size === 1 && types.has('note') ? t('journal.day.notes_edited', { n: e.length }) : t('journal.day.items_edited', { n: e.length })
  })

  const short = (date: string) => parseDate(date).toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' })
  const dayMonth = (date: string) => parseDate(date).toLocaleDateString(locale(), { day: 'numeric', month: 'short' })
  const ago = (date: string) => daysBetween(date, day)
  const linkTo = (r: DayRef) => routeFor(r.type, r.id) ?? undefined
</script>

{#snippet group(key: string, icon: typeof X, label: string, refs: DayRef[])}
  {@const Icon = icon}
  <li class="group">
    <span class="box" aria-hidden="true"><Icon size={15} /></span>
    <div>
      <strong>{label}</strong>
      <ul class="refs">
        {#each open.has(key) ? refs : refs.slice(0, shown) as r (r.id)}
          <li><a href={linkTo(r)} title={typeName(r.type)}>{r.title || r.id}</a>{#if r.time && r.type === 'event'}<span class="muted time">{r.time}</span>{/if}</li>
        {/each}
        {#if refs.length > shown && !open.has(key)}
          <li><button class="link more" onclick={() => (open = new Set([...open, key]))}>{t('journal.day.more', { n: refs.length - shown })}</button></li>
        {/if}
      </ul>
    </div>
  </li>
{/snippet}

<header class="head">
  <h2>{t('journal.day.title')}</h2>
  {#if onclose}<IconButton flat size={15} icon={X} label={t('panels.details.hide')} onclick={onclose} />{/if}
</header>

<section>
  <div class="label">
    <h3 class="section-label">{t('journal.day.activity')}</h3>
    {#if oninsert && hasActivity && data}<button class="link insert" onclick={() => oninsert(data!)}>{t('journal.day.insert')}</button>{/if}
  </div>
  {#if data}
    <ul class="activity">
      {#if data.done.length}{@render group('done', SquareCheck, t('journal.day.tasks_done', { n: data.done.length }), data.done)}{/if}
      {#if data.edited.length}{@render group('edited', FileText, editedLabel, data.edited)}{/if}
      {#if data.memos.length}{@render group('memos', StickyNote, t('journal.day.memos', { n: data.memos.length }), data.memos)}{/if}
      {#if data.events.length}
        {@render group('events', CalendarDays, t('journal.day.events', { n: data.events.length }), data.events)}
      {:else}
        <li class="group">
          <span class="box" aria-hidden="true"><CalendarDays size={15} /></span>
          <div><strong>{t('journal.day.no_events')}</strong></div>
        </li>
      {/if}
    </ul>
  {/if}
</section>

{#if links.length}
  <section>
    <h3 class="section-label">{t('journal.day.links')}</h3>
    <ul class="links">
      {#each links as l (l.link.ref)}
        {@const Arrow = arrows[l.dir]}
        {@const to = routeFor(l.link.kind, l.link.id)}
        <li>
          <span class="dir" title={tx(`links.dir.${l.dir}`)}><Arrow size={14} /></span>
          {#if to}<a href={to}>{l.link.title || l.link.ref}</a>{:else}<span class="missing">{l.link.title || l.link.ref}</span>{/if}
          <span class="kind">{l.link.kind ? typeName(l.link.kind).toLowerCase() : ''}</span>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<section>
  <h3 class="section-label">{t('journal.day.on_this_day')}</h3>
  {#if data?.on_this_day.length}
    <ul class="cards">
      {#each data.on_this_day as e (e.id)}{@render card(e, t('journal.day.years_ago', { n: Number(day.slice(0, 4)) - Number(e.date.slice(0, 4)) }))}{/each}
    </ul>
  {:else}
    <p class="hint">
      {t('journal.day.on_this_day_none')}<br />
      <span class="muted">{t('journal.day.on_this_day_hint', { date: dayMonth(day) })}</span>
    </p>
  {/if}
</section>

{#if data?.last}
  <section>
    <h3 class="section-label">{t('journal.day.last')}</h3>
    <ul class="cards">{@render card(data.last, t('journal.day.days_ago', { n: ago(data.last.date) }))}</ul>
  </section>
{/if}

{#snippet card(e: JournalSummary, when: string)}
  <li class="card">
    <span class="muted when">{short(e.date)} · {when}</span>
    <span class="text">{e.summary || e.excerpt || t('journal.day.no_text')}</span>
    <a href={href('journal', e.date)}>{t('journal.day.open')}</a>
  </li>
{/snippet}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .head h2 {
    margin: 0;
    font-size: var(--text-md);
  }
  section {
    padding-top: 1rem;
    border-top: 1px solid var(--border);
  }
  .label {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
  }
  h3.section-label {
    margin: 0 0 0.6rem;
  }
  .link {
    padding: 0;
    border: none;
    background: none;
    color: var(--link);
    font: inherit;
    cursor: pointer;
  }
  .insert {
    font-size: var(--text-sm);
    font-weight: 600;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .activity {
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
  }
  .group {
    display: flex;
    gap: 0.75rem;
  }
  .box {
    display: grid;
    flex: none;
    width: 1.75rem;
    height: 1.75rem;
    place-items: center;
    border-radius: var(--radius-sm);
    background: var(--control);
    color: var(--fg-muted);
  }
  .group strong {
    display: block;
    line-height: 1.75rem;
  }
  .refs li {
    padding: 0.1rem 0;
    font-size: var(--text-sm);
  }
  .refs a {
    color: var(--link);
  }
  .time {
    margin-left: 0.4rem;
  }
  .more {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .links li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.25rem 0;
  }
  .links .dir {
    display: inline-flex;
    color: var(--fg-faint);
  }
  .links a {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    color: var(--link);
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .links .missing {
    flex: 1;
    color: var(--fg-faint);
  }
  .links .kind {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .hint {
    margin: 0;
    padding: 0.75rem 1rem;
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius);
    color: var(--fg-muted);
    font-size: var(--text-sm);
    line-height: 1.6;
  }
  .cards {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    padding: 0.75rem 1rem;
  }
  .when {
    font-size: var(--text-sm);
  }
  .text {
    display: -webkit-box;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
  }
  .card a {
    color: var(--link);
    font-weight: 600;
  }
</style>
