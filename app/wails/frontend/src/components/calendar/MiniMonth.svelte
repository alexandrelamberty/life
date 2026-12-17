<script lang="ts">
  // The mini month beside the calendar (decision 0103): the days shown
  // highlighted, a dot under each busy day, today filled; a click on a day
  // shows it, the arrows page the months without moving the view.
  import { locale, t, upperFirst } from '../../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import IconButton from '../IconButton.svelte'
  import { CalendarService } from '../../lib/api'
  import { busyDays } from '../../lib/calweek'
  import { addDays, isoDate, monthGrid, sameDay, weekdayNames, type WeekStart } from '../../lib/dates'
  import { app } from '../../lib/state.svelte'

  let {
    day,
    shown,
    hidden,
    ws,
    onpick,
  }: {
    /** the day the view shows: the month starts there */
    day: Date
    /** the days the view shows, highlighted */
    shown: Date[]
    /** calendars hidden: their events make no dot */
    hidden: string[]
    ws: WeekStart
    onpick: (d: Date) => void
  } = $props()

  let cursor = $state(new Date())
  $effect(() => {
    cursor = new Date(day.getFullYear(), day.getMonth(), 1)
  })

  let grid = $derived(monthGrid(cursor.getFullYear(), cursor.getMonth(), ws))
  let busy = $state(new Set<string>())
  $effect(() => {
    void app.version
    const g = grid
    const hide = hidden
    CalendarService.Agenda(isoDate(g[0]), isoDate(addDays(g[g.length - 1], 1)), [])
      .then((v) => (busy = busyDays((v ?? []).filter((o) => !hide.includes(o.calendar)))))
      .catch(() => (busy = new Set()))
  })

  let keys = $derived(new Set(shown.map(isoDate)))
  const today = new Date()
  const page = (n: number) => (cursor = new Date(cursor.getFullYear(), cursor.getMonth() + n, 1))
</script>

<div class="mini">
  <header>
    <h2>{upperFirst(cursor.toLocaleDateString(locale(), { month: 'long', year: 'numeric' }))}</h2>
    <IconButton flat size={15} icon={ChevronLeft} label={t('calendar.previous_month')} onclick={() => page(-1)} />
    <IconButton flat size={15} icon={ChevronRight} label={t('calendar.next_month')} onclick={() => page(1)} />
  </header>
  <div class="grid" role="grid" aria-label={t('calendar.mini')}>
    {#each weekdayNames(ws) as n (n)}<span class="dow" aria-hidden="true">{n.slice(0, 1)}</span>{/each}
    {#each grid as d (d.getTime())}
      {@const k = isoDate(d)}
      <button
        type="button"
        class="d"
        class:other={d.getMonth() !== cursor.getMonth()}
        class:in={keys.has(k)}
        class:today={sameDay(d, today)}
        aria-current={sameDay(d, today) ? 'date' : undefined}
        aria-label={d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' })}
        onclick={() => onpick(d)}
      >
        <span class="n">{d.getDate()}</span>
        {#if busy.has(k)}<span class="dot" aria-hidden="true"></span>{/if}
      </button>
    {/each}
  </div>
</div>

<style>
  header {
    display: flex;
    align-items: center;
    gap: 0.1rem;
    margin-bottom: 0.4rem;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: var(--text-md, 1rem);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    row-gap: 0.1rem;
  }
  .dow {
    text-align: center;
    font-size: var(--text-xs);
    color: var(--fg-muted);
    padding-bottom: 0.2rem;
  }
  .d {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    height: 1.9rem;
    padding: 0;
    border: none;
    border-radius: 0;
    background: none;
    font-weight: 400;
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    color: var(--fg);
  }
  .d:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .d.other {
    color: var(--fg-faint);
  }
  .d.in {
    background: var(--accent-soft);
  }
  .grid > .d.in:nth-child(7n + 1) {
    border-radius: var(--radius) 0 0 var(--radius);
  }
  .grid > .d.in:nth-child(7n) {
    border-radius: 0 var(--radius) var(--radius) 0;
  }
  .n {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1.55rem;
    height: 1.55rem;
    border-radius: 50%;
  }
  .today .n {
    background: var(--accent);
    color: var(--accent-fg);
    font-weight: 600;
  }
  .dot {
    position: absolute;
    bottom: 0.05rem;
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--accent);
  }
</style>
