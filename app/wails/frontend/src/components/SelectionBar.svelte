<script lang="ts">
  // What is selected on a screen, and Move to… (decision 0079). Shown while
  // something is selected; Escape on the screen clears it. Files (decision
  // 0086) moves into a folder: onchoose opens its chooser instead of a list.
  import { t } from '../lib/i18n.svelte'
  import type { Collection } from '../lib/api'

  let {
    count,
    collections = [],
    onmove,
    onchoose,
    onclear,
  }: {
    count: number
    /** Where the selection may move. */
    collections?: Collection[]
    onmove?: (to: Collection) => void
    /** Move to… asks where (a folder): a button instead of the list of collections */
    onchoose?: () => void
    onclear: () => void
  } = $props()

  function pick(e: Event) {
    const sel = e.currentTarget as HTMLSelectElement
    const c = collections.find((x) => x.slug === sel.value)
    sel.value = ''
    if (c) onmove?.(c)
  }
</script>

{#if count > 0}
  <div class="selection" role="status">
    <strong>{count} selected</strong>
    {#if onchoose}
      <button onclick={onchoose}>{t('common.move_to')}</button>
    {:else if collections.length > 1}
      <select onchange={pick} aria-label={t('selection.move_to.label')}>
        <option value="">{t('common.move_to')}</option>
        {#each collections as c (c.slug)}<option value={c.slug}>{c.name || c.slug}</option>{/each}
      </select>
    {/if}
    <span class="spacer"></span>
    <button onclick={onclear} title={t('selection.clear.title')}>{t('selection.clear')}</button>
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
    background-color: transparent;
  }
  .selection button {
    border-left: 1px solid var(--border);
    border-radius: 0;
  }
  .spacer {
    flex: 1;
  }
</style>
