<script lang="ts">
  // Asks for a name: a new folder, or a file's new name (Files, decision
  // 0076). Enter saves, Escape cancels; the name is checked as it is typed.
  import { t } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { validFileName } from '../lib/files'

  let {
    title,
    value = '',
    action,
    onanswer,
  }: { title: string; value?: string; action: string; onanswer: (name: string | null) => void } = $props()

  // svelte-ignore state_referenced_locally
  let name = $state(value)
  let input: HTMLInputElement | undefined = $state()
  let ok = $derived(validFileName(name) && name.trim() !== value)

  onMount(() => {
    if (!input) return
    input.focus()
    // Select the name without its extension, as file managers do.
    const dot = value.lastIndexOf('.')
    input.setSelectionRange(0, dot > 0 ? dot : value.length)
  })

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (ok) onanswer(name.trim())
  }
</script>

<Dialog labelledby="name-title" onclose={() => onanswer(null)} onkey={keys}>
  <h2 id="name-title">{title}</h2>
  <input bind:this={input} bind:value={name} aria-label={t('common.name')} spellcheck="false" />
  {#if name.trim() && !validFileName(name)}<p class="error small">{t('files.name.invalid')}</p>{/if}
  <div class="row actions">
    <button onclick={() => onanswer(null)}>{t('common.cancel')}</button>
    <button class="primary" disabled={!ok} onclick={() => onanswer(name.trim())}>{action}</button>
  </div>
</Dialog>

<style>
  input {
    width: 100%;
    margin-top: 0.5rem;
  }
  .small {
    font-size: 0.85em;
    margin: 0.4rem 0 0;
  }
</style>
