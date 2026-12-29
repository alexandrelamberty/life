<script lang="ts">
  // The site's daily actions (decision 0128), in the Website area: build,
  // preview and what a build publishes. Setting the site up (folder, theme,
  // sections, Hugo configs) stays in Settings → Website. Desktop only: the
  // phone has no hugo (decision 0042).
  import { t, typeName } from '../lib/i18n.svelte'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Settings from '@lucide/svelte/icons/settings'
  import { SiteService, UI, events, message, on, type SiteBuild, type SiteState } from '../lib/api'
  import { dayShort } from '../lib/dates'
  import { href, itemHref } from '../lib/route'
  import { app } from '../lib/state.svelte'

  let st = $state<SiteState | null>(null)
  let busy = $state('')
  let error = $state('')
  let build = $state<SiteBuild | null>(null)

  async function load() {
    try {
      st = await SiteService.State()
    } catch (e) {
      error = message(e)
    }
  }

  $effect(() => {
    void app.version // statuses and globes change what is on the site
    load()
  })
  $effect(() => on(events.siteServer, () => load()))

  async function act<T>(what: string, p: () => Promise<T>): Promise<T | undefined> {
    busy = what
    error = ''
    try {
      return await p()
    } catch (e) {
      error = message(e)
      return undefined
    } finally {
      busy = ''
    }
  }

  async function runBuild() {
    const b = await act('build', () => SiteService.Build())
    if (b) {
      build = b
      app.notify(t('site.built', { n: b.pages, dir: b.public }), b.missing > 0)
      load()
    }
  }

  async function push() {
    const b = await act('push', () => SiteService.Push())
    if (b) {
      build = b
      app.notify(b.commit ? t('site.pushed', { version: b.version }) : t('site.push_nothing'), b.missing > 0)
      load()
    }
  }

  async function preview() {
    const url = await act('serve', () => SiteService.Serve(1313))
    if (url) {
      UI.OpenURL(url)
      load()
    }
  }

  async function refresh() {
    const b = await act('refresh', () => SiteService.Refresh())
    if (b) app.notify(t('site.updated', { written: b.written, removed: b.removed }))
  }

  async function stop() {
    await act('stop', () => SiteService.StopServe())
    load()
  }

  let ready = $derived(!!st?.exists && !!st.sections?.length)
</script>

<section class="card site">
  <header>
    <h2>{t('website.site')}</h2>
    <span class="spacer"></span>
    <a class="settings" href={href('settings', 'website')} title={t('website.setup.title')}><Settings size={14} /> {t('website.setup')}</a>
  </header>
  {#if error}<p class="error">{error}</p>{/if}
  {#if !st}
    <p class="muted">{t('common.loading')}</p>
  {:else if !st.exists}
    <p class="muted">{t('website.no_site')}</p>
    <div class="row"><button class="primary" onclick={() => (location.hash = href('settings', 'website'))}>{t('website.create')}</button></div>
  {:else}
    <dl>
      <dt>{t('site.folder')}</dt>
      <dd><code title={st.dir}>{st.dir}</code></dd>
      {#if st.github}
        <dt>GitHub</dt>
        <dd>{st.github}</dd>
      {/if}
      <dt>{t('site.theme')}</dt>
      <dd>{st.theme || t('site.none')}</dd>
      <dt>{t('site.preview')}</dt>
      <dd>
        {#each st.previews ?? [] as p (p.url)}
          <div>
            {#if p.section}<span class="muted">{p.section}</span>{/if}
            <a href={p.url} onclick={(e) => (e.preventDefault(), UI.OpenURL(p.url))}>{p.url}</a>
          </div>
        {:else}<span class="muted">{t('site.stopped')}</span>{/each}
      </dd>
    </dl>
    {#each st.warnings ?? [] as w (w)}<p class="warn small">{w}</p>{/each}
    {#if st.error}<p class="error small">{st.error}</p>{/if}
    <div class="row actions">
      <button class="primary" onclick={runBuild} disabled={!!busy || !ready}>{busy === 'build' ? t('site.building') : t('site.build')}</button>
      {#if st.github}
        <button onclick={push} disabled={!!busy || !ready} title={t('site.push.title', { repo: st.github })}>{busy === 'push' ? t('site.pushing') : t('site.push')}</button>
      {/if}
      {#if st.serving}
        <button onclick={refresh} disabled={!!busy} title={t('site.refresh.title')}>{busy === 'refresh' ? t('site.updating') : t('site.update_preview')}</button>
        <button onclick={stop} disabled={!!busy}>{t('site.stop_preview')}</button>
      {:else}
        <button onclick={preview} disabled={!!busy || !ready} title={t('site.serve.title')}>{busy === 'serve' ? t('site.starting') : t('site.serve')}</button>
      {/if}
      <button onclick={() => act('', () => SiteService.OpenFolder())} disabled={!!busy}><FolderOpen size={14} /> {t('site.show_files')}</button>
    </div>
    {#if build}
      <p class="muted small">
        {t(build.missing ? 'site.last_build_missing' : 'site.last_build', { pages: build.pages, written: build.written, removed: build.removed, missing: build.missing })}
      </p>
      {#if build.commit}
        {@const url = build.actions}
        <p class="muted small"><a href={url} onclick={(e) => (e.preventDefault(), UI.OpenURL(url))}>{t('site.push_follow')}</a></p>
      {/if}
      {#each build.notes ?? [] as n (n)}<p class="muted small">{n}</p>{/each}
      {#if build.output.trim()}
        <details><summary>{t('site.hugo_output')}</summary><pre>{build.output}</pre></details>
      {/if}
    {/if}

    <h3 class="section-label">{t('site.on_site')} <span class="n">{st.pages?.length ?? 0}</span></h3>
    {#if st.pages?.length}
      <ul class="pages">
        {#each st.pages as p (p.id)}
          <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{p.url}</span></li>
        {/each}
      </ul>
    {:else}
      <p class="muted">{t('site.nothing')}</p>
    {/if}
    {#if st.scheduled?.length}
      <h3 class="section-label">{t('website.scheduled')} <span class="n">{st.scheduled.length}</span></h3>
      <p class="muted small">{t('website.scheduled.hint')}</p>
      <ul class="pages">
        {#each st.scheduled as p (p.id)}
          <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{dayShort(p.published ?? '')}</span></li>
        {/each}
      </ul>
    {/if}
    {#if st.elsewhere?.length}
      <details>
        <summary class="warn">{t('site.elsewhere', { n: st.elsewhere.length })}</summary>
        <ul class="pages">
          {#each st.elsewhere as p (p.id)}
            <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{typeName(p.type)}</span></li>
          {/each}
        </ul>
      </details>
    {/if}
  {/if}
</section>

<style>
  .site {
    padding: 0.9rem 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
    min-width: 0;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  h2 {
    margin: 0;
    font-size: var(--text-lg, 1.05rem);
  }
  .settings {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    font-size: var(--text-sm, 0.85rem);
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 0.3rem 0.9rem;
    margin: 0;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .actions {
    flex-wrap: wrap;
  }
  h3 {
    margin: 0.6rem 0 0;
  }
  .n {
    color: var(--fg-muted);
    font-weight: 400;
  }
  .pages {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }
  .warn {
    color: var(--warn);
  }
  pre {
    white-space: pre-wrap;
    font-size: var(--text-xs, 0.75rem);
    max-height: 16rem;
    overflow: auto;
  }
</style>
