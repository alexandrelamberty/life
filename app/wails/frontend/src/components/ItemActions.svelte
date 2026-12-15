<script lang="ts">
  // The actions on the items selected in a list (decision 0082): shown while
  // something is selected, compact so showing it moves nothing. Escape on
  // the list clears the selection.
  import type { Collection } from '../lib/api'

  let {
    count,
    categorized,
    notebooks,
    onaction,
    onclear,
  }: {
    count: number
    /** The type has categories. */
    categorized: boolean
    notebooks: Collection[]
    /** category, nocategory, notebook:<slug>, tag, untag, pin, unpin, archive, unarchive, delete */
    onaction: (action: string) => void
    onclear: () => void
  } = $props()

  function pick(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement
    const v = sel.value
    sel.value = ''
    if (v) onaction(v)
  }
</script>

{#if count > 0}
  <div class="selection" role="status">
    <strong>{count} selected</strong>
    <select onchange={pick} aria-label="Actions on the selection">
      <option value="">Actions…</option>
      {#if categorized}
        <option value="category">Move to category…</option>
        <option value="nocategory">Remove from its category</option>
      {/if}
      {#if notebooks.length > 1}
        <optgroup label="Move to notebook">
          {#each notebooks as n (n.slug)}<option value="notebook:{n.slug}">{n.name || n.slug}</option>{/each}
        </optgroup>
      {/if}
      <option value="tag">Add a tag…</option>
      <option value="untag">Remove a tag…</option>
      <option value="pin">Pin</option>
      <option value="unpin">Unpin</option>
      <option value="archive">Archive</option>
      <option value="unarchive">Unarchive</option>
      <option value="delete">Delete…</option>
    </select>
    <span class="spacer"></span>
    <button onclick={onclear} title="Clear the selection (Escape)">Clear</button>
  </div>
{/if}

<style>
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
    min-width: 0;
  }
  .selection button {
    border-left: 1px solid var(--border);
    border-radius: 0;
  }
  .spacer {
    flex: 1;
  }
</style>
