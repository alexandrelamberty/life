<script lang="ts">
  // What is selected on a screen, and Move to… (decision 0079). Shown while
  // something is selected; Escape on the screen clears it.
  import type { Collection } from '../lib/api'

  let {
    count,
    collections,
    onmove,
    onclear,
  }: {
    count: number
    /** Where the selection may move. */
    collections: Collection[]
    onmove: (to: Collection) => void
    onclear: () => void
  } = $props()

  function pick(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement
    const c = collections.find((x) => x.slug === sel.value)
    sel.value = ''
    if (c) onmove(c)
  }
</script>

{#if count > 0}
  <div class="selection" role="status">
    <strong>{count} selected</strong>
    {#if collections.length > 1}
      <select onchange={pick} aria-label="Move the selection to">
        <option value="">Move to…</option>
        {#each collections as c (c.slug)}<option value={c.slug}>{c.name || c.slug}</option>{/each}
      </select>
    {/if}
    <span class="spacer"></span>
    <button onclick={onclear} title="Clear the selection (Escape)">Clear</button>
  </div>
{/if}

<style>
  /* Compact, no taller than a toolbar button: showing it moves nothing. */
  .selection {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0 0 0 0.6rem;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--bg-alt);
    font-size: 0.9em;
  }
  .selection select,
  .selection button {
    padding-block: 0.15em;
    border: none;
    background: transparent;
  }
  .selection button {
    border-left: 1px solid var(--border);
    border-radius: 0;
  }
  .spacer {
    flex: 1;
  }
</style>
