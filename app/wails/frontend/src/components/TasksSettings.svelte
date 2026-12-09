<script lang="ts">
  // Settings → Tasks: the task lists shown as columns of the Tasks board, in
  // order (decision 0043). A device setting: other devices keep their own.
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import { TaskService, message, type Collection } from '../lib/api'
  import { choices, chosenIDs, moved, type ColumnChoice } from '../lib/board'
  import { href } from '../lib/route'
  import { app, attempt } from '../lib/state.svelte'

  let rows: ColumnChoice[] = $state([])
  let chosen = $state(false)
  let error = $state('')

  $effect(() => {
    void app.version
    Promise.all([TaskService.Lists(), TaskService.Columns()])
      .then(([all, cols]) => {
        rows = choices(all ?? [], cols?.columns ?? [])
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

  function toggle(i: number, on: boolean) {
    store(rows.map((r, j) => (j === i ? { ...r, on } : r)))
  }

  function dot(l: Collection): string {
    return l.color ? `background: ${l.color}` : ''
  }
</script>

<p class="muted">
  The task lists shown as columns on the <a href={href('tasks')}>Tasks</a> board, from left to right. Drag a task
  to another column to move it to that list. This choice is kept on this device only.
</p>
{#if error}<p class="error">{error}</p>{/if}
{#if rows.length === 0 && !error}
  <p class="muted">No task lists yet: create a calendar that takes tasks in Collections.</p>
{:else}
  <ul class="columns">
    {#each rows as r, i (r.list.id)}
      <li class:off={!r.on}>
        <label class="radio">
          <input type="checkbox" checked={r.on} onchange={(e) => toggle(i, e.currentTarget.checked)} />
          <span class="dot" style={dot(r.list)}></span>
          {r.list.name}
          {#if r.list.slug !== r.list.name.toLowerCase()}<span class="muted">{r.list.slug}</span>{/if}
        </label>
        <span class="spacer"></span>
        {#if r.on}
          <button class="icon" title="Up: further left" aria-label="Move {r.list.name} up" disabled={i === 0} onclick={() => store(moved(rows, i, -1))}>
            <ArrowUp size={16} />
          </button>
          <button
            class="icon"
            title="Down: further right"
            aria-label="Move {r.list.name} down"
            disabled={!rows[i + 1]?.on}
            onclick={() => store(moved(rows, i, 1))}
          >
            <ArrowDown size={16} />
          </button>
        {/if}
      </li>
    {/each}
  </ul>
  <p class="muted small">
    {#if chosen}
      Showing the lists ticked above.
      <button class="link" onclick={() => store(rows.map((r) => ({ ...r, on: false })))}>Show every list</button>
    {:else}
      Nothing chosen: the board shows every task list, by name.
    {/if}
  </p>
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
</style>
