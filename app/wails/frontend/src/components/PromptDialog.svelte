<script lang="ts">
  // Asks for a line of text with suggestions under it: a category, a tag
  // (decision 0082). Enter saves, Escape cancels; check says what is wrong
  // with the text ('' when nothing), and normalize what is answered. The
  // answer must differ from value, unless requireChange is false (a name
  // offered for something new, which may be kept as it is).
  import { t } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { suggest } from '../lib/suggest'

  let {
    title,
    message = '',
    value = '',
    action,
    options = [],
    check = () => '',
    normalize = (s: string) => s.trim(),
    allowEmpty = false,
    requireChange = true,
    onanswer,
  }: {
    title: string
    message?: string
    value?: string
    action: string
    options?: string[]
    check?: (s: string) => string
    normalize?: (s: string) => string
    allowEmpty?: boolean
    requireChange?: boolean
    onanswer: (text: string | null) => void
  } = $props()

  // svelte-ignore state_referenced_locally
  let text = $state(value)
  let input: HTMLInputElement | undefined = $state()
  let problem = $derived(check(text))
  let ok = $derived(!problem && (allowEmpty || normalize(text) !== '') && (!requireChange || normalize(text) !== normalize(value)))
  let matches = $derived(suggest(options, normalize(text)))

  onMount(() => {
    input?.focus()
    input?.select()
  })

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (ok) onanswer(normalize(text))
  }
</script>

<Dialog labelledby="prompt-title" onclose={() => onanswer(null)} onkey={keys}>
  <h2 id="prompt-title">{title}</h2>
  {#if message}<p class="muted small">{message}</p>{/if}
  <input bind:this={input} bind:value={text} aria-label={title} spellcheck="false" />
  {#if problem}<p class="error small">{problem}</p>{/if}
  {#if matches.length}
    <ul class="options" aria-label={t('common.suggestions')}>
      {#each matches as m (m)}<li><button onclick={() => (text = m)}>{m}</button></li>{/each}
    </ul>
  {/if}
  <div class="row actions">
    <button onclick={() => onanswer(null)}>{t('common.cancel')}</button>
    <button class="primary" disabled={!ok} onclick={() => onanswer(normalize(text))}>{action}</button>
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
  .options {
    list-style: none;
    margin: 0.4rem 0 0;
    padding: 0;
    max-height: 12rem;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .options button {
    width: 100%;
    text-align: left;
    border: none;
    border-radius: 0;
    background: transparent;
    padding: 0.25rem 0.6rem;
  }
  .options button:hover {
    background: var(--bg-hover);
  }
</style>
