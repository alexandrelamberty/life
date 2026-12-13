<script lang="ts">
  import { CalendarService, message, type Occurrence } from '../lib/api'
  import { asView, beyond, clip, days, fullDay, hourHeight, mobileViews, range, slotTime, step, title, views, type View } from '../lib/calendar'
  import { tick } from 'svelte'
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
  let scrollHeight = $state(0)

  // The part of the day the day and week views show (app.calendar.hours,
  // decision 0064), unless "Whole day" is on for now. The hours shown fit
  // the window; the whole day scrolls, 48 px an hour.
  let wholeDay = $state(false)
  let hours = $derived({ from: app.settings?.day_from ?? fullDay.from, to: app.settings?.day_to ?? fullDay.to })
  let ranged = $derived(hours.from > fullDay.from || hours.to < fullDay.to)
  let win = $derived(ranged && !wholeDay && (view === 'day' || view === 'week') ? hours : null)
  let hour = $derived(win ? hourHeight(scrollHeight, win.from, win.to) : 48) // px
  const hhmm = (min: number) => `${String(Math.floor(min / 60)).padStart(2, '0')}:${String(min % 60).padStart(2, '0')}`

  $effect(() => {
    void app.version
    const r = range(view, day, ws)
    CalendarService.Agenda(isoDate(r.from), isoDate(r.to), [])
      .then((v) => ((occ = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })

  // Start the day and week views at 07:00, once laid out; the hours shown
  // from their start.
  $effect(() => {
    const el = scroller
    const top = win ? 0 : 7 * hour
    // After the grid took its new height, or the scroll would be cut short.
    if (el) tick().then(() => requestAnimationFrame(() => (el.scrollTop = top)))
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
    {#if ranged && (view === 'day' || view === 'week')}
      <button
        class="btn"
        class:active={wholeDay}
        aria-pressed={wholeDay}
        onclick={() => (wholeDay = !wholeDay)}
        title={wholeDay ? `Show ${hhmm(hours.from)}–${hhmm(hours.to)} only (app.calendar.hours)` : 'Show the whole day'}
      >{app.mobile ? '24h' : 'Whole day'}</button>
    {/if}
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
    <div class="scroll" bind:this={scroller} bind:clientHeight={scrollHeight}>
      <!-- With a range of hours, a window on the day's grid: the rest is cut off. -->
      <div class="window" class:ranged={!!win} style:height={win ? `${((win.to - win.from) / 60) * hour}px` : null}>
      <div
        class="days grid"
        style:--n={shown.length}
        style:--hour="{hour}px"
        style:height="{24 * hour}px"
        style:margin-top={win ? `-${(win.from / 60) * hour}px` : null}
      >
        <div class="hours">
          {#each Array.from({ length: 24 }, (_, i) => i) as h (h)}
            {#if !win || (h * 60 >= win.from && h * 60 < win.to)}
              <div style:top="{h * hour}px" class:first={!!win && h * 60 <= win.from}>{String(h).padStart(2, '0')}:00</div>
            {/if}
          {/each}
        </div>
        {#each shown as d (d.getTime())}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="col" class:today={sameDay(d, today)} onclick={(e) => slotClick(e, d)}>
            {#if win}
              {@const out = beyond(d, timed, win.from, win.to)}
              {#if out.before}
                <button class="beyond before" style:top="{(win.from / 60) * hour}px" onclick={() => (wholeDay = true)} title="Show the whole day">
                  ▲ {out.before} earlier
                </button>
              {/if}
              {#if out.after}
                <button class="beyond after" style:top="{(win.to / 60) * hour}px" onclick={() => (wholeDay = true)} title="Show the whole day">
                  ▼ {out.after} later
                </button>
              {/if}
            {/if}
            {#each layoutDay(d, timed) as p (p.event.id + p.event.start)}
              {@const box = win ? clip(p.top, p.height, win.from, win.to) : p}
              {#if box.height > 0}
              <a
                class="ev timed"
                style:--c={color(p.event)}
                style:top="{box.top * 100}%"
                style:height="{box.height * 100}%"
                style:left="{(p.column / p.columns) * 100}%"
                style:width="{100 / p.columns}%"
                href={href('event', p.event.id)}
                title="{timeOf(p.event.start)}–{timeOf(p.event.end)} {p.event.summary}"
              >
                <strong>{p.event.summary}</strong>
                <span>{p.startsBefore ? '…' : timeOf(p.event.start)}–{p.endsAfter ? '…' : timeOf(p.event.end)}</span>
                {#if p.event.location}<span class="muted">{p.event.location}</span>{/if}
              </a>
              {/if}
            {/each}
          </div>
        {/each}
      </div>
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
  /* The first hour shown sits at the window's top edge: its label goes below the line. */
  .hours > div.first {
    transform: translateY(0.1em);
  }
  .window.ranged {
    overflow: hidden;
  }
  /* Events before or after the hours shown (decision 0064): a click shows the whole day. */
  .beyond {
    position: absolute;
    right: 3px;
    z-index: 2;
    padding: 0 0.5em;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--panel);
    color: var(--fg-muted);
    font-size: 0.72em;
    line-height: 1.5;
    white-space: nowrap;
    cursor: pointer;
  }
  .beyond.before {
    transform: translateY(2px);
  }
  .beyond.after {
    transform: translateY(calc(-100% - 2px));
  }
  .beyond:hover {
    color: var(--fg);
    background: var(--bg-hover);
  }
  .col {
    position: relative;
    border-left: 1px solid var(--border);
    background-image: linear-gradient(var(--border) 1px, transparent 1px);
    background-size: 100% var(--hour, 48px);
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
