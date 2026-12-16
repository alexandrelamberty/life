<script lang="ts">
  // Settings → Notifications (decisions 0091, 0092): what reminds you on this
  // device, the [notify] keys of config.toml, and what is coming.
  import { esc, locale, t, tx } from '../lib/i18n.svelte'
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

  // i18n: notify.kind.*
  const kinds = ['events', 'tasks', 'memos', 'overdue', 'sync'] as const
  const befores: [string, () => string][] = [
    ['', () => t('notify.before.none')],
    ['5m', () => t('notify.minutes', { n: 5 })],
    ['10m', () => t('notify.minutes', { n: 10 })],
    ['15m', () => t('notify.minutes', { n: 15 })],
    ['30m', () => t('notify.minutes', { n: 30 })],
    ['1h', () => t('notify.hours', { n: 1 })],
    ['2h', () => t('notify.hours', { n: 2 })],
    ['24h', () => t('notify.days', { n: 1 })],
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
    if ((await attempt(NotifyService.Test())) !== undefined) app.notify(t('notify.sent'))
  }

  function when(r: UpcomingReminder): string {
    const d = new Date(r.at)
    return d.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'short' }) + ' ' +
      d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' })
  }
</script>

<h2>{t('notify.title')}</h2>
{#if available === false}
  <p class="muted">
    {app.mobile ? t('notify.none.mobile') : t('notify.none.desktop')}
    {@html t('notify.none.still', { cmd: '<code>life reminders</code>' })}
  </p>
{:else if available}
  <p class="muted">
    {app.mobile ? t('notify.mobile') : t('notify.desktop')}
    {@html t('notify.actions', { snooze: `<em>${t('notify.action.snooze')}</em>`, done: `<em>${t('notify.action.done')}</em>` })}
  </p>
  <div class="test"><button onclick={test}><Bell size={16} /> {t('notify.test')}</button></div>
{/if}

<h3>{t('notify.remind_of')}</h3>
{#each kinds as k (k)}
  <label class="check">
    <input type="checkbox" checked={n[k]} onchange={(e) => save('notify.' + k, e.currentTarget.checked)} />
    {tx(`notify.kind.${k}`)} <span class="muted">— {tx(`notify.kind.${k}.hint`)}</span>
    {#if saved === 'notify.' + k}<span class="saved">{t('notify.saved')}</span>{/if}
  </label>
{/each}

<h3>{t('notify.times')}</h3>
<div class="form">
  <label>
    {t('notify.before')}
    <select value={n.event_before} onchange={(e) => save('notify.event_before', e.currentTarget.value || null)}>
      {#each befores as [v, label] (v)}<option value={v}>{label()}</option>{/each}
      {#if n.event_before && !befores.some(([v]) => v === n.event_before)}<option value={n.event_before}>{n.event_before}</option>{/if}
    </select>
    {#if saved === 'notify.event_before'}<span class="saved">{t('notify.saved')}</span>{/if}
  </label>
  <label>
    {t('notify.day_time')}
    <input type="time" value={n.day_time || '09:00'} onchange={(e) => save('notify.day_time', e.currentTarget.value || null)} />
    {#if saved === 'notify.day_time'}<span class="saved">{t('notify.saved')}</span>{/if}
  </label>
</div>
{#if error}<p class="error">{error}</p>{/if}
<p class="muted">{@html t('notify.saved_in', { file: `<code>${esc(s.config_file)}</code>`, section: '<code>[notify]</code>' })}</p>

<h3>{t('notify.coming')}</h3>
{#if upcoming === null}
  <p class="muted">{t('common.loading')}</p>
{:else if upcoming.length === 0}
  <p class="muted">{t('notify.nothing')}</p>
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
