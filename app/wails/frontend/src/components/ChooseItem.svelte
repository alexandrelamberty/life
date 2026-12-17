<script lang="ts">
  // "Attach to which item?" (Files, decision 0076): search the items as the
  // search palette does, the most recent first; Enter or a double click
  // picks one. With any, events, tasks, journal entries and contacts too
  // ("Link to…", decision 0105), and action names the button.
  import { t, typeName } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from './Dialog.svelte'
  import { SearchService, type SearchResult } from '../lib/api'
  import { debounce } from '../lib/debounce'
  import { attachable } from '../lib/files'

  let {
    title,
    onanswer,
    any = false,
    action = '',
  }: { title: string; onanswer: (item: SearchResult | null) => void; any?: boolean; action?: string } = $props()

  let query = $state('')
  let results: SearchResult[] = $state([])
  let picked = $state(0)
  let input: HTMLInputElement | undefined = $state()

  const search = debounce((q: string) => {
    SearchService.Query(q, 50)
      .then((v) => {
        results = (v ?? []).filter((r) => any || attachable(r.kind)).slice(0, 12)
        picked = 0
      })
      .catch(() => (results = []))
  }, 150)

  $effect(() => search(query))
  onMount(() => input?.focus())

  function keys(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      if (results[picked]) onanswer(results[picked])
    } else if (e.key === 'ArrowDown') picked = Math.min(picked + 1, results.length - 1)
    else if (e.key === 'ArrowUp') picked = Math.max(picked - 1, 0)
    else return
    e.preventDefault()
  }
</script>

<Dialog labelledby="item-title" onclose={() => onanswer(null)} onkey={keys}>
  <h2 id="item-title">{title}</h2>
  <input bind:this={input} bind:value={query} placeholder={t('choose_item.placeholder')} aria-label={t('choose_item.label')} />
  <ul>
    {#each results as r, i (r.ref)}
      <li>
        <button class="choice" class:selected={i === picked} onclick={() => (picked = i)} ondblclick={() => onanswer(r)}>
          <span class="title">{r.title || t('common.untitled_plain')}</span>
          <span class="muted">{typeName(r.kind)}</span>
        </button>
      </li>
    {:else}
      <li class="muted none">{query ? t('choose_item.none_found') : t('choose_item.none')}</li>
    {/each}
  </ul>
  <div class="row actions">
    <button onclick={() => onanswer(null)}>{t('common.cancel')}</button>
    <button class="primary" disabled={!results[picked]} onclick={() => onanswer(results[picked])}>{action || t('common.attach')}</button>
  </div>
</Dialog>

<style>
  input {
    width: 100%;
    margin: 0.5rem 0;
  }
  ul {
    list-style: none;
    margin: 0;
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
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .none {
    padding: 0.5rem;
  }
</style>
