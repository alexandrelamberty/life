<script lang="ts">
  import { CalendarService, message, type Occurrence } from '../lib/api'
  import { asView, days, mobileViews, range, slotTime, step, title, views, type View } from '../lib/calendar'
  import { isoDate, parseDate, sameDay, timeOf, weekdayNames, type WeekStart } from '../lib/dates'
  import { allDayOn, layoutDay } from '../lib/layout'
  import { href } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let { view: v = '', date = '' }: { view?: string; date?: string } = $props()

  // The phone shows day, agenda (the next two weeks) and month (section 12).
  let view: View = $derived(asView(v, app.mobile))
  let offered = $derived(app.mobile ? mobileViews : views)
  let day = $derived(/^\d{4}-\d{2}-\d{2}$/.test(date) ? parseDate(date) : new Date())
  let ws = $derived((app.settings?.week_start || 'monday') as WeekStart)
  let shown = $derived(days(view, day, ws))
  let today = new Date()

  let occ: Occurrence[] = $state([])
  let error = $state('')
  let scroller: HTMLElement | undefined = $state()
  const hour = 48 // px

  $effect(() => {
    void app.version
    const r = range(view, day, ws)
    CalendarService.Agenda(isoDate(r.from), isoDate(r.to), [])
      .then((v) => ((occ = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })

  // Start the day and week views at 07:00, once laid out.
  $effect(() => {
    const el = scroller
    if (el) requestAnimationFrame(() => (el.scrollTop = 7 * hour))
  })

  let allDay = $derived(occ.filter((o) => o.all_day))
  let timed = $derived(occ.filter((o) => !o.all_day))

  function to(vw: View, d: Date): string {
    return href('calendar', vw, isoDate(d))
  }

  function newAt(d: Date, time = '') {
    go(href('event', 'new') + `?date=${isoDate(d)}${time ? '&time=' + time : ''}`)
  }

  function slotClick(e: MouseEvent, d: Date) {
    if (e.target !== e.currentTarget) return
    const el = e.currentTarget as HTMLElement
    const f = (e.clientY - el.getBoundingClientRect().top) / el.clientHeight
    newAt(d, slotTime(f))
  }

  function color(o: Occurrence): string {
    return o.color || 'var(--accent)'
  }

  /** onDay lists what happens on d: all-day events first, then by start. */
  function onDay(d: Date): Occurrence[] {
    return occ
      .filter((o) => (o.all_day ? allDayOn(d, o.start, o.end) : sameDay(new Date(o.start), d)))
      .sort((a, b) => Number(b.all_day) - Number(a.all_day) || a.start.localeCompare(b.start))
  }
</script>

<div class="cal">
  <div class="toolbar">
    <h1>{title(view, day, ws)}</h1>
    <span class="spacer"></span>
    <a class="btn" href={to(view, step(view, day, -1))} aria-label="Previous">‹</a>
    <a class="btn" href={to(view, today)}>Today</a>
    <a class="btn" href={to(view, step(view, day, 1))} aria-label="Next">›</a>
    <div class="seg">
      {#each offered as vw (vw)}<a class="btn" class:active={vw === view} href={to(vw, day)}>{vw}</a>{/each}
    </div>
    <button class="primary" onclick={() => newAt(day)}>{app.mobile ? 'New' : 'New event'}</button>
  </div>
  {#if error}<p class="error">{error}</p>{/if}

  {#if view === 'agenda'}
    <div class="agenda">
      {#each shown as d (d.getTime())}
        {@const list = onDay(d)}
        {#if list.length || sameDay(d, today)}
          <section>
            <h3 class:today={sameDay(d, today)}>
              <a href={to('day', d)}>{d.toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' })}</a>
            </h3>
            {#each list as o (o.id + o.start)}
              <a class="row-ev" style:--c={color(o)} href={href('event', o.id)}>
                <span class="when">{o.all_day ? 'all day' : timeOf(o.start)}</span>
                <span class="what">
                  {o.summary}
                  {#if o.location}<span class="muted small">{o.location}</span>{/if}
                </span>
              </a>
            {:else}
              <p class="muted small">Nothing today.</p>
            {/each}
          </section>
        {/if}
      {/each}
      {#if !occ.length && !shown.some((d) => sameDay(d, today))}<p class="empty">Nothing in these two weeks.</p>{/if}
    </div>
  {:else if view === 'month' && app.mobile}
    <div class="month dots">
      {#each weekdayNames(ws) as n (n)}<div class="dow">{n.slice(0, 1)}</div>{/each}
      {#each shown as d (d.getTime())}
        {@const list = onDay(d)}
        <a class="cell" class:other={d.getMonth() !== day.getMonth()} href={to('day', d)}>
          <span class="num" class:today={sameDay(d, today)}>{d.getDate()}</span>
          <span class="dotrow">
            {#each list.slice(0, 3) as o (o.id + o.start)}<span class="dot" style:--c={color(o)}></span>{/each}
          </span>
        </a>
      {/each}
    </div>
  {:else if view === 'month'}
    <div class="month">
      {#each weekdayNames(ws) as n (n)}<div class="dow">{n}</div>{/each}
      {#each shown as d (d.getTime())}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <div class="cell" class:other={d.getMonth() !== day.getMonth()} ondblclick={() => newAt(d)}>
          <a class="num" class:today={sameDay(d, today)} href={to('day', d)}>{d.getDate()}</a>
          {#each onDay(d).slice(0, 4) as o (o.id + o.start)}
            <a class="ev" class:allday={o.all_day} style:--c={color(o)} href={href('event', o.id)} title={o.summary}>
              {#if !o.all_day}<span class="muted">{timeOf(o.start)}</span>{/if}
              {o.summary}
            </a>
          {/each}
          {#if onDay(d).length > 4}<a class="more muted" href={to('day', d)}>+{onDay(d).length - 4} more</a>{/if}
        </div>
      {/each}
    </div>
  {:else}
    <div class="days" style:--n={shown.length}>
      <div class="corner"></div>
      {#each shown as d (d.getTime())}
        <div class="head" class:today={sameDay(d, today)}>
          <a href={to('day', d)}>{d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric' })}</a>
          {#each allDay.filter((o) => allDayOn(d, o.start, o.end)) as o (o.id + o.start)}
            <a class="ev allday" style:--c={color(o)} href={href('event', o.id)}>{o.summary}</a>
          {/each}
        </div>
      {/each}
    </div>
    <div class="scroll" bind:this={scroller}>
      <div class="days grid" style:--n={shown.length} style:height="{24 * hour}px">
        <div class="hours">
          {#each Array.from({ length: 24 }, (_, i) => i) as h (h)}
            <div style:top="{h * hour}px">{String(h).padStart(2, '0')}:00</div>
          {/each}
        </div>
        {#each shown as d (d.getTime())}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="col" class:today={sameDay(d, today)} onclick={(e) => slotClick(e, d)}>
            {#each layoutDay(d, timed) as p (p.event.id + p.event.start)}
              <a
                class="ev timed"
                style:--c={color(p.event)}
                style:top="{p.top * 100}%"
                style:height="{p.height * 100}%"
                style:left="{(p.column / p.columns) * 100}%"
                style:width="{100 / p.columns}%"
                href={href('event', p.event.id)}
                title="{timeOf(p.event.start)}–{timeOf(p.event.end)} {p.event.summary}"
              >
                <strong>{p.event.summary}</strong>
                <span>{p.startsBefore ? '…' : timeOf(p.event.start)}–{p.endsAfter ? '…' : timeOf(p.event.end)}</span>
                {#if p.event.location}<span class="muted">{p.event.location}</span>{/if}
              </a>
            {/each}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .cal {
    height: 100%;
    display: flex;
    flex-direction: column;
    padding: 1rem 1.5rem;
  }
  .btn {
    padding: 0.25em 0.7em;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg-alt);
    color: var(--fg);
    text-transform: capitalize;
  }
  .btn:hover {
    text-decoration: none;
    background: var(--bg-hover);
  }
  .seg {
    display: flex;
  }
  .seg .btn {
    border-radius: 0;
  }
  .seg .btn:first-child {
    border-radius: var(--radius) 0 0 var(--radius);
  }
  .seg .btn:last-child {
    border-radius: 0 var(--radius) var(--radius) 0;
  }
  .btn.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  .ev {
    display: block;
    font-size: 0.8em;
    padding: 0 0.3em;
    border-radius: 3px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--fg);
    border-left: 3px solid var(--c);
    background: color-mix(in srgb, var(--c) 15%, var(--panel));
  }
  .ev:hover {
    text-decoration: none;
    background: color-mix(in srgb, var(--c) 28%, var(--panel));
  }
  .ev.allday {
    background: var(--c);
    color: #fff;
  }

  .month {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    grid-template-rows: auto;
    grid-auto-rows: minmax(5.5rem, 1fr);
    border-left: 1px solid var(--border);
    border-top: 1px solid var(--border);
    overflow: auto;
  }
  .dow {
    font-size: 0.8em;
    color: var(--fg-muted);
    padding: 0.2rem 0.4rem;
    border-right: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    min-height: 0;
  }
  .cell {
    border-right: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    padding: 0.2rem;
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    overflow: hidden;
  }
  .cell.other {
    background: var(--bg-alt);
  }
  .num {
    align-self: flex-end;
    font-size: 0.85em;
    color: var(--fg);
    padding: 0 0.35em;
    border-radius: 999px;
  }
  .num.today,
  .head.today > a {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .more {
    font-size: 0.75em;
  }

  .days {
    display: grid;
    grid-template-columns: 3.5rem repeat(var(--n), 1fr);
  }
  .head {
    border-bottom: 1px solid var(--border);
    padding: 0.2rem;
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .head > a:first-child {
    align-self: center;
    color: var(--fg);
    padding: 0 0.5em;
    border-radius: 999px;
  }
  .scroll {
    flex: 1;
    overflow-y: auto;
  }
  .grid {
    position: relative;
  }
  .hours {
    position: relative;
  }
  .hours > div {
    position: absolute;
    right: 0.4rem;
    font-size: 0.75em;
    color: var(--fg-muted);
    transform: translateY(-0.6em);
  }
  .col {
    position: relative;
    border-left: 1px solid var(--border);
    background-image: linear-gradient(var(--border) 1px, transparent 1px);
    background-size: 100% 48px;
    cursor: copy;
  }
  .col.today {
    background-color: color-mix(in srgb, var(--accent) 5%, transparent);
  }
  .agenda {
    flex: 1;
    overflow-y: auto;
  }
  .agenda section {
    margin-bottom: 0.9rem;
  }
  .agenda h3 {
    margin: 0 0 0.3rem;
    font-size: 0.9rem;
  }
  .agenda h3 a {
    color: var(--fg-muted);
  }
  .agenda h3.today a {
    color: var(--accent);
  }
  .row-ev {
    display: flex;
    gap: 0.75rem;
    padding: 0.55rem 0.6rem;
    margin-bottom: 0.3rem;
    border-radius: var(--radius);
    border-left: 4px solid var(--c);
    background: color-mix(in srgb, var(--c) 12%, var(--panel));
    color: var(--fg);
  }
  .row-ev:hover {
    text-decoration: none;
  }
  .row-ev .when {
    flex: 0 0 3.6rem;
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
  }
  .row-ev .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .small {
    font-size: 0.85em;
  }
  .agenda p.small {
    margin: 0 0 0 0.6rem;
  }
  .month.dots {
    flex: 0 0 auto;
    grid-auto-rows: 3.25rem;
  }
  .month.dots .dow {
    text-align: center;
  }
  .month.dots .cell {
    align-items: center;
    color: var(--fg);
  }
  .month.dots .cell:hover {
    text-decoration: none;
  }
  .month.dots .num {
    align-self: center;
  }
  .dotrow {
    display: flex;
    gap: 3px;
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--c);
  }

  /* The phone: a narrower toolbar; the day view has one column. */
  :global(html.mobile) .cal {
    padding: 0.75rem 0.9rem 0;
  }
  :global(html.mobile) .cal .toolbar h1 {
    flex-basis: 100%;
    font-size: 1.1rem;
  }
  :global(html.mobile) .days {
    grid-template-columns: 3rem repeat(var(--n), 1fr);
  }

  .timed {
    position: absolute;
    white-space: normal;
    display: flex;
    flex-direction: column;
    border: 1px solid var(--panel);
    border-left: 3px solid var(--c);
    cursor: pointer;
  }
</style>
