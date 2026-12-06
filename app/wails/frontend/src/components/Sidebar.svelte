<script lang="ts">
  import { ItemService } from '../lib/api'
  import { href, itemTypes } from '../lib/route'
  import { app, openDraft } from '../lib/state.svelte'

  const plural: Record<string, string> = { memo: 'Memos', note: 'Notes', project: 'Projects', idea: 'Ideas', article: 'Articles' }

  function active(name: string, param?: string): boolean {
    const r = app.route
    if (param !== undefined) return r.name === name && r.params[0] === param
    return r.name === name
  }
  function itemActive(t: string): boolean {
    return active('items', t)
  }
</script>

<nav>
  <button class="search" onclick={() => (app.searchOpen = true)} title="Search (Ctrl+K)">
    Search… <kbd>Ctrl K</kbd>
  </button>
  <a href={href('today')} class:active={active('today')}>Today</a>
  <a href={href('tasks')} class:active={active('tasks') || active('task')}>Tasks</a>
  <a href={href('calendar')} class:active={active('calendar') || active('event')}>Calendar</a>
  <a href={href('journal')} class:active={active('journal') || active('entry')}>Journal</a>
  <a href={href('contacts')} class:active={active('contacts')}>Contacts</a>
  <h3>Items</h3>
  <a href={href('items')} class:active={active('items') && !app.route.params[0]}>All</a>
  {#each itemTypes as t (t)}
    <div class="with-add">
      <a href={href('items', t)} class:active={itemActive(t)}>{plural[t]}</a>
      <button class="add" title="New {t}" onclick={() => openDraft(ItemService.New(t, ''))}>+</button>
    </div>
  {/each}
  <span class="spacer"></span>
  <a href={href('conflicts')} class:active={active('conflicts')}>
    Conflicts
    {#if app.status?.open_conflicts}<span class="badge">{app.status.open_conflicts}</span>{/if}
  </a>
  <a href={href('collections')} class:active={active('collections')}>Collections</a>
  <a href={href('settings')} class:active={active('settings')}>Settings</a>
</nav>

<style>
  nav {
    display: flex;
    flex-direction: column;
    gap: 1px;
    padding: 0.75rem 0.5rem;
    background: var(--bg-alt);
    border-right: 1px solid var(--border);
    height: 100%;
    overflow-y: auto;
  }
  h3 {
    margin: 1rem 0.5rem 0.25rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: var(--fg-muted);
  }
  a {
    display: block;
    padding: 0.3rem 0.6rem;
    border-radius: var(--radius);
    color: var(--fg);
  }
  a:hover {
    background: var(--bg-hover);
    text-decoration: none;
  }
  a.active {
    background: var(--bg-hover);
    font-weight: 600;
  }
  .with-add {
    display: flex;
    align-items: center;
  }
  .with-add > a {
    flex: 1;
  }
  .add {
    visibility: hidden;
    border: none;
    background: none;
    padding: 0 0.5rem;
    color: var(--fg-muted);
  }
  .with-add:hover .add,
  .add:focus-visible {
    visibility: visible;
  }
  .search {
    display: flex;
    justify-content: space-between;
    margin-bottom: 0.75rem;
    color: var(--fg-muted);
    text-align: left;
  }
  kbd {
    font-size: 0.75em;
    font-family: var(--mono);
  }
  .badge {
    background: var(--danger);
    color: #fff;
    border-radius: 999px;
    padding: 0 0.45em;
    font-size: 0.75em;
    margin-left: 0.3em;
  }
</style>
