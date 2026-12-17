<script lang="ts">
  // The actions on the items selected in a list (decision 0082): shown while
  // something is selected, compact so showing it moves nothing. Escape on
  // the list clears the selection.
  import { t } from '../lib/i18n.svelte'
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
    <select onchange={pick} aria-label={t('selection.actions')}>
      <option value="">{t('selection.actions.placeholder')}</option>
      {#if categorized}
        <option value="category">{t('items.menu.move_category')}</option>
        <option value="nocategory">{t('items.menu.remove_category')}</option>
      {/if}
      {#if notebooks.length > 1}
        <optgroup label={t('selection.move_to_notebook')}>
          {#each notebooks as n (n.slug)}<option value="notebook:{n.slug}">{n.name || n.slug}</option>{/each}
        </optgroup>
      {/if}
      <option value="tag">{t('items.menu.add_tag')}</option>
      <option value="untag">{t('items.menu.remove_tag')}</option>
      <option value="pin">{t('items.menu.pin')}</option>
      <option value="unpin">{t('items.menu.unpin')}</option>
      <option value="archive">{t('items.menu.archive')}</option>
      <option value="unarchive">{t('items.menu.unarchive')}</option>
      <option value="delete">{t('items.menu.delete')}</option>
    </select>
    <span class="spacer"></span>
    <button onclick={onclear} title={t('selection.clear.title')}>{t('selection.clear')}</button>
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
    background-color: transparent;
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
