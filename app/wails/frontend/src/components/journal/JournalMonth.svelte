<script lang="ts">
  // The journal's month (decision 0101): days with an entry filled, today
  // ringed, the day shown marked; a click opens a day (or starts its entry),
  // the arrows page the months without leaving the day.
  import { locale, t, upperFirst } from '../../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import IconButton from '../IconButton.svelte'
  import { isoDate, monthGrid, parseDate, weekdayNames, type WeekStart } from '../../lib/dates'
  import { href } from '../../lib/route'

  let { day, today, filled, ws }: { day: string; today: string; filled: Set<string>; ws: WeekStart } = $props()

  let cursor = $state(new Date())
  $effect(() => {
    const d = parseDate(day)
    cursor = new Date(d.getFullYear(), d.getMonth(), 1)
  })
  let grid = $derived(monthGrid(cursor.getFullYear(), cursor.getMonth(), ws))
  let title = $derived(upperFirst(cursor.toLocaleDateString(locale(), { month: 'long', year: 'numeric' })))

  const page = (n: number) => (cursor = new Date(cursor.getFullYear(), cursor.getMonth() + n, 1))
  const long = (d: Date) => d.toLocaleDateString(locale(), { weekday: 'long', day: 'numeric', month: 'long' })
</script>

<section class="month" aria-label={title}>
  <header>
    <h2>{title}</h2>
    <IconButton flat size={16} icon={ChevronLeft} label={t('journal.month.previous')} onclick={() => page(-1)} />
    <IconButton flat size={16} icon={ChevronRight} label={t('journal.month.next')} onclick={() => page(1)} />
  </header>
  <div class="grid" role="grid">
    {#each weekdayNames(ws) as w (w)}<span class="wd" aria-hidden="true">{w.slice(0, 1).toUpperCase()}</span>{/each}
    {#each grid as d (d.getTime())}
      {@const iso = isoDate(d)}
      <a
        href={href('journal', iso)}
        class:out={d.getMonth() !== cursor.getMonth()}
        class:has={filled.has(iso)}
        class:today={iso === today}
        class:shown={iso === day}
        aria-current={iso === day ? 'date' : undefined}
        aria-label={filled.has(iso) ? t('journal.month.has', { date: long(d) }) : long(d)}>{d.getDate()}</a
      >
    {/each}
  </div>
</section>

<style>
  header {
    display: flex;
    align-items: center;
    gap: 0.1rem;
    margin-bottom: 0.5rem;
  }
  h2 {
    flex: 1;
    margin: 0;
    font-size: var(--text-md);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 0.15rem 0;
    justify-items: center;
  }
  .wd {
    padding: 0.2rem 0;
    color: var(--fg-faint);
    font-size: var(--text-xs);
    font-weight: 600;
  }
  a {
    display: grid;
    width: 1.9rem;
    height: 1.9rem;
    place-items: center;
    border-radius: 50%;
    color: var(--fg);
    font-size: var(--text-sm);
    text-decoration: none;
  }
  a:hover {
    background: var(--bg-hover);
  }
  a.out {
    color: var(--fg-faint);
  }
  a.has {
    background: var(--accent);
    color: var(--accent-fg);
    font-weight: 600;
  }
  a.today {
    box-shadow: inset 0 0 0 1.5px var(--accent);
    color: var(--accent);
    font-weight: 600;
  }
  a.today.has {
    color: var(--accent-fg);
    box-shadow:
      inset 0 0 0 1.5px var(--accent),
      inset 0 0 0 3px var(--panel);
  }
  a.shown:not(.has) {
    background: var(--accent-soft);
  }
  a.shown.has {
    outline: 2px solid var(--accent-soft);
    outline-offset: 1px;
  }
  :global(html.mobile) a {
    width: 2.4rem;
    height: 2.4rem;
  }
</style>
