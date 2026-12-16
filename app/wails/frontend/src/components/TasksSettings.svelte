<script lang="ts">
  // Settings → Tasks: the task lists shown as columns of the Tasks board, in
  // order (decision 0043), and the shopping lists of Today (decision 0066).
  // Device settings: other devices keep their own.
  import { t } from '../lib/i18n.svelte'
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import { TaskService, message, type Collection } from '../lib/api'
  import { choices, chosenIDs, moved, type ColumnChoice } from '../lib/board'
  import { href } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'

  let rows: ColumnChoice[] = $state([])
  let shopRows: ColumnChoice[] = $state([])
  let chosen = $state(false)
  let error = $state('')

  $effect(() => {
    void app.version
    Promise.all([TaskService.Lists(), TaskService.Columns(), TaskService.ShoppingLists()])
      .then(([all, cols, shop]) => {
        rows = choices(all ?? [], cols?.columns ?? [])
        shopRows = choices(all ?? [], shop ?? [])
        chosen = !!cols?.chosen
        error = ''
      })
      .catch((e) => (error = message(e)))
  })

  /** store saves the rows as they are now; none turned on shows them all. */
  async function store(next: ColumnChoice[]) {
    rows = next
    const cols = await attempt(TaskService.SetColumns(chosenIDs(next)))
    if (cols) chosen = cols.chosen
  }

  /** storeShopping saves the shopping lists; none turned on: no shopping lists. */
  async function storeShopping(next: ColumnChoice[]) {
    shopRows = next
    await attempt(TaskService.SetShoppingLists(chosenIDs(next)))
  }

  function dot(l: Collection): string {
    return l.color ? `background: ${l.color}` : ''
  }
</script>

{#snippet chooser(rs: ColumnChoice[], save: (next: ColumnChoice[]) => unknown, up: string, down: string)}
  <ul class="columns">
    {#each rs as r, i (r.list.id)}
      <li class:off={!r.on}>
        <label class="radio">
          <input type="checkbox" checked={r.on} onchange={(e) => save(rs.map((x, j) => (j === i ? { ...x, on: e.currentTarget.checked } : x)))} />
          <span class="dot" style={dot(r.list)}></span>
          {r.list.name}
          {#if r.list.slug !== r.list.name.toLowerCase()}<span class="muted">{r.list.slug}</span>{/if}
        </label>
        <span class="spacer"></span>
        {#if r.on}
          <button class="icon" title={t('tasks.settings.up', { where: up })} aria-label={t('tasks.settings.move_up', { list: r.list.name })} disabled={i === 0} onclick={() => save(moved(rs, i, -1))}>
            <ArrowUp size={16} />
          </button>
          <button class="icon" title={t('tasks.settings.down', { where: down })} aria-label={t('tasks.settings.move_down', { list: r.list.name })} disabled={!rs[i + 1]?.on} onclick={() => save(moved(rs, i, 1))}>
            <ArrowDown size={16} />
          </button>
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

<p class="muted">
  {@html t('tasks.settings.columns.help', { link: `<a href="${href('tasks')}">${t('tasks.title')}</a>` })}
</p>
{#if error}<p class="error">{error}</p>{/if}
{#if rows.length === 0 && !error}
  <p class="muted">{t('tasks.settings.no_lists')}</p>
{:else}
  {@render chooser(rows, store, t('tasks.settings.further_left'), t('tasks.settings.further_right'))}
  <p class="muted small">
    {#if chosen}
      {t('tasks.settings.showing')}
      <button class="link" onclick={() => store(rows.map((r) => ({ ...r, on: false })))}>{t('tasks.settings.show_every')}</button>
    {:else}
      {t('tasks.settings.nothing')}
    {/if}
  </p>
{/if}

<h3>{t('tasks.settings.shopping')}</h3>
<p class="muted">
  {@html t('tasks.settings.shopping.help', { link: `<a href="${href('today')}">${t('nav.today')}</a>` })}
</p>
{#if shopRows.length}
  {@render chooser(shopRows, storeShopping, t('tasks.settings.first_tab'), t('tasks.settings.later_tab'))}
{/if}

<style>
  .columns {
    list-style: none;
    margin: 0.75rem 0;
    padding: 0;
    max-width: 32rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .columns li {
    display: flex;
    align-items: center;
    gap: 0.25rem;
    padding: 0.35rem 0.6rem;
  }
  .columns li + li {
    border-top: 1px solid var(--border);
  }
  .columns li.off {
    color: var(--fg-muted);
  }
  .columns label {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .dot {
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 50%;
    background: var(--fg-muted);
  }
  button.icon {
    display: inline-flex;
    padding: 0.25rem;
  }
  button.link {
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    cursor: pointer;
  }
  .small {
    font-size: 0.85em;
  }
  h3 {
    margin: 1.5rem 0 0.25rem;
  }
</style>
