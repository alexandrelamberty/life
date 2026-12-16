<script lang="ts">
  // Settings → Notifications (decisions 0091, 0092): what reminds you on this
  // device, the [notify] keys of config.toml, and what is coming.
  import Bell from '@lucide/svelte/icons/bell'
  import { NotifyService, SettingsService, message, type Settings, type UpcomingReminder } from '../lib/api'
  import { app, attempt } from '../lib/state.svelte'

  let { s }: { s: Settings } = $props()

  let n = $derived(s.config.notify)
  let available = $state<boolean | null>(null)
  let upcoming = $state<UpcomingReminder[] | null>(null)
  let error = $state('')
  let saved = $state('')
  let savedTimer: ReturnType<typeof setTimeout> | undefined

  const kinds: { key: 'events' | 'tasks' | 'memos' | 'overdue' | 'sync'; label: string; hint: string }[] = [
    { key: 'events', label: 'Event alarms', hint: 'the reminders set in events, here or by other calendar apps' },
    { key: 'tasks', label: 'Tasks', hint: 'their alarms, else when they are due' },
    { key: 'memos', label: 'Memos due', hint: 'on their due date' },
    { key: 'overdue', label: 'Past due', hint: 'each morning, how many open tasks and memos are past due' },
    { key: 'sync', label: 'Sync problems', hint: 'new conflicts, sync failing for an hour, a failed backup' },
  ]
  const befores = [
    ['', 'none'],
    ['5m', '5 minutes'],
    ['10m', '10 minutes'],
    ['15m', '15 minutes'],
    ['30m', '30 minutes'],
    ['1h', '1 hour'],
    ['2h', '2 hours'],
    ['24h', '1 day'],
  ]

  $effect(() => {
    NotifyService.Available().then((v) => (available = v))
  })

  // What is coming, again after each change.
  $effect(() => {
    void app.version
    void s
    NotifyService.Upcoming(2)
      .then((l) => (upcoming = l ?? []))
      .catch((e) => (error = message(e)))
  })

  async function save(key: string, value: unknown) {
    error = ''
    try {
      const next = await SettingsService.SetConfig([{ key, value }])
      if (next) app.settings = next
      app.changed()
      saved = key
      clearTimeout(savedTimer)
      savedTimer = setTimeout(() => (saved = ''), 1500)
    } catch (e) {
      error = message(e)
    }
  }

  async function test() {
    if ((await attempt(NotifyService.Test())) !== undefined) app.notify('Notification sent')
  }

  function when(r: UpcomingReminder): string {
    const d = new Date(r.at)
    return d.toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' }) + ' ' +
      d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })
  }
</script>

<h2>Notifications</h2>
{#if available === false}
  <p class="muted">
    This device shows no notifications{app.mobile ? '' : ': the desktop app needs a D-Bus session (Linux) to show them'}.
    These settings still choose what <code>life reminders</code> lists.
  </p>
{:else if available}
  <p class="muted">
    {app.mobile
      ? 'Life reminds you, even while it is closed, if Android allows its notifications.'
      : 'While Life runs (closing its window keeps it in the tray), it reminds you.'}
    A notification opens what it is about;
    <em>Snooze</em> brings it back in 10 minutes, and a task's <em>Done</em> completes it.
  </p>
  <div class="test"><button onclick={test}><Bell size={16} /> Send a test notification</button></div>
{/if}

<h3>Remind me of</h3>
{#each kinds as k (k.key)}
  <label class="check">
    <input type="checkbox" checked={n[k.key]} onchange={(e) => save('notify.' + k.key, e.currentTarget.checked)} />
    {k.label} <span class="muted">— {k.hint}</span>
    {#if saved === 'notify.' + k.key}<span class="saved">saved</span>{/if}
  </label>
{/each}

<h3>Times</h3>
<div class="form">
  <label>
    Before events that have no alarm
    <select value={n.event_before} onchange={(e) => save('notify.event_before', e.currentTarget.value || null)}>
      {#each befores as [v, label] (v)}<option value={v}>{label}</option>{/each}
      {#if n.event_before && !befores.some(([v]) => v === n.event_before)}<option value={n.event_before}>{n.event_before}</option>{/if}
    </select>
    {#if saved === 'notify.event_before'}<span class="saved">saved</span>{/if}
  </label>
  <label>
    Reminders of a day without a time (memos, tasks due on a day, past due) come at
    <input type="time" value={n.day_time || '09:00'} onchange={(e) => save('notify.day_time', e.currentTarget.value || null)} />
    {#if saved === 'notify.day_time'}<span class="saved">saved</span>{/if}
  </label>
</div>
{#if error}<p class="error">{error}</p>{/if}
<p class="muted">Saved in <code>{s.config_file}</code> (<code>[notify]</code>), for this device only.</p>

<h3>Coming</h3>
{#if upcoming === null}
  <p class="muted">Loading…</p>
{:else if upcoming.length === 0}
  <p class="muted">Nothing in the next two days.</p>
{:else}
  <ul class="upcoming">
    {#each upcoming as r (r.at + r.route + r.title)}
      <li>
        <span class="at">{when(r)}</span>
        {#if r.route}<a href={r.route}>{r.title}</a>{:else}{r.title}{/if}
        <span class="muted">{r.body}</span>
      </li>
    {/each}
  </ul>
{/if}

<style>
  label.check {
    display: flex;
    flex-direction: row;
    flex-wrap: wrap;
    gap: 0.3em;
    align-items: center;
    color: var(--fg);
    margin-bottom: 0.6rem;
  }
  .test {
    margin-bottom: 1rem;
  }
  .upcoming {
    list-style: none;
    padding: 0;
    margin: 0;
    display: grid;
    gap: 0.35rem;
  }
  .upcoming li {
    display: flex;
    gap: 0.75rem;
    align-items: baseline;
    flex-wrap: wrap;
  }
  .at {
    min-width: 9rem;
    font-variant-numeric: tabular-nums;
  }
  .saved {
    color: var(--accent);
    font-size: 0.85em;
    margin-left: 0.4rem;
  }
</style>
