import { t, type Key } from './i18n.svelte'
// Words for the sync state the SyncService reports.

const labels: Record<string, Key> = {
  'not-paired': 'sync.state.not_paired',
  local: 'sync.state.local',
  idle: 'sync.state.idle',
  syncing: 'sync.state.syncing',
  locked: 'sync.state.locked',
  error: 'sync.state.error',
}

/** syncLabel names a sync state; an unknown one is shown as it is. */
export function syncLabel(state: string): string {
  return labels[state] ? t(labels[state]) : state
}
