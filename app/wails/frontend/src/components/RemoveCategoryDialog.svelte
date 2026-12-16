<script lang="ts">
  // Asks where the items of a category go when it is removed (decision
  // 0081): the category above it, or none. No item is deleted.
  import { t, tx, typesName } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { parentOf } from '../lib/categorytree'

  let {
    path,
    count,
    kind,
    onanswer,
  }: { path: string; count: number; kind: string; onanswer: (to: string | null) => void } = $props()

  let parent = $derived(parentOf(path))
  // svelte-ignore state_referenced_locally
  let to = $state(parentOf(path) ? 'parent' : 'none')
  let removeButton: HTMLButtonElement | undefined = $state()

  onMount(() => removeButton?.focus())

  function answer() {
    onanswer(to === 'parent' ? parent : '')
  }
</script>

<Dialog labelledby="rm-title" onclose={() => onanswer(null)}>
  <h2 id="rm-title">{t('categories.remove.title', { path })}</h2>
  {#if count === 0}
    <p class="muted">{t('categories.remove.empty', { items: typesName(kind).toLowerCase() })}</p>
  {:else}
    <p class="muted">{t('categories.remove.where', { count: tx(`count.${kind}`, { n: count }) })}</p>
    {#if parent}
      <label><input type="radio" bind:group={to} value="parent" /> {parent} <span class="muted">{t('categories.remove.parent')}</span></label>
    {/if}
    <label><input type="radio" bind:group={to} value="none" /> {t('categories.none')}</label>
  {/if}
  <div class="row actions">
    <button onclick={() => onanswer(null)}>{t('common.cancel')}</button>
    <button class="primary" bind:this={removeButton} onclick={answer}>{t('common.remove')}</button>
  </div>
</Dialog>

<style>
  label {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin: 0.3rem 0;
  }
</style>
