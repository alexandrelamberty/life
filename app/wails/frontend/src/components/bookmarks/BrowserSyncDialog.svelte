<script lang="ts">
  // Browser sync (decision 0115): the browsers on this computer and whether
  // the life program is set up as their extension's host; how to add the
  // extension; the browser profiles that sync, to pause, resume, allow a
  // held sync, or forget. Desktop only.
  import { locale, t } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import Dialog from '../Dialog.svelte'
  import { BookmarkService, message, type BrowserSync, type SyncedBrowser } from '../../lib/api'
  import { app, confirmDialog } from '../../lib/state.svelte'

  let { onclose }: { onclose: () => void } = $props()

  let st = $state<BrowserSync | null>(null)
  let busy = $state(false)
  let error = $state('')

  onMount(load)

  async function load() {
    try {
      st = await BookmarkService.BrowserSync()
    } catch (e) {
      error = message(e)
    }
  }

  let shown = $derived((st?.hosts ?? []).filter((h) => h.present || h.installed))
  let missing = $derived(shown.some((h) => !h.installed || h.program !== st?.program))
  let chromium = $derived(shown.some((h) => h.browser !== 'firefox'))
  let firefox = $derived(shown.some((h) => h.browser === 'firefox'))

  async function act(p: Promise<BrowserSync | null>) {
    busy = true
    error = ''
    try {
      st = await p
    } catch (e) {
      error = message(e)
    } finally {
      busy = false
    }
  }

  function setUp() {
    act(BookmarkService.SetUpBrowserSync([])).then(() => !error && app.notify(t('browsersync.set_up_done')))
  }

  async function forget(b: SyncedBrowser) {
    const ok = await confirmDialog({
      title: t('browsersync.forget.title', { name: b.label || b.browser }),
      message: t('browsersync.forget.message'),
      confirm: t('browsersync.forget'),
      danger: true,
    })
    if (ok) act(BookmarkService.SetBrowser(b.id, 'forget'))
  }

  function when(s: string): string {
    return s ? new Date(s).toLocaleString(locale(), { dateStyle: 'medium', timeStyle: 'short' }) : t('browsersync.never')
  }

  function copy(text: string) {
    navigator.clipboard?.writeText(text).then(() => app.notify(t('browsersync.copied')))
  }
</script>

<Dialog labelledby="browser-sync-title" onclose={onclose} width="36rem" tall>
  <h2 id="browser-sync-title">{t('browsersync.title')}</h2>
  <p class="muted">{t('browsersync.intro')}</p>
  {#if st}
    <h3>{t('browsersync.browsers')}</h3>
    {#if !shown.length}
      <p class="muted">{t('browsersync.no_browsers')}</p>
    {:else}
      <ul class="list">
        {#each shown as h (h.browser)}
          <li>
            <span class="name">{h.name}</span>
            {#if h.installed && h.program === st.program}
              <span class="ok">{t('browsersync.ready')}</span>
            {:else if h.installed}
              <span class="warn" title={h.program}>{t('browsersync.other_program')}</span>
            {:else}
              <span class="muted">{t('browsersync.not_set_up')}</span>
            {/if}
          </li>
        {/each}
      </ul>
      {#if !st.program}
        <p class="warn">{t('browsersync.no_program')}</p>
      {:else if missing}
        <button class="primary" disabled={busy} onclick={setUp}>{t('browsersync.set_up')}</button>
      {/if}
    {/if}

    {#if shown.some((h) => h.installed)}
      <h3>{t('browsersync.extension')}</h3>
      {#if chromium}
        <p>{t('browsersync.chromium_steps')}</p>
        <p class="path"><code>{st.extension}/chromium</code><button class="small" onclick={() => copy(st!.extension + '/chromium')}>{t('browsersync.copy')}</button></p>
      {/if}
      {#if firefox}
        <p>{t('browsersync.firefox_steps')}</p>
        <p class="path"><code>{st.extension}/firefox.zip</code><button class="small" onclick={() => copy(st!.extension + '/firefox.zip')}>{t('browsersync.copy')}</button></p>
      {/if}
    {/if}

    <h3>{t('browsersync.synced')}</h3>
    {#if !st.browsers?.length}
      <p class="muted">{t('browsersync.none_synced')}</p>
    {:else}
      <ul class="list">
        {#each st.browsers as b (b.id)}
          <li class="target">
            <div class="grow">
              <span class="name">{b.label || b.browser}</span>
              <span class="muted small">{t('browsersync.last', { when: when(b.last_sync), n: b.pairs })}</span>
              {#if b.paused}<span class="warn small">{t('browsersync.paused')}</span>
              {:else if b.held}<span class="warn small">{t('browsersync.held', { why: b.held })}{#if b.allow_once} · {t('browsersync.allowed')}{/if}</span>
              {:else if b.last_error}<span class="error small">{b.last_error}</span>{/if}
            </div>
            {#if b.held && !b.allow_once}<button class="small" disabled={busy} onclick={() => act(BookmarkService.SetBrowser(b.id, 'allow'))}>{t('browsersync.allow')}</button>{/if}
            <button class="small" disabled={busy} onclick={() => act(BookmarkService.SetBrowser(b.id, b.paused ? 'resume' : 'pause'))}>
              {b.paused ? t('browsersync.resume') : t('browsersync.pause')}
            </button>
            <button class="small" disabled={busy} onclick={() => forget(b)}>{t('browsersync.forget')}</button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row actions">
    <button onclick={load} disabled={busy}>{t('browsersync.refresh')}</button>
    <button class="primary" onclick={onclose}>{t('common.close')}</button>
  </div>
</Dialog>

<style>
  h3 {
    margin: 1rem 0 0.4rem;
    font-size: var(--text-sm);
  }
  p {
    margin: 0.3rem 0;
  }
  .list {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    margin: 0 0 0.5rem;
    padding: 0;
    list-style: none;
  }
  .list li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .name {
    font-weight: 600;
  }
  .grow {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-width: 0;
  }
  .target {
    padding: 0.4rem 0;
    border-bottom: 1px solid var(--border);
  }
  .path {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  code {
    overflow: hidden;
    padding: 0.1rem 0.35rem;
    border-radius: 4px;
    background: var(--control);
    font-size: var(--text-xs);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .muted {
    color: var(--fg-muted);
  }
  .small {
    font-size: var(--text-sm);
  }
  .ok {
    color: var(--accent);
  }
  .warn {
    color: var(--warn);
  }
  .error {
    color: var(--danger);
  }
  .actions {
    justify-content: flex-end;
    margin-top: 1rem;
  }
</style>
