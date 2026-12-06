<script lang="ts">
  import { SyncService, message } from '../lib/api'
  import { href } from '../lib/route'
  import { app } from '../lib/state.svelte'

  const labels: Record<string, string> = {
    'not-paired': 'Not paired',
    idle: 'Synced',
    syncing: 'Syncing…',
    locked: 'Waiting: the CLI is syncing',
    error: 'Sync failed',
  }

  let s = $derived(app.status)
  let last = $derived(s?.last_sync ? new Date(s.last_sync).toLocaleString() : '')

  async function syncNow() {
    try {
      await SyncService.SyncNow(false)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<footer>
  {#if s}
    {#if s.state === 'not-paired'}
      <a href={href('settings')}>Not paired: set up sync</a>
    {:else}
      <span class:error={s.state === 'error'} title={s.last_error || ''}>{labels[s.state] ?? s.state}</span>
      {#if last}<span class="muted" title="Last sync">{last}</span>{/if}
      {#if s.pending}<span class="muted">{s.pending} waiting</span>{/if}
      {#if s.rejected?.length}<a class="error" href={href('conflicts')}>{s.rejected.length} rejected</a>{/if}
      <button class="link" onclick={syncNow} disabled={s.state === 'syncing'}>Sync now</button>
    {/if}
  {/if}
  <span class="spacer"></span>
  {#if app.notice}
    <span class:error={app.noticeError} role="status">{app.notice}</span>
  {/if}
</footer>

<style>
  footer {
    display: flex;
    gap: 1rem;
    align-items: center;
    padding: 0.25rem 0.75rem;
    border-top: 1px solid var(--border);
    background: var(--bg-alt);
    font-size: 0.85em;
    min-height: 1.9rem;
  }
</style>
