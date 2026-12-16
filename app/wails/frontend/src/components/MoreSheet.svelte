<script lang="ts">
  // The phone's More tab: the screens without a tab of their own, the item
  // types with a "new" button each, conflicts, settings, and the sync state
  // with "sync now" (the desktop has these in its menu).
  import BookOpen from '@lucide/svelte/icons/book-open'
  import Cloud from '@lucide/svelte/icons/cloud'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Contact from '@lucide/svelte/icons/contact'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import FileText from '@lucide/svelte/icons/file-text'
  import FolderKanban from '@lucide/svelte/icons/folder-kanban'
  import GitCompareArrows from '@lucide/svelte/icons/git-compare-arrows'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Newspaper from '@lucide/svelte/icons/newspaper'
  import Plus from '@lucide/svelte/icons/plus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import Settings from '@lucide/svelte/icons/settings'
  import StickyNote from '@lucide/svelte/icons/sticky-note'
  import Sheet from './Sheet.svelte'
  import { ItemService, SyncService, message } from '../lib/api'
  import { href, type ItemType } from '../lib/route'
  import Presentation from '@lucide/svelte/icons/presentation'
  import { newBoard } from '../lib/boards'
  import { app, openDraft } from '../lib/state.svelte'
  import { syncLabel } from '../lib/sync'

  const types: { type: ItemType | 'board'; label: string; icon: typeof Cloud }[] = [
    { type: 'memo', label: 'Memos', icon: StickyNote },
    { type: 'note', label: 'Notes', icon: FileText },
    { type: 'project', label: 'Projects', icon: FolderKanban },
    { type: 'idea', label: 'Ideas', icon: Lightbulb },
    { type: 'article', label: 'Articles', icon: Newspaper },
    { type: 'board', label: 'Whiteboards', icon: Presentation },
  ]

  let s = $derived(app.status)
  let last = $derived(s?.last_sync ? new Date(s.last_sync).toLocaleString() : '')
  let conflicts = $derived(s?.open_conflicts ?? 0)

  function close() {
    app.moreOpen = false
  }

  async function syncNow() {
    try {
      await SyncService.SyncNow(false)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<Sheet title="More" onclose={close}>
  <div class="grid">
    <a href={href('journal')}><BookOpen size={20} />Journal</a>
    <a href={href('contacts')}><Contact size={20} />Contacts</a>
    <a href={href('files')}><FolderOpen size={20} />Files</a>
    <a href={href('conflicts')}>
      <GitCompareArrows size={20} />Conflicts
      {#if conflicts}<span class="badge">{conflicts}</span>{/if}
    </a>
    <a href={href('settings')}><Settings size={20} />Settings</a>
  </div>

  <h3>Items</h3>
  <ul class="types">
    {#each types as t (t.type)}
      <li>
        <a href={href('items', t.type)}><t.icon size={18} />{t.label}</a>
        <button aria-label="New {t.type === 'board' ? 'whiteboard' : t.type}" onclick={() => (close(), t.type === 'board' ? newBoard() : openDraft(ItemService.New(t.type, '')))}><Plus size={18} /></button>
      </li>
    {/each}
  </ul>

  {#if s}
    <h3>Sync</h3>
    {#if s.state === 'not-paired'}
      <a class="sync" href={href('settings', 'sync')}><CloudOff size={18} />Not paired: set up sync</a>
    {:else if s.state === 'local'}
      <a class="sync" href={href('settings', 'backup')}><HardDrive size={18} />This device only</a>
    {:else}
      <div class="sync" class:error={s.state === 'error'}>
        <span class="icon" class:spin={s.state === 'syncing'}>
          {#if s.state === 'syncing'}<RefreshCw size={18} />{:else}<Cloud size={18} />{/if}
        </span>
        <span class="text">
          {syncLabel(s.state)}{#if s.pending}<span class="muted"> · {s.pending} waiting</span>{/if}
          {#if last}<br /><span class="muted small">last {last}</span>{/if}
          {#if s.last_error}<br /><span class="error small">{s.last_error}</span>{/if}
        </span>
        <button onclick={syncNow} disabled={s.state === 'syncing'}>Sync now</button>
      </div>
      {#if s.rejected?.length}<a href={href('conflicts')}>{s.rejected.length} rejected</a>{/if}
    {/if}
  {/if}
</Sheet>

<style>
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0.5rem;
  }
  .grid a {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.3rem;
    padding: 0.8rem 0.5rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    color: var(--fg);
  }
  .grid a :global(svg),
  .types a :global(svg) {
    color: var(--accent);
  }
  a:hover {
    text-decoration: none;
  }
  .badge {
    position: absolute;
    top: 0.4rem;
    right: 0.5rem;
    padding: 0 0.45em;
    border-radius: 999px;
    background: var(--danger);
    color: #fff;
    font-size: 0.75rem;
  }
  h3 {
    margin: 1.1rem 0 0.4rem;
    color: var(--fg-muted);
    font-size: 0.85rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .types {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .types li {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  .types a {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.7rem 0.25rem;
    color: var(--fg);
  }
  .types button {
    background: none;
    border: none;
    color: var(--fg-muted);
  }
  .sync {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    color: var(--fg);
  }
  .sync .text {
    flex: 1;
  }
  .sync.error .icon {
    color: var(--danger);
  }
  .small {
    font-size: 0.85em;
  }
  .spin {
    display: flex;
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
