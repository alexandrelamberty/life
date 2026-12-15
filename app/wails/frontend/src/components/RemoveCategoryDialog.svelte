<script lang="ts">
  // Asks where the items of a category go when it is removed (decision
  // 0081): the category above it, or none. No item is deleted.
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { parentOf } from '../lib/categorytree'

  let {
    path,
    count,
    noun,
    onanswer,
  }: { path: string; count: number; noun: string; onanswer: (to: string | null) => void } = $props()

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
  <h2 id="rm-title">Remove “{path}”?</h2>
  {#if count === 0}
    <p class="muted">It holds no {noun}s; its lower levels, if any, move up.</p>
  {:else}
    <p class="muted">No {noun} is deleted. Its {count === 1 ? noun : `${count} ${noun}s`} and its lower levels go to:</p>
    {#if parent}
      <label><input type="radio" bind:group={to} value="parent" /> {parent} <span class="muted">(the category above)</span></label>
    {/if}
    <label><input type="radio" bind:group={to} value="none" /> No category</label>
  {/if}
  <div class="row actions">
    <button onclick={() => onanswer(null)}>Cancel</button>
    <button class="primary" bind:this={removeButton} onclick={answer}>Remove</button>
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
