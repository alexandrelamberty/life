<script lang="ts">
  // "Which calendar for tasks?": shown by withCollection when several
  // collections fit and none is the default (decision 0033).
  import { t, tx } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  // i18n: collections.which.*
  // i18n: collections.use_for.*
  import Dialog from './Dialog.svelte'
  import { app, type Chooser } from '../lib/state.svelte'

  let { chooser }: { chooser: Chooser } = $props()

  const req = $derived(chooser.request)
  let picked = $state(0)
  let makeDefault = $state(true)
  let first: HTMLButtonElement | undefined = $state()

  onMount(() => first?.focus())

  function answer(ok: boolean) {
    const c = req.candidates[picked]
    chooser.answer(ok && c ? { collection: c, makeDefault } : null)
    app.chooser = null
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter') answer(true)
    else if (e.key === 'ArrowDown') picked = Math.min(picked + 1, req.candidates.length - 1)
    else if (e.key === 'ArrowUp') picked = Math.max(picked - 1, 0)
    else return
    e.preventDefault()
  }
</script>

<Dialog labelledby="choose-title" onclose={() => answer(false)} onkey={keys}>
  <h2 id="choose-title">{tx(`collections.which.${req.purpose}`)}</h2>
  <p class="muted">{t('collections.several')}</p>
  <ul>
    {#each req.candidates as c, i (c.id)}
      <li>
        <button class="choice" class:selected={i === picked} onclick={() => (picked = i)} ondblclick={() => answer(true)}>
          {#if c.color}<span class="swatch" style:background={c.color}></span>{/if}
          <span>{c.name}</span>
          {#if c.name !== c.slug}<span class="muted">{c.slug}</span>{/if}
        </button>
      </li>
    {/each}
  </ul>
  <label class="check">
    <input type="checkbox" bind:checked={makeDefault} />
    {tx(`collections.use_for.${req.purpose}`)}
  </label>
  <div class="row actions">
    <button onclick={() => answer(false)}>{t('common.cancel')}</button>
    <button class="primary" bind:this={first} onclick={() => answer(true)}>{t('collections.use_it')}</button>
  </div>
</Dialog>

<style>
  p {
    margin: 0 0 0.75rem;
  }
  ul {
    list-style: none;
    margin: 0 0 0.75rem;
    padding: 0;
    max-height: 40vh;
    overflow-y: auto;
  }
  .choice {
    width: 100%;
    display: flex;
    gap: 0.5rem;
    align-items: center;
    text-align: left;
    border: 1px solid transparent;
    background: none;
  }
  .choice.selected {
    border-color: var(--accent);
    background: var(--bg-hover);
  }
  .swatch {
    width: 0.7rem;
    height: 0.7rem;
    border-radius: 50%;
    flex: none;
  }
  .check {
    display: flex;
    flex-direction: row;
    gap: 0.4rem;
    align-items: center;
    color: var(--fg);
  }
</style>
