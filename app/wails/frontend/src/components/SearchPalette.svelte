<script lang="ts">
  // Ctrl/Cmd+K: search everything with the query syntax of section 13.
  // On the phone it is the Search tab, full screen.
  import { ItemService, SearchService, message, type SearchResult } from '../lib/api'
  import { debounce } from '../lib/debounce'
  import { routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let query = $state('')
  let results: SearchResult[] = $state([])
  let error = $state('')
  let selected = $state(0)
  let input: HTMLInputElement

  $effect(() => {
    input?.focus()
  })

  const run = debounce(async (q: string) => {
    if (!q.trim()) {
      results = []
      error = ''
      return
    }
    try {
      results = (await SearchService.Query(q, 30)) ?? []
      error = ''
      selected = 0
    } catch (e) {
      error = message(e)
    }
  }, 150)

  function close() {
    app.searchOpen = false
  }

  async function open(r: SearchResult) {
    close()
    try {
      const lo = await ItemService.Locate(r.ref)
      const to = lo && routeFor(lo.kind, lo.id)
      if (to) go(to)
      else app.notify(`Cannot open ${r.ref}`, true)
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') close()
    else if (e.key === 'ArrowDown') {
      selected = Math.min(selected + 1, results.length - 1)
      e.preventDefault()
    } else if (e.key === 'ArrowUp') {
      selected = Math.max(selected - 1, 0)
      e.preventDefault()
    } else if (e.key === 'Enter' && results[selected]) open(results[selected])
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="backdrop" onclick={close}>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="palette" role="dialog" aria-label="Search" tabindex="-1" onclick={(e) => e.stopPropagation()}>
    <div class="bar">
      <input
        bind:this={input}
        bind:value={query}
        oninput={() => run(query)}
        onkeydown={key}
        type="search"
        enterkeyhint="search"
        placeholder={app.mobile ? 'Search…  type:note  tag:go' : 'Search…   type:note  tag:go  is:pinned  after:2026-01-01'}
        aria-label="Search"
      />
      {#if app.mobile}<button class="link" onclick={close}>Cancel</button>{/if}
    </div>
    {#if error}
      <p class="error">{error}</p>
    {:else if query.trim() && results.length === 0}
      <p class="muted">Nothing found.</p>
    {/if}
    <ul class="list">
      {#each results as r, i (r.ref)}
        <li class:selected={i === selected}>
          <button class="entry" onclick={() => open(r)} onmouseenter={() => (selected = i)}>
            <span class="chip">{r.kind}</span>
            <strong>{r.title || '(untitled)'}</strong>
            {#if r.snippet}<div class="muted snippet">{r.snippet}</div>{/if}
          </button>
        </li>
      {/each}
    </ul>
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    background: rgb(0 0 0 / 0.25);
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding-top: 12vh;
    z-index: 10;
  }
  .palette {
    width: min(40rem, 90vw);
    max-height: 70vh;
    display: flex;
    flex-direction: column;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 10px;
    box-shadow: var(--shadow);
    overflow: hidden;
  }
  .bar {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  .bar button {
    padding: 0 1rem;
  }
  input {
    flex: 1;
    min-width: 0;
    border: none !important;
    border-radius: 0 !important;
    padding: 0.8rem 1rem !important;
    font-size: 1.05rem;
    outline: none !important;
  }
  ul {
    overflow-y: auto;
  }
  li.selected > button {
    background: var(--bg-hover) !important;
  }
  .snippet {
    font-size: 0.85em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  p {
    margin: 0.75rem 1rem;
  }
  :global(html.mobile) .backdrop {
    padding: 0;
    background: var(--panel);
  }
  :global(html.mobile) .palette {
    width: 100%;
    max-height: none;
    height: 100%;
    border: none;
    border-radius: 0;
    box-shadow: none;
    padding: var(--safe-top, 0px) var(--safe-right, 0px) var(--safe-bottom, 0px) var(--safe-left, 0px);
  }
</style>
