// Words for the sync state the SyncService reports.

const labels: Record<string, string> = {
  'not-paired': 'Not paired',
  local: 'This device only',
  idle: 'Synced',
  syncing: 'Syncing…',
  locked: 'Waiting: the CLI is syncing',
  error: 'Sync failed',
}

/** syncLabel names a sync state; an unknown one is shown as it is. */
export function syncLabel(state: string): string {
  return labels[state] ?? state
}
