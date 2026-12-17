<script lang="ts">
  // Today's agenda (v0.9 phase C): the day as a timeline of the hours of
  // app.calendar.hours (08:00–22:00 when that is the whole day), with a
  // line at the time now. An empty day still shows its hours, with Add
  // event; tomorrow is one line under it.
  import { locale, t, upperFirst } from '../../lib/i18n.svelte'
  import { type Occurrence } from '../../lib/api'
  import { collectionColor } from '../../lib/colors'
  import { isoDate, timeOf } from '../../lib/dates'
  import { fullDay } from '../../lib/calendar'
  import { href } from '../../lib/route'
  import { app } from '../../lib/state.svelte'
  import { defaultHours, hourMarks, nowAt, place } from '../../lib/today'

  let { events, tomorrow, day }: { events: Occurrence[]; tomorrow: Occurrence[]; day: Date } = $props()

  let hours = $derived.by(() => {
    const from = app.settings?.day_from ?? fullDay.from
    const to = app.settings?.day_to ?? fullDay.to
    return from === fullDay.from && to === fullDay.to ? defaultHours : { from, to }
  })
  let allDay = $derived(events.filter((o) => o.all_day))
  let placed = $derived(place(events, day, hours.from, hours.to))
  let marks = $derived(hourMarks(hours.from, hours.to))
  // The time now, again every minute.
  let now = $state(new Date())
  $effect(() => {
    const id = setInterval(() => (now = new Date()), 60_000)
    return () => clearInterval(id)
  })
  let nowPos = $derived(isoDate(now) === isoDate(day) ? nowAt(now, hours.from, hours.to) : null)
  let newHref = $derived(href('event', 'new') + `?date=${isoDate(day)}`)

  const hhmm = (min: number) => `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`
  const pct = (min: number) => ((min - hours.from) / (hours.to - hours.from)) * 100
  const color = (o: Occurrence) => collectionColor({ slug: o.calendar, color: o.color })

  let tomorrowDate = $derived(new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1))
  let tomorrowText = $derived.by(() => {
    if (!tomorrow.length) return t('today.agenda.nothing')
    const first = tomorrow.find((o) => !o.all_day) ?? tomorrow[0]
    const at = first.all_day ? '' : timeOf(first.start) + ' '
    return t('today.agenda.tomorrow_first', { n: tomorrow.length, first: at + first.summary })
  })
</script>

<section class="card agenda">
  <header>
    <h2>{t('today.agenda')}</h2>
    <span class="muted">{t('today.agenda.today')}</span>
    <span class="spacer"></span>
    <a class="more" href={href('calendar', 'day', isoDate(day))}>{t('today.day_view')}</a>
  </header>
  {#if allDay.length}
    <div class="allday">
      {#each allDay as o (o.id + o.start)}
        <a class="ev-chip" style:--c={color(o)} href={href('event', o.id)} title={o.summary}>{o.summary}</a>
      {/each}
    </div>
  {/if}
  <div class="timeline">
    {#each marks as m (m)}
      <div class="mark" style:top="{pct(m)}%"><span>{hhmm(m)}</span></div>
    {/each}
    {#each placed as p (p.ev.id + p.ev.start)}
      <a
        class="ev"
        style:top="{p.top}%"
        style:height="max({p.height}%, 1.5rem)"
        style:--c={color(p.ev)}
        href={href('event', p.ev.id)}
        title="{timeOf(p.ev.start)}–{timeOf(p.ev.end)} {p.ev.summary}"
      >
        <span class="time">{timeOf(p.ev.start)}</span>
        {p.ev.summary}
        {#if p.ev.location}<span class="where">· {p.ev.location}</span>{/if}
      </a>
    {/each}
    {#if !events.length}
      <div class="free">
        <span>{t('today.agenda.free')}</span>
        <a href={newHref}>+ {t('today.agenda.add')}</a>
      </div>
    {/if}
    {#if nowPos !== null}
      <div class="now" style:top="{nowPos}%" aria-hidden="true"><span>{timeOf(now.toISOString())}</span></div>
    {/if}
  </div>
  <footer>
    <span class="section-label">{t('today.agenda.tomorrow')}</span>
    <a href={href('calendar', 'day', isoDate(tomorrowDate))}>
      {upperFirst(tomorrowDate.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric' }))} · {tomorrowText}
    </a>
  </footer>
</section>

<style>
  .agenda {
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  header {
    display: flex;
    align-items: baseline;
    gap: 0.6rem;
    padding: 1rem 1.25rem 0.5rem;
  }
  header h2 {
    margin: 0;
  }
  .more {
    font-weight: 600;
  }
  .allday {
    display: flex;
    flex-wrap: wrap;
    gap: 0.3rem;
    padding: 0 1.25rem 0.5rem 4.25rem;
  }
  .ev-chip {
    padding: 0.1rem 0.5rem;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--c) 16%, transparent);
    color: var(--fg);
    font-size: var(--text-sm);
  }
  .timeline {
    position: relative;
    flex: 1;
    min-height: 12rem;
    margin: 0.6rem 1.25rem 1rem 4.25rem;
  }
  .mark {
    position: absolute;
    right: 0;
    left: 0;
    border-top: 1px solid var(--border);
  }
  .mark span {
    position: absolute;
    top: -0.6em;
    left: -3.25rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    line-height: 1.2;
  }
  .ev {
    position: absolute;
    right: 0;
    left: 0.25rem;
    overflow: hidden;
    padding: 0.15rem 0.5rem;
    border-left: 3px solid var(--c);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--c) 14%, var(--panel));
    color: var(--fg);
    font-size: var(--text-sm);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ev .time {
    margin-right: 0.35rem;
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }
  .where {
    color: var(--fg-muted);
  }
  .free {
    position: absolute;
    top: 20%;
    left: 50%;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.25rem;
    padding: 0.75rem 3rem;
    border: 1.5px dashed var(--border-strong);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg-muted);
    transform: translateX(-50%);
    white-space: nowrap;
  }
  .free a {
    font-weight: 600;
  }
  .now {
    position: absolute;
    right: 0;
    left: 0;
    border-top: 2px solid var(--danger);
    pointer-events: none;
  }
  .now::before {
    position: absolute;
    top: -5px;
    left: -4px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--danger);
    content: '';
  }
  .now span {
    position: absolute;
    top: -0.75em;
    left: -3.6rem;
    padding: 0 0.35rem;
    border-radius: 999px;
    background: var(--danger);
    color: #fff;
    font-size: var(--text-xs);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    line-height: 1.5;
  }
  footer {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
    padding: 0.75rem 1.25rem;
    border-top: 1px solid var(--border);
  }
  footer a {
    overflow: hidden;
    color: var(--fg-muted);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
