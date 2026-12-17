<script lang="ts">
  // The calendar's day, week, month and agenda views (decision 0103). On the
  // desktop a side column holds the mini month, the calendars (shown or
  // hidden on this device, task due dates as a layer), the next events and
  // the open tasks to drag onto the week as time blocks. The week has day
  // headers with what is due, an all-day lane where long events span their
  // days, a line at the time now, drag on empty time to create an event,
  // and a popover for an event clicked. Ctrl/Shift+click selects events;
  // the selection (or one event) moves by Move to… or a drop on a calendar
  // (decision 0079). The phone keeps its chips and opens events in full.
  import { locale, t, tx, upperFirst } from '../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Plus from '@lucide/svelte/icons/plus'
  import Search from '@lucide/svelte/icons/search'
  import CalendarSide from '../components/calendar/CalendarSide.svelte'
  import Splitter from '../components/Splitter.svelte'
  import EventPopover from '../components/calendar/EventPopover.svelte'
  import CollectionChips from '../components/CollectionChips.svelte'
  import IconButton from '../components/IconButton.svelte'
  import SelectionBar from '../components/SelectionBar.svelte'
  import TaskCheck from '../components/tasks/TaskCheck.svelte'
  import Segmented from '../components/ui/Segmented.svelte'
  import { CalendarService, TaskService, message, type Collection, type Occurrence, type Task } from '../lib/api'
  import { dragged, kept, moveData, moveMessage, moveType, mods, none, readMove, select, selecting, type Selection } from '../lib/move'
  import { asView, beyond, clip, days, fullDay, hourHeight, mobileViews, range, slotTime, step, title, views, type View } from '../lib/calendar'
  import { blockEnd, countBy, daysOf, dragSpan, dueLayerKey, hiddenKey, hhmm, isoWeek, laneBars, readHidden, snap, toSchedule, upcoming } from '../lib/calweek'
  import { tick } from 'svelte'
  import { addDays, isoDate, parseDate, sameDay, timeOf, weekdayNames, type WeekStart } from '../lib/dates'
  import { allDayOn, layoutDay } from '../lib/layout'
  import { href } from '../lib/route'
  import { app, attempt, go, withCollection } from '../lib/state.svelte'

  let { view: v = '', date = '' }: { view?: string; date?: string } = $props()

  // The phone shows day, agenda (the next two weeks) and month (section 12).
  let view: View = $derived(asView(v, app.mobile))
  // i18n: calendar.view.*
  let offered = $derived(app.mobile ? mobileViews : views)
  let day = $derived(/^\d{4}-\d{2}-\d{2}$/.test(date) ? parseDate(date) : new Date())
  let ws = $derived((app.settings?.week_start || 'monday') as WeekStart)
  let shown = $derived(days(view, day, ws))
  let side = $derived(!app.mobile)

  // The time now, each minute: the now line and what is late.
  let now = $state(new Date())
  $effect(() => {
    const id = setInterval(() => (now = new Date()), 60_000)
    return () => clearInterval(id)
  })
  let nowMin = $derived(now.getHours() * 60 + now.getMinutes())
  let today = $derived(isoDate(now))

  let all: Occurrence[] = $state([])
  let soon: Occurrence[] = $state([])
  let tasks: Task[] = $state([])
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

  let calendars: Collection[] = $state([])
  /** Calendars this device hides (the side column), the one shown alone on the phone, the selected events. */
  let hidden: string[] = $state(readHidden(localStorage.getItem(hiddenKey)))
  let dueLayer = $state(localStorage.getItem(dueLayerKey) !== 'off')
  let only = $state('')
  let sel: Selection = $state(none)
  let pop: { occ: Occurrence; anchor: HTMLElement } | null = $state(null)

  $effect(() => {
    void app.version
    CalendarService.Calendars().then((v) => (calendars = v ?? []))
    TaskService.List({ show: 'open', lists: [], category: '' })
      .then((v) => (tasks = v ?? []))
      .catch(() => (tasks = []))
    const from = new Date()
    CalendarService.Agenda(isoDate(from), isoDate(addDays(from, 14)), [])
      .then((v) => (soon = v ?? []))
      .catch(() => (soon = []))
  })

  $effect(() => {
    void app.version
    const r = range(view, day, ws)
    CalendarService.Agenda(isoDate(r.from), isoDate(r.to), [])
      .then((v) => ((all = v ?? []), (error = '')))
      .catch((e) => (error = message(e)))
  })

  const visible = (o: Occurrence) => (side ? !hidden.includes(o.calendar) : !only || o.calendar === only)
  let occ = $derived(all.filter(visible))
  let counts = $derived(countBy(all))
  let next = $derived(upcoming(soon.filter(visible), now, 5))
  let blocked = $derived(new Set(all.filter((o) => o.task && !o.task.done).map((o) => o.task!.id)))
  let schedule = $derived(toSchedule(tasks, blocked, 8))
  let shownKeys = $derived(new Set(shown.map(isoDate)))
  /** Open tasks due on the days shown, by day: the due date layer. */
  let dueBy = $derived.by(() => {
    const m = new Map<string, Task[]>()
    if (!dueLayer) return m
    for (const tk of tasks) if (tk.due.date && shownKeys.has(tk.due.date) && !tk.overdue) m.set(tk.due.date, [...(m.get(tk.due.date) ?? []), tk])
    return m
  })
  let dueCount = $derived([...dueBy.values()].reduce((n, l) => n + l.length, 0))
  let overdue = $derived(tasks.filter((tk) => tk.overdue).length)

  function hide(slug: string, h: boolean) {
    hidden = h ? [...hidden, slug] : hidden.filter((x) => x !== slug)
    localStorage.setItem(hiddenKey, JSON.stringify(hidden))
  }

  function showDue(on: boolean) {
    dueLayer = on
    localStorage.setItem(dueLayerKey, on ? 'on' : 'off')
  }

  // Events by start, once each (a repeating event is one), for Shift+click;
  // events no longer shown leave the selection.
  let order = $derived([...new Set([...occ].sort((a, b) => a.start.localeCompare(b.start)).map((o) => o.id))])
  $effect(() => {
    const k = kept(sel, order)
    if (k !== sel) sel = k
  })

  /** evClick selects with Ctrl/Shift; else, on the desktop, opens the popover. */
  function evClick(e: MouseEvent, o: Occurrence) {
    const m = mods(e)
    if (app.mobile) return void (sel = none)
    e.preventDefault()
    e.stopPropagation()
    if (selecting(m)) return void (sel = select(sel, o.id, order, m))
    sel = none
    pop = { occ: o, anchor: e.currentTarget as HTMLElement }
  }

  function evDrag(e: DragEvent, o: Occurrence) {
    e.dataTransfer?.setData(moveType('event'), moveData('event', dragged(sel, o.id)))
    if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
  }

  async function moveTo(ids: string[], to: Collection) {
    const n = await attempt(CalendarService.Move(ids, to.slug))
    if (n === undefined) return
    app.notify(moveMessage(n, ids.length, to.name || to.slug))
    sel = none
  }

  async function toggleTask(id: string, done: boolean) {
    if (done) await attempt(TaskService.Reopen(id))
    else await attempt(TaskService.Complete(id))
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape' && sel.ids.length && !e.defaultPrevented) sel = none
  }

  // Start the day and week views at 07:00, once laid out; the hours shown
  // from their start.
  $effect(() => {
    const el = scroller
    const top = win ? 0 : 7 * hour
    // After the grid took its new height, or the scroll would be cut short.
    if (el) tick().then(() => requestAnimationFrame(() => (el.scrollTop = top)))
  })

  let timed = $derived(occ.filter((o) => !o.all_day))

  // The all-day lane: all-day events over their days, dated tasks as chips.
  type LaneItem = { first: string; last: string; occ?: Occurrence; task?: Task }
  let lane = $derived.by(() => {
    const items: LaneItem[] = occ.filter((o) => o.all_day).map((o) => {
      const ds = daysOf(o)
      return { first: ds[0], last: ds[ds.length - 1], occ: o }
    })
    for (const [d, list] of dueBy) for (const tk of list) items.push({ first: d, last: d, task: tk })
    return laneBars(shown, items)
  })
  let laneRows = $derived(Math.max(1, ...lane.map((b) => b.row + 1)))

  function to(vw: View, d: Date): string {
    return href('calendar', vw, isoDate(d))
  }

  /** timeAt writes minutes from midnight as a time an event can end at (24:00 is 23:59). */
  const timeAt = (min: number) => hhmm(Math.min(min, 24 * 60 - 1))

  function newAt(d: Date, time = '', end = '') {
    go(href('event', 'new') + `?date=${isoDate(d)}${time ? '&time=' + time : ''}${end ? '&end=' + end : ''}`)
  }

  // Dragging on empty time makes a new event over that time; a click makes
  // one at the slot clicked.
  let draw: { day: string; a: number; b: number; moved: boolean } | null = $state(null)
  const minAt = (e: { clientY: number }, el: HTMLElement) => {
    const r = el.getBoundingClientRect()
    return Math.max(0, Math.min(24 * 60, ((e.clientY - r.top) / r.height) * 24 * 60))
  }

  function drawStart(e: PointerEvent, d: Date) {
    if (e.button !== 0 || e.target !== e.currentTarget) return
    const el = e.currentTarget as HTMLElement
    el.setPointerCapture(e.pointerId)
    const m = minAt(e, el)
    draw = { day: isoDate(d), a: m, b: m, moved: false }
  }

  function drawMove(e: PointerEvent) {
    if (!draw) return
    draw.b = minAt(e, e.currentTarget as HTMLElement)
    if (Math.abs(draw.b - draw.a) > 10) draw.moved = true
  }

  function drawEnd(d: Date) {
    if (!draw) return
    const done = draw
    draw = null
    if (!done.moved) return newAt(d, slotTime(done.a / (24 * 60)))
    const span = dragSpan(done.a, done.b)
    newAt(d, hhmm(span.from), timeAt(span.to))
  }

  // A task dragged from To schedule onto a day becomes an hour's time block
  // there: an event naming the task (decision 0103), in the task's list when
  // it takes events, else the default calendar.
  let drop: { day: string; at: number } | null = $state(null)

  function dropOver(e: DragEvent, d: Date) {
    if (!e.dataTransfer?.types.includes(moveType('task'))) return
    e.preventDefault()
    e.dataTransfer.dropEffect = 'copy'
    drop = { day: isoDate(d), at: snap(minAt(e, e.currentTarget as HTMLElement) - 15) }
  }

  async function dropTask(e: DragEvent, d: Date) {
    const at = drop?.at ?? 9 * 60
    drop = null
    const m = readMove(e.dataTransfer?.getData(moveType('task')) ?? '', 'task')
    if (!m) return
    e.preventDefault()
    const task = tasks.find((x) => x.id === m.ids[0])
    if (!task) return
    const cal = calendars.find((c) => c.slug === task.list)?.slug ?? ''
    const date = isoDate(d)
    await attempt(
      withCollection(
        (calendar) =>
          CalendarService.SaveEvent({
            id: '',
            calendar,
            summary: task.summary,
            location: '',
            all_day: false,
            start: { date, time: hhmm(at) },
            end: { date, time: timeAt(blockEnd(at)) },
            rrule: '',
            body: '',
            task: task.id,
          }),
        cal,
      ),
      t('calendar.blocked', { title: task.summary, time: hhmm(at) }),
    )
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

  const weekend = (d: Date) => d.getDay() === 0 || d.getDay() === 6

  let heading = $derived(
    view === 'week' ? upperFirst(day.toLocaleDateString(locale(), { month: 'long', year: 'numeric' })) : upperFirst(title(view, day, ws, locale())),
  )
  let nowShown = $derived(!win || (nowMin >= win.from && nowMin < win.to))
</script>

<svelte:window onkeydown={onKey} />

<div class="wrap" class:with-side={side} style:--side-w={app.columnWidths['calendar.side'] ? `${app.columnWidths['calendar.side']}px` : null}>
  {#if side}
    <aside class="side">
      <Splitter column="calendar.side" label={t('calendar.resize_side')} />
      <div class="side-scroll">
      <CalendarSide
        {day}
        {shown}
        {ws}
        {calendars}
        {hidden}
        {dueLayer}
        {counts}
        {dueCount}
        {next}
        {schedule}
        onpick={(d) => go(to(view, d))}
        onhide={hide}
        ondue={showDue}
        onmove={moveTo}
      />
      </div>
    </aside>
  {/if}
  <div class="cal">
    <header class="top">
      <h1>{heading}</h1>
      {#if view === 'week'}<span class="week">{t('calendar.week_n', { n: isoWeek(shown[0]) })}</span>{/if}
      <nav class="pager" aria-label={t('calendar.pages')}>
        <a class="icon-link" href={to(view, step(view, day, -1))} aria-label={t('calendar.previous')} title={t('calendar.previous')}><ChevronLeft size={18} /></a>
        <a class="today-btn" href={to(view, new Date())}>{t('calendar.today')}</a>
        <a class="icon-link" href={to(view, step(view, day, 1))} aria-label={t('calendar.next')} title={t('calendar.next')}><ChevronRight size={18} /></a>
      </nav>
      {#if ranged && (view === 'day' || view === 'week')}
        <button
          class="ghost-btn"
          class:active={wholeDay}
          aria-pressed={wholeDay}
          onclick={() => (wholeDay = !wholeDay)}
          title={wholeDay ? t('calendar.show_hours', { from: hhmm(hours.from), to: hhmm(hours.to) }) : t('calendar.show_whole_day')}
        >{app.mobile ? t('calendar.24h') : t('calendar.whole_day')}</button>
      {/if}
      <span class="spacer"></span>
      {#if !app.mobile && sel.ids.length}
        <SelectionBar count={sel.ids.length} collections={calendars} onmove={(c) => moveTo(sel.ids, c)} onclear={() => (sel = none)} />
      {/if}
      <Segmented
        label={t('calendar.views')}
        value={view}
        options={offered.map((x) => ({ id: x, label: upperFirst(tx(`calendar.view.${x}`)) }))}
        onchange={(x) => go(to(x as View, day))}
      />
      {#if !app.mobile}<IconButton icon={Search} label={t('nav.search_everything')} onclick={() => (app.searchOpen = true)} />{/if}
      <button class="primary with-icon" onclick={() => newAt(day)}><Plus size={16} />{app.mobile ? t('calendar.new') : t('calendar.new_event')}</button>
    </header>
    {#if app.mobile && calendars.length > 1}
      <div class="filters">
        <CollectionChips collections={calendars} active={only} kind="event" label={t('calendar.calendars')} onpick={(s) => (only = s)} onmove={moveTo} />
      </div>
    {/if}
    {#if error}<p class="error">{error}</p>{/if}

    {#if view === 'agenda'}
      <div class="agenda">
        {#each shown as d (d.getTime())}
          {@const list = onDay(d)}
          {#if list.length || sameDay(d, now)}
            <section>
              <h3 class:today={sameDay(d, now)}>
                <a href={to('day', d)}>{d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' })}</a>
              </h3>
              {#each list as o (o.id + o.start)}
                <a class="row-ev" class:block={!!o.task} style:--c={color(o)} href={href('event', o.id)} onclick={(e) => evClick(e, o)} ondragstart={(e) => evDrag(e, o)} draggable={!app.mobile} class:picked={sel.ids.includes(o.id)}>
                  <span class="when">{o.all_day ? t('common.all_day') : timeOf(o.start)}</span>
                  <span class="what">
                    {o.summary}
                    {#if o.location}<span class="muted small">{o.location}</span>{/if}
                  </span>
                </a>
              {:else}
                <p class="muted small">{t('calendar.nothing_today')}</p>
              {/each}
            </section>
          {/if}
        {/each}
        {#if !occ.length && !shown.some((d) => sameDay(d, now))}<p class="empty">{t('calendar.nothing_two_weeks')}</p>{/if}
      </div>
    {:else if view === 'month' && app.mobile}
      <div class="month dots">
        {#each weekdayNames(ws) as n (n)}<div class="dow">{n.slice(0, 1)}</div>{/each}
        {#each shown as d (d.getTime())}
          {@const list = onDay(d)}
          <a class="cell" class:other={d.getMonth() !== day.getMonth()} href={to('day', d)}>
            <span class="num" class:today={sameDay(d, now)}>{d.getDate()}</span>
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
          <div class="cell" class:other={d.getMonth() !== day.getMonth()} class:weekend={weekend(d)} ondblclick={() => newAt(d)}>
            <a class="num" class:today={sameDay(d, now)} href={to('day', d)}>{d.getDate()}</a>
            {#each onDay(d).slice(0, 4) as o (o.id + o.start)}
              <a class="ev" class:allday={o.all_day} class:block={!!o.task} style:--c={color(o)} href={href('event', o.id)} title={o.summary} onclick={(e) => evClick(e, o)} ondragstart={(e) => evDrag(e, o)} draggable={!app.mobile} class:picked={sel.ids.includes(o.id)}>
                {#if !o.all_day}<span class="muted">{timeOf(o.start)}</span>{/if}
                {o.summary}
              </a>
            {/each}
            {#if onDay(d).length > 4}<a class="more muted" href={to('day', d)}>{t('calendar.more', { n: onDay(d).length - 4 })}</a>{/if}
          </div>
        {/each}
      </div>
    {:else}
      <!-- Day headers: the date, today filled, what is due or late. -->
      <div class="days heads" style:--n={shown.length}>
        <div class="corner"></div>
        {#each shown as d (d.getTime())}
          {@const isToday = sameDay(d, now)}
          {@const due = dueBy.get(isoDate(d))?.length ?? 0}
          <a class="head" class:today={isToday} class:weekend={weekend(d)} href={to('day', d)}>
            <span class="dow">{d.toLocaleDateString(locale(), { weekday: 'short' })}</span>
            <span class="date"><span class="big">{d.getDate()}</span>
              {#if isToday && dueLayer && overdue}<span class="late">{t('calendar.overdue_n', { n: overdue })}</span>
              {:else if due}<span class="due">{t('calendar.due_n', { n: due })}</span>{/if}
            </span>
          </a>
        {/each}
      </div>
      <!-- The all-day lane: long events over their days, dated tasks as dashed chips. -->
      <div class="days lane" style:--n={shown.length} style:--rows={laneRows}>
        <div class="lane-label">{t('calendar.all_day')}</div>
        {#each shown as d, i (d.getTime())}
          <div class="lane-col" class:weekend={weekend(d)} class:today={sameDay(d, now)} style:grid-column={i + 2} style:grid-row="1 / span {laneRows}"></div>
        {/each}
        {#each lane as b (b.item.occ ? b.item.occ.id + b.item.occ.start : 'task-' + b.item.task?.id)}
          {#if b.item.occ}
            {@const o = b.item.occ}
            <a
              class="bar"
              class:cut-start={b.cutStart}
              class:cut-end={b.cutEnd}
              class:picked={sel.ids.includes(o.id)}
              style:--c={color(o)}
              style:grid-column="{b.col + 2} / span {b.span}"
              style:grid-row={b.row + 1}
              href={href('event', o.id)}
              onclick={(e) => evClick(e, o)}
              ondragstart={(e) => evDrag(e, o)}
              draggable={!app.mobile}
              title={o.summary}
            >
              <strong>{o.summary}</strong>
              {#if b.span > 1}<span class="muted">{parseDate(b.item.first).toLocaleDateString(locale(), { weekday: 'short' })} – {parseDate(b.item.last).toLocaleDateString(locale(), { weekday: 'short' })}</span>{/if}
            </a>
          {:else if b.item.task}
            {@const tk = b.item.task}
            <a class="chip-task" style:grid-column="{b.col + 2} / span 1" style:grid-row={b.row + 1} href={href('task', tk.id)} title={tk.due.time ? `${tk.due.time} ${tk.summary}` : tk.summary}>
              <TaskCheck done={tk.done} size={13} label={t('tasks.done_label', { title: tk.summary })} onclick={() => toggleTask(tk.id, tk.done)} />
              <span>{tk.summary}</span>
            </a>
          {/if}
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
              {#if nowShown && shown.some((d) => sameDay(d, now))}
                <span class="now-label" style:top="{(nowMin / 60) * hour}px">{hhmm(nowMin)}</span>
              {/if}
            </div>
            {#if nowShown && shown.some((d) => sameDay(d, now))}
              <div class="now-line" style:top="{(nowMin / 60) * hour}px" aria-hidden="true"></div>
            {/if}
            {#each shown as d (d.getTime())}
              {@const key = isoDate(d)}
              <!-- svelte-ignore a11y_no_static_element_interactions -->
              <div
                class="col"
                class:today={sameDay(d, now)}
                class:weekend={weekend(d)}
                onpointerdown={(e) => drawStart(e, d)}
                onpointermove={drawMove}
                onpointerup={() => drawEnd(d)}
                onpointercancel={() => (draw = null)}
                ondragover={(e) => dropOver(e, d)}
                ondragleave={(e) => !(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node) && (drop = null)}
                ondrop={(e) => dropTask(e, d)}
              >
                {#if sameDay(d, now) && nowShown}<span class="now-strong" style:top="{(nowMin / (24 * 60)) * 100}%" aria-hidden="true"></span>{/if}
                {#if win}
                  {@const out = beyond(d, timed, win.from, win.to)}
                  {#if out.before}
                    <button class="beyond before" style:top="{(win.from / 60) * hour}px" onclick={() => (wholeDay = true)} title={t('calendar.show_whole_day')}>
                      {t('calendar.earlier', { n: out.before })}
                    </button>
                  {/if}
                  {#if out.after}
                    <button class="beyond after" style:top="{(win.to / 60) * hour}px" onclick={() => (wholeDay = true)} title={t('calendar.show_whole_day')}>
                      {t('calendar.later', { n: out.after })}
                    </button>
                  {/if}
                {/if}
                {#each layoutDay(d, timed) as p (p.event.id + p.event.start)}
                  {@const box = win ? clip(p.top, p.height, win.from, win.to) : p}
                  {#if box.height > 0}
                    <a
                      class="ev timed"
                      class:block={!!p.event.task}
                      class:short={box.height * 24 * hour < 40}
                      style:--c={color(p.event)}
                      style:top="{box.top * 100}%"
                      style:height="{box.height * 100}%"
                      style:left="{(p.column / p.columns) * 100}%"
                      style:width="{100 / p.columns}%"
                      href={href('event', p.event.id)}
                      onclick={(e) => evClick(e, p.event)}
                      ondragstart={(e) => evDrag(e, p.event)}
                      draggable={!app.mobile}
                      class:picked={sel.ids.includes(p.event.id)}
                      title="{timeOf(p.event.start)}–{timeOf(p.event.end)} {p.event.summary}"
                    >
                      <strong>
                        {#if p.event.task}
                          {@const tk = p.event.task}
                          <TaskCheck done={tk.done} size={13} label={t('tasks.done_label', { title: tk.summary })} onclick={() => toggleTask(tk.id, tk.done)} />
                        {/if}
                        <span class:done={p.event.task?.done}>{p.event.summary}</span>
                      </strong>
                      <span class="t">{p.startsBefore ? '…' : timeOf(p.event.start)} – {p.endsAfter ? '…' : timeOf(p.event.end)}</span>
                      {#if p.event.task}<span class="muted">{t('calendar.time_block')}</span>
                      {:else if p.event.location}<span class="muted">{p.event.location}</span>{/if}
                    </a>
                  {/if}
                {/each}
                {#if draw && draw.moved && draw.day === key}
                  {@const s = dragSpan(draw.a, draw.b)}
                  <div class="ghost" style:top="{(s.from / (24 * 60)) * 100}%" style:height="{((s.to - s.from) / (24 * 60)) * 100}%">
                    <strong>{t('calendar.new_event')}</strong>
                    <span>{hhmm(s.from)} – {timeAt(s.to)}</span>
                  </div>
                {/if}
                {#if drop && drop.day === key}
                  <div class="ghost" style:top="{(drop.at / (24 * 60)) * 100}%" style:height="{((blockEnd(drop.at) - drop.at) / (24 * 60)) * 100}%">
                    <strong>{t('calendar.time_block')}</strong>
                    <span>{hhmm(drop.at)} – {timeAt(blockEnd(drop.at))}</span>
                  </div>
                {/if}
              </div>
            {/each}
          </div>
        </div>
      </div>
    {/if}
  </div>
</div>
{#if pop}<EventPopover occ={pop.occ} anchor={pop.anchor} {calendars} onclose={() => (pop = null)} />{/if}

<style>
  .wrap {
    height: 100%;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    /* One row the window's height: the hours and the side column scroll, not the page. */
    grid-template-rows: minmax(0, 1fr);
  }
  .wrap.with-side {
    grid-template-columns: var(--side-w, 17rem) minmax(0, 1fr);
  }
  /* The side column holds its splitter; its content scrolls inside it. */
  .side {
    position: relative;
    display: flex;
    min-height: 0;
    border-right: 1px solid var(--border);
    background: var(--bg-alt);
  }
  .side-scroll {
    flex: 1;
    min-width: 0;
    padding: 1rem 1.1rem 1.5rem;
    overflow-y: auto;
  }
  .cal {
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 1rem 1.5rem 0;
  }
  .top {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.6rem;
    margin-bottom: 0.9rem;
  }
  .top h1 {
    margin: 0;
  }
  .week {
    color: var(--fg-muted);
  }
  .pager {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    margin-left: 0.5rem;
  }
  .icon-link,
  .today-btn,
  .ghost-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 2rem;
    padding: 0 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    color: var(--fg);
    text-decoration: none;
    font-weight: 500;
  }
  .today-btn {
    padding: 0 0.85rem;
  }
  .icon-link:hover,
  .today-btn:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  .ghost-btn.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  button.with-icon {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .filters {
    display: flex;
    align-items: center;
    gap: 0.5rem 1rem;
    flex-wrap: wrap;
    margin-bottom: 0.75rem;
  }
  .picked {
    outline: 2px solid var(--accent);
    outline-offset: -1px;
  }
  .ev {
    display: block;
    font-size: var(--text-xs);
    padding: 0 0.3em;
    border-radius: var(--radius-sm);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--fg);
    border-left: 3px solid var(--c);
    background: color-mix(in srgb, var(--c) 14%, var(--panel));
    text-decoration: none;
  }
  .ev:hover {
    text-decoration: none;
    background: color-mix(in srgb, var(--c) 24%, var(--panel));
  }
  .ev.allday {
    background: color-mix(in srgb, var(--c) 30%, var(--panel));
  }
  /* A time block (decision 0103): dashed, in the task colours. */
  .ev.block,
  .row-ev.block {
    border: 1.5px dashed var(--warn);
    border-left-width: 1.5px;
    background: var(--warn-soft);
  }
  .done {
    text-decoration: line-through;
    color: var(--fg-muted);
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
    margin-bottom: 1rem;
  }
  .month .dow {
    font-size: var(--text-xs);
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--fg-muted);
    padding: 0.3rem 0.4rem;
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
  .cell.weekend {
    background: color-mix(in srgb, var(--bg-alt) 60%, transparent);
  }
  .cell.other {
    background: var(--bg-alt);
    color: var(--fg-faint);
  }
  .num {
    align-self: flex-end;
    font-size: var(--text-sm);
    color: var(--fg);
    padding: 0 0.4em;
    border-radius: 999px;
    text-decoration: none;
  }
  .num.today {
    background: var(--accent);
    color: var(--accent-fg);
  }
  .more {
    font-size: var(--text-xs);
  }

  .days {
    display: grid;
    grid-template-columns: 3.75rem repeat(var(--n), minmax(0, 1fr));
  }
  .heads .head {
    display: flex;
    flex-direction: column;
    gap: 0.1rem;
    padding: 0.4rem 0.6rem 0.5rem;
    color: var(--fg);
    text-decoration: none;
    min-width: 0;
  }
  .heads .head:hover .big {
    text-decoration: underline;
  }
  .head .dow {
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--fg-muted);
  }
  .head.today .dow {
    color: var(--accent);
  }
  .head .date {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-width: 0;
  }
  .big {
    font-size: 1.6rem;
    font-weight: 650;
    line-height: 1.2;
  }
  .head.today .big {
    padding: 0 0.4rem;
    border-radius: var(--radius);
    background: var(--accent);
    color: var(--accent-fg);
  }
  .late,
  .due {
    font-size: var(--text-xs);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .late {
    padding: 0.05rem 0.4rem;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
  }
  .due {
    margin-left: auto;
    color: var(--warn);
    font-weight: 600;
  }
  .head.weekend,
  .lane-col.weekend,
  .col.weekend {
    background-color: color-mix(in srgb, var(--bg-alt) 70%, transparent);
  }
  .head.today,
  .lane-col.today,
  .col.today {
    background-color: color-mix(in srgb, var(--accent) 6%, transparent);
  }

  /* The all-day lane. */
  .lane {
    grid-template-rows: repeat(var(--rows), minmax(1.75rem, auto));
    row-gap: 0.2rem;
    padding: 0.25rem 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
  }
  .lane-label {
    grid-column: 1;
    grid-row: 1;
    align-self: start;
    padding-top: 0.25rem;
    font-size: var(--text-xs);
    color: var(--fg-muted);
  }
  .lane-col {
    border-left: 1px solid var(--border);
    margin: -0.25rem 0;
  }
  .bar,
  .chip-task {
    position: relative;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
    margin: 0 0.25rem;
    padding: 0.15rem 0.5rem;
    border-radius: var(--radius-sm);
    font-size: var(--text-sm);
    white-space: nowrap;
    overflow: hidden;
    text-decoration: none;
    color: var(--fg);
  }
  .bar {
    border-left: 3px solid var(--c);
    background: color-mix(in srgb, var(--c) 18%, var(--panel));
  }
  .bar strong,
  .chip-task span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .bar.cut-start {
    border-left-style: dotted;
  }
  .bar.cut-end {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }
  .chip-task {
    gap: 0.35rem;
    border: 1.5px dashed var(--warn);
    background: var(--warn-soft);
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
    right: 0.5rem;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    font-variant-numeric: tabular-nums;
    transform: translateY(-0.6em);
  }
  /* The first hour shown sits at the window's top edge: its label goes below the line. */
  .hours > div.first {
    transform: translateY(0.1em);
  }
  .now-label {
    position: absolute;
    right: 0.25rem;
    z-index: 3;
    padding: 0.05rem 0.35rem;
    border-radius: var(--radius-sm);
    background: var(--danger);
    color: #fff;
    font-size: var(--text-xs);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    transform: translateY(-50%);
  }
  .now-line {
    position: absolute;
    left: 3.75rem;
    right: 0;
    z-index: 2;
    height: 0;
    border-top: 1px solid color-mix(in srgb, var(--danger) 55%, transparent);
    pointer-events: none;
  }
  .now-strong {
    position: absolute;
    left: 0;
    right: 0;
    z-index: 3;
    height: 0;
    border-top: 2px solid var(--danger);
    pointer-events: none;
  }
  .now-strong::before {
    content: '';
    position: absolute;
    left: -5px;
    top: -6px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--danger);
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
    touch-action: pan-y;
  }
  .timed {
    position: absolute;
    white-space: normal;
    display: flex;
    flex-direction: column;
    gap: 0.05rem;
    padding: 0.25rem 0.45rem;
    margin: 0 2px;
    border: 1px solid var(--panel);
    border-left: 3px solid var(--c);
    border-radius: var(--radius-sm);
    font-size: var(--text-sm);
    cursor: pointer;
    overflow: hidden;
  }
  .timed strong {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    min-width: 0;
  }
  .timed strong span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .timed .t {
    color: var(--fg-muted);
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
  }
  .timed.short {
    flex-direction: row;
    align-items: center;
    gap: 0.4rem;
    padding-block: 0;
  }
  .timed .muted {
    font-size: var(--text-xs);
  }
  .ghost {
    position: absolute;
    left: 2px;
    right: 2px;
    z-index: 4;
    display: flex;
    flex-direction: column;
    padding: 0.25rem 0.45rem;
    border: 1.5px dashed var(--accent);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--accent) 12%, var(--panel));
    color: var(--accent);
    font-size: var(--text-sm);
    pointer-events: none;
  }
  .ghost span {
    font-size: var(--text-xs);
    font-variant-numeric: tabular-nums;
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
  :global(html.mobile) .top h1 {
    flex-basis: 100%;
    font-size: 1.1rem;
  }
  :global(html.mobile) .days {
    grid-template-columns: 3rem repeat(var(--n), minmax(0, 1fr));
  }
  :global(html.mobile) .now-line {
    left: 3rem;
  }
</style>
