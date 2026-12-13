<script lang="ts">
  // Settings → Tasks: the task lists shown as columns of the Tasks board, in
  // order (decision 0043), and the shopping lists of Today (decision 0066).
  // Device settings: other devices keep their own.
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
          <button class="icon" title="Up: {up}" aria-label="Move {r.list.name} up" disabled={i === 0} onclick={() => save(moved(rs, i, -1))}>
            <ArrowUp size={16} />
          </button>
          <button class="icon" title="Down: {down}" aria-label="Move {r.list.name} down" disabled={!rs[i + 1]?.on} onclick={() => save(moved(rs, i, 1))}>
            <ArrowDown size={16} />
          </button>
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

<p class="muted">
  The task lists shown as columns on the <a href={href('tasks')}>Tasks</a> board, from left to right. Drag a task
  to another column to move it to that list. This choice is kept on this device only.
</p>
{#if error}<p class="error">{error}</p>{/if}
{#if rows.length === 0 && !error}
  <p class="muted">No task lists yet: create a calendar that takes tasks in Collections.</p>
{:else}
  {@render chooser(rows, store, 'further left', 'further right')}
  <p class="muted small">
    {#if chosen}
      Showing the lists ticked above.
      <button class="link" onclick={() => store(rows.map((r) => ({ ...r, on: false })))}>Show every list</button>
    {:else}
      Nothing chosen: the board shows every task list but the shopping lists, by name.
    {/if}
  </p>
{/if}

<h3>Shopping lists on Today</h3>
<p class="muted">
  Task lists shown on <a href={href('today')}>Today</a> as shopping lists, a tab each: type what to buy, tick it off
  in the shop. They are left out of Today's tasks and of the board unless you choose them as columns. “New shopping
  list” on Today creates one. This choice is kept on this device only.
</p>
{#if shopRows.length}
  {@render chooser(shopRows, storeShopping, 'first tab', 'later tab')}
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
