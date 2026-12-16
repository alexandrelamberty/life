<script lang="ts">
  // The phone's bottom tabs (section 12): Today, Items, Calendar, Tasks,
  // Search (the search palette) and More (a sheet with the rest).
  import { t as tr } from '../lib/i18n.svelte'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Layers from '@lucide/svelte/icons/layers'
  import Search from '@lucide/svelte/icons/search'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import Sun from '@lucide/svelte/icons/sun'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'
  import { tabFor, tabs, type Tab } from '../lib/tabs'

  const icons: Record<Tab, typeof Sun> = {
    today: Sun,
    items: Layers,
    calendar: CalendarDays,
    tasks: SquareCheck,
    search: Search,
    more: Ellipsis,
  }

  let current = $derived(app.searchOpen ? 'search' : app.moreOpen ? 'more' : tabFor(app.route.name, app.editFrom))
  let attention = $derived((app.status?.open_conflicts ?? 0) + (app.status?.rejected?.length ?? 0) > 0)

  function open(t: Tab, e: MouseEvent) {
    if (t === 'search' || t === 'more') e.preventDefault()
    app.searchOpen = t === 'search'
    app.moreOpen = t === 'more'
  }
</script>

<nav class="tabs" aria-label={tr('nav.tabs')}>
  {#each tabs as t (t.tab)}
    {@const Icon = icons[t.tab]}
    <a
      href={t.tab === 'search' || t.tab === 'more' ? '#' : href(t.tab)}
      class:active={current === t.tab}
      aria-current={current === t.tab ? 'page' : undefined}
      onclick={(e) => open(t.tab, e)}
    >
      <span class="icon">
        <Icon size={22} />
        {#if t.tab === 'more' && attention}<span class="dot"></span>{/if}
      </span>
      <span class="label">{t.label()}</span>
    </a>
  {/each}
</nav>

<style>
  .tabs {
    display: grid;
    grid-template-columns: repeat(6, 1fr);
    background: var(--panel);
    border-top: 1px solid var(--border);
    padding-bottom: var(--safe-bottom, 0px);
  }
  a {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.1rem;
    padding: 0.45rem 0 0.35rem;
    color: var(--fg-muted);
    font-size: 0.7rem;
  }
  a:hover {
    text-decoration: none;
  }
  a.active {
    color: var(--accent);
  }
  .icon {
    position: relative;
    display: flex;
  }
  .dot {
    position: absolute;
    top: -2px;
    right: -4px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--danger);
  }
</style>
