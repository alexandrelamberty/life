<script lang="ts">
  // Settings → Website: a Hugo site of the items marked published (decision
  // 0042), as `life site` makes it. The folder is this device's; site.toml
  // in it says which items feed which section (a page section takes none);
  // the theme comes from git, an archive or a folder. Build writes public/;
  // Preview runs hugo server. With layout domains every section is a Hugo
  // site of its own, with its own config.yaml and preview server.
  import { esc, t, typeName } from '../lib/i18n.svelte'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FileCog from '@lucide/svelte/icons/file-cog'
  import FilePen from '@lucide/svelte/icons/file-pen'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import IconButton from './IconButton.svelte'
  import PageFiles from './PageFiles.svelte'
  import {
    ItemService,
    SiteService,
    UI,
    events,
    message,
    on,
    type Collection,
    type SiteBuild,
    type SiteConfigFile,
    type SiteLayoutPlan,
    type SitePageText,
    type SiteSection,
    type SiteState,
  } from '../lib/api'
  import { itemHref } from '../lib/route'
  import { app, confirmDialog } from '../lib/state.svelte'
  import { publishableTypes } from '../lib/route'
  import { isHome, isPage, newPageSection, newSection, previewPort, sameSections, sectionProblems, toggle } from '../lib/website'

  let st = $state<SiteState | null>(null)
  let notebooks: Collection[] = $state([])
  let dir = $state('')
  let busy = $state('')
  let error = $state('')
  let build = $state<SiteBuild | null>(null)

  // New site
  let title = $state('')
  let baseURL = $state('')
  let createNotebooks: string[] = $state([])
  let layout = $state<'single' | 'domains'>('single')

  // The Hugo config being edited
  let cfg = $state<SiteConfigFile | null>(null)
  let cfgText = $state('')

  // Theme and sections being edited
  let themeSrc = $state('')
  let sections: SiteSection[] = $state([])

  async function load() {
    try {
      const s = await SiteService.State()
      // Unsaved section edits survive a reload (data changes reload often).
      const clean = !st || sameSections(sections, st.sections ?? [])
      st = s
      if (s) {
        if (!dir) dir = s.dir
        if (clean) sections = structuredClone(s.sections ?? [])
      }
    } catch (e) {
      error = message(e)
    }
  }

  $effect(() => {
    void app.version // published marks and notebooks change
    load()
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  $effect(() =>
    on(events.siteServer, () => load()),
  )

  /** act runs one action; it returns the result, or undefined on error. */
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

  async function useDir(d = dir) {
    const s = await act('dir', () => SiteService.SetDir(d.trim()))
    if (s) {
      st = s
      dir = s.dir
      sections = structuredClone(s.sections ?? [])
      build = null
      cfg = null
    }
  }

  async function chooseDir() {
    const d = await act('', () => UI.ChooseFolder(t('site.choose_dir')))
    if (d) {
      dir = d
      await useDir(d)
    }
  }

  async function create(e: SubmitEvent) {
    e.preventDefault()
    const s = await act('create', () => SiteService.Create(title, baseURL, createNotebooks, layout))
    if (s) {
      st = s
      sections = structuredClone(s.sections ?? [])
      app.notify(t('site.created'))
    }
  }

  async function chooseTheme(kind: 'file' | 'folder') {
    const p = await act('', () =>
      kind === 'file' ? UI.ChooseFile(t('site.theme_archive')) : UI.ChooseFolder(t('site.theme_folder')),
    )
    if (p) themeSrc = p
  }

  async function installTheme(src: string) {
    const s = await act('theme', () => SiteService.InstallTheme(src.trim()))
    if (s) {
      st = s
      themeSrc = ''
      app.notify(t('site.theme_installed', { name: s.theme }))
    }
  }

  function addSection() {
    sections = [...sections, newSection(sections)]
  }

  function addPageSection() {
    sections = [...sections, newPageSection(sections)]
  }

  /** editConfig opens a Hugo config: the site's ('') or a section's own. */
  async function editConfig(section: string) {
    const f = await act('config', () => SiteService.ConfigFile(section))
    if (f) {
      cfg = f
      cfgText = f.text
    }
  }

  // The page section whose files are open (PageFiles).
  let filesOf = $state('')

  // The items section whose introduction is open, and its text as edited.
  let intro = $state<SitePageText | null>(null)
  let introText = $state('')

  async function editIntro(section: string) {
    if (intro?.section === section) {
      const drop =
        introText === intro.text ||
        (await confirmDialog({ title: t('site.drop_intro'), confirm: t('pagefiles.drop'), cancel: t('pagefiles.keep'), danger: true }))
      if (drop) intro = null
      return
    }
    const f = await act('intro', () => SiteService.SectionIntro(section))
    if (f) {
      intro = f
      introText = f.text
    }
  }

  async function saveIntro() {
    if (!intro) return
    const f = await act('intro', () => SiteService.SaveSectionIntro(intro!.section, introText))
    if (f) {
      intro = f
      introText = f.text
      app.notify(sectionPreview(f.section) ? t('site.intro_saved_preview') : t('site.intro_saved_build'))
    }
  }

  /** sectionPreview is the running preview's URL that serves a section; "" = none. */
  function sectionPreview(name: string): string {
    const ps = st?.previews ?? []
    return (domains ? ps.find((p) => p.section === name)?.url : ps[0]?.url) ?? ''
  }

  async function saveConfig() {
    if (!cfg) return
    const f = await act('config', () => SiteService.SaveConfigFile(cfg!.section, cfgText))
    if (f) {
      cfg = f
      cfgText = f.text
      app.notify(t('site.config_saved'))
      load()
    }
  }

  async function saveSections() {
    const s = await act('sections', () => SiteService.SaveSections(sections))
    if (s) {
      st = s
      sections = structuredClone(s.sections ?? [])
      app.notify(t('site.sections_saved'))
    }
  }

  // Changing the layout: the plan shown before anything moves.
  let layoutPlan = $state<SiteLayoutPlan | null>(null)

  async function planLayout() {
    layoutPlan = (await act('layout', () => SiteService.PlanLayout(domains ? 'single' : 'domains'))) ?? null
  }

  async function switchLayout() {
    if (!layoutPlan) return
    const to = layoutPlan.to
    const s = await act('layout', () => SiteService.SwitchLayout(to))
    if (s) {
      st = s
      sections = structuredClone(s.sections ?? [])
      layoutPlan = null
      app.notify(to === 'domains' ? t('site.now_domains') : t('site.now_single'))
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

  let dirty = $derived(!!st && !sameSections(sections, st.sections ?? []))
  let domains = $derived(st?.layout === 'domains')
  let problems = $derived(sectionProblems(sections, domains))
</script>

<div class="website">
  <p class="muted">
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <span
      onclick={(e) => {
        if ((e.target as HTMLElement).closest('a')) {
          e.preventDefault()
          UI.OpenURL('https://gohugo.io')
        }
      }}>{@html t('site.help', { hugo: '<a href="https://gohugo.io">Hugo</a>', cmd: '<code>life site build</code>' })}</span
    >
  </p>

  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault()
      useDir()
    }}
  >
    <label>
      {t('site.folder')}
      <div class="row">
        <input bind:value={dir} placeholder="~/sites/garden" />
        <button type="button" onclick={chooseDir} disabled={!!busy}><FolderOpen size={14} /> {t('import.choose')}</button>
        <button type="submit" disabled={!!busy || !dir.trim() || dir.trim() === st?.dir}>{t('site.use')}</button>
      </div>
      <span class="muted small">{@html t('site.folder.hint', { cmd: '<code>life site init</code>' })}</span>
    </label>
  </form>

  {#if error}<pre class="error">{error}</pre>{/if}

  {#if st?.dir && !st.exists}
    <section>
      <h3>{@html t('site.new_in', { dir: `<code>${esc(st.dir)}</code>` })}</h3>
      <form class="form" onsubmit={create}>
        <label>{t('site.title')} <input bind:value={title} placeholder={t('site.title.ph')} /></label>
        <fieldset>
          <legend>{t('site.layout')}</legend>
          <label class="check">
            <input type="radio" name="layout" value="single" bind:group={layout} />
            {t('site.layout.single')}
          </label>
          <label class="check">
            <input type="radio" name="layout" value="domains" bind:group={layout} />
            {t('site.layout.domains')}
          </label>
        </fieldset>
        {#if layout === 'single'}
          <label>
            {t('site.address')}
            <input bind:value={baseURL} placeholder="http://localhost:1313/" />
            <span class="muted small">{t('site.address.hint')}</span>
          </label>
        {:else}
          <p class="muted small">
            {@html t('site.domains.hint', { file: '<code>sections/&lt;name&gt;/config.yaml</code>', shared: '<code>config.yaml</code>' })}
          </p>
        {/if}
        <p class="muted small">
          {t('site.sections.hint')}
        </p>
        <fieldset>
          <legend>{t('site.per_notebook')}</legend>
          {#each notebooks as n (n.slug)}
            <label class="check">
              <input
                type="checkbox"
                checked={createNotebooks.includes(n.slug)}
                onchange={(e) =>
                  (createNotebooks = e.currentTarget.checked
                    ? [...createNotebooks, n.slug]
                    : createNotebooks.filter((x) => x !== n.slug))}
              />
              {n.name}
            </label>
          {/each}
        </fieldset>
        <div class="row"><button class="primary" type="submit" disabled={!!busy}>{busy === 'create' ? t('site.creating') : t('site.create')}</button></div>
      </form>
    </section>
  {/if}

  {#if st?.exists}
    <section>
      <h3>{t('site.site')}</h3>
      <dl>
        <dt>{t('site.layout')}</dt>
        <dd>
          {domains ? t('site.layout.is_domains') : t('site.layout.is_single')}
          {#if !layoutPlan}
            <button class="link" onclick={planLayout} disabled={!!busy || dirty}
              title={dirty ? t('site.save_sections_first') : t('site.layout.see')}>{t('site.layout.change_ellipsis')}</button>
          {/if}
        </dd>
        {#if layoutPlan}
          <dt></dt>
          <dd class="layout-plan">
            <strong>{layoutPlan.to === 'domains' ? t('site.layout.to_domains') : t('site.layout.to_single')}</strong>
            {#each layoutPlan.notes ?? [] as n (n)}<p class="muted small">{n}</p>{/each}
            {#each layoutPlan.conflicts ?? [] as c (c)}<p class="error small">{t('site.in_the_way', { what: c })}</p>{/each}
            {#if layoutPlan.moves?.length}
              <details>
                <summary>{t('site.moves', { n: layoutPlan.moves.filter((m) => !(m.same && m.copy)).length })}</summary>
                <ul class="small">
                  {#each layoutPlan.moves.filter((m) => !(m.same && m.copy)) as m (m.from + m.to)}
                    <li><code>{m.from}</code> {m.copy ? t('site.copied_to') : m.same ? t('site.already_at') : '→'} <code>{m.to}</code></li>
                  {/each}
                </ul>
              </details>
            {/if}
            <p class="muted small">{t('site.preview_stops')}</p>
            <div class="row">
              <button class="primary" onclick={switchLayout} disabled={!!busy || !!layoutPlan.conflicts?.length}>
                {busy === 'layout' ? t('site.changing') : t('site.layout.change')}
              </button>
              <button onclick={() => (layoutPlan = null)} disabled={!!busy}>{t('common.cancel')}</button>
            </div>
          </dd>
        {/if}
        <dt>Hugo</dt>
        <dd>{#if st.hugo}<code>{st.hugo}</code>{:else}<span class="error">{t('site.not_found')}</span>{/if}</dd>
        <dt>{t('site.theme')}</dt>
        <dd>{st.theme || t('site.none')}{#if st.theme_source}<br /><span class="muted small">{st.theme_source}</span>{/if}</dd>
        <dt>{t('site.preview')}</dt>
        <dd>
          {#each st.previews ?? [] as p (p.url)}
            <div>
              {#if p.section}<span class="muted">{p.section}</span>{/if}
              <a href={p.url} onclick={(e) => { e.preventDefault(); UI.OpenURL(p.url) }}>{p.url}</a>
            </div>
          {:else}<span class="muted">{t('site.stopped')}</span>{/each}
        </dd>
      </dl>
      {#each st.warnings ?? [] as w (w)}<p class="warn">{w}</p>{/each}
      {#if st.error}<p class="error">{st.error}</p>{/if}
      <div class="row actions">
        <button class="primary" onclick={runBuild} disabled={!!busy || !st.sections?.length || dirty}>
          {busy === 'build' ? t('site.building') : t('site.build')}
        </button>
        {#if st.serving}
          <button onclick={refresh} disabled={!!busy || dirty} title={t('site.refresh.title')}>
            {busy === 'refresh' ? t('site.updating') : t('site.update_preview')}
          </button>
          <button onclick={stop} disabled={!!busy}>{t('site.stop_preview')}</button>
        {:else}
          <button onclick={preview} disabled={!!busy || !st.sections?.length || dirty} title={t('site.serve.title')}>
            {busy === 'serve' ? t('site.starting') : t('site.serve')}
          </button>
        {/if}
        <button onclick={() => act('', () => SiteService.OpenFolder())} disabled={!!busy}><FolderOpen size={14} /> {t('site.show_files')}</button>
        <button onclick={() => editConfig('')} disabled={!!busy} title={domains ? t('site.config.title_shared') : t('site.config.title')}>
          <FileCog size={14} /> {domains ? t('site.edit_config_yaml') : t('site.edit_hugo')}
        </button>
      </div>
      {#if dirty}<p class="muted small">{t('site.save_sections_first')}.</p>{/if}
      {#if build}
        <p class="muted small">
          {t(build.missing ? 'site.last_build_missing' : 'site.last_build', { pages: build.pages, written: build.written, removed: build.removed, missing: build.missing })}
        </p>
        {#each build.notes ?? [] as n (n)}
          <p class="muted small">{n}</p>
        {/each}
        {#if build.output.trim()}
          <details><summary>{t('site.hugo_output')}</summary><pre>{build.output}</pre></details>
        {/if}
      {/if}
    </section>

    {#if cfg}
      <section>
        <h3>{cfg.section ? t('site.config_of', { name: cfg.section }) : t('site.hugo_config')}</h3>
        <span class="muted small"><code>{cfg.path}</code>{cfg.section
            ? t('site.config.section')
            : domains
              ? t('site.config.shared')
              : ''}
          {@html t('site.config.params', {
            title: '<code>title</code>',
            description: '<code>params.description</code>',
            license: '<code>params.license</code>',
            shared: cfg.section ? t('site.config.in_shared') : '',
          })}</span
        >
        <textarea class="config" bind:value={cfgText} spellcheck="false" rows="14" aria-label={t('site.config_text')}></textarea>
        <div class="row">
          <button class="primary" onclick={saveConfig} disabled={!!busy || cfgText === cfg.text}>
            {busy === 'config' ? t('pagefiles.saving') : t('site.save_config')}
          </button>
          <button onclick={() => (cfg = null)} disabled={!!busy}>{t('common.close')}</button>
        </div>
      </section>
    {/if}

    <section>
      <h3>{t('site.theme')}</h3>
      <form
        class="form"
        onsubmit={(e) => {
          e.preventDefault()
          installTheme(themeSrc)
        }}
      >
        <div class="row">
          <input bind:value={themeSrc} placeholder={t('site.theme.ph')} aria-label={t('site.theme.source')} />
          <button type="button" onclick={() => chooseTheme('file')} disabled={!!busy}><FileArchive size={14} /> {t('site.archive')}</button>
          <button type="button" onclick={() => chooseTheme('folder')} disabled={!!busy}><FolderOpen size={14} /> {t('site.folder_btn')}</button>
        </div>
        <div class="row">
          <button type="submit" disabled={!!busy || !themeSrc.trim()}>{busy === 'theme' ? t('site.installing') : t('site.install')}</button>
          {#if st.theme_source}
            <button type="button" onclick={() => installTheme('')} disabled={!!busy} title={st.theme_source}>{t('site.reinstall')}</button>
          {/if}
        </div>
        <span class="muted small">{t('site.theme.hint')}</span>
      </form>
    </section>

    <section>
      <h3>{t('site.sections')}</h3>
      {#each sections as s, i (i)}
        {@const home = isHome(s, i, domains)}
        <fieldset class="section">
          <div class="row">
            <label>{domains ? t('site.name') : t('site.path')} <input bind:value={s.name} placeholder="notes" readonly={home}
                title={home ? t('site.home_title') : undefined} /></label>
            <label>{t('site.title')} <input bind:value={s.title} placeholder={s.name} /></label>
            {#if domains}
              <label class="port">
                {t('site.port')}
                <input type="number" min="1" max="65535" placeholder={String(1313 + i)}
                  value={s.port || ''} oninput={(e) => (s.port = Number(e.currentTarget.value) || 0)} />
              </label>
            {/if}
            <span class="spacer"></span>
            {#if !home}
              <IconButton icon={Trash} kind="danger" label={t('site.remove_section')} onclick={() => (sections = sections.filter((_, j) => j !== i))} />
            {/if}
          </div>
          {#if isPage(s)}
            <div class="row">
              <span class="muted small">
                {@html t(home ? 'site.page.home' : 'site.page.section', {
                  ex: '<code>example.org</code>',
                  base: '<code>baseURL</code>',
                  file: `<code>${esc(domains ? `sections/${s.name}/content/_index.md` : `content/${s.name}/_index.md`)}</code>`,
                })}
              </span>
              <span class="spacer"></span>
              <button onclick={() => (filesOf = filesOf === s.name ? '' : s.name)} disabled={!!busy || dirty}
                title={dirty ? t('site.save_sections_first') : t('site.page.files.title')}>
                <FilePen size={14} /> {filesOf === s.name ? t('site.close_files') : t('site.pages_files')}
              </button>
            </div>
            {#if filesOf === s.name && !dirty}
              <PageFiles section={s.name} {domains} preview={sectionPreview(s.name)} />
            {/if}
          {:else}
          <div class="nbs">
            <span class="muted">{t('site.types')}</span>
            {#each publishableTypes as ty (ty)}
              <label class="check">
                <input
                  type="checkbox"
                  checked={(s.types ?? []).includes(ty)}
                  onchange={(e) => (s.types = toggle(s.types, ty, e.currentTarget.checked))}
                />
                {typeName(ty)}
              </label>
            {/each}
            {#if !s.types?.length}<span class="muted small">{t('site.every_type')}</span>{/if}
          </div>
          <div class="nbs">
            <span class="muted">{t('site.notebooks')}</span>
            {#each notebooks as n (n.slug)}
              <label class="check">
                <input
                  type="checkbox"
                  checked={(s.notebooks ?? []).includes(n.slug)}
                  onchange={(e) => (s.notebooks = toggle(s.notebooks, n.slug, e.currentTarget.checked))}
                />
                {n.name}
              </label>
            {/each}
            {#if !s.notebooks?.length}<span class="muted small">{t('site.every_notebook')}</span>{/if}
          </div>
          <div class="row">
            <label class="check"><input type="checkbox" bind:checked={s.include_archived} /> {t('site.archived')}</label>
            <span class="spacer"></span>
            <button onclick={() => editIntro(s.name)} disabled={!!busy || dirty}
              title={dirty ? t('site.save_sections_first') : t('site.intro.title')}>
              <FilePen size={14} /> {intro?.section === s.name ? t('site.close_intro') : t('site.intro')}
            </button>
          </div>
          {#if intro?.section === s.name && !dirty}
            <textarea class="config" bind:value={introText} spellcheck="true" rows="10" aria-label={t('site.intro_of', { name: s.name })}></textarea>
            <span class="muted small">
              {@html t('site.intro.hint', {
                name: esc(s.title || s.name),
                dashes: '<code>---</code>',
                title: '<code>title</code>',
                description: '<code>description</code>',
                file: `<code title="${esc(intro.file)}">${esc(domains ? `sections/${s.name}/content/${s.name}/_index.md` : `content/${s.name}/_index.md`)}</code>`,
              })}
            </span>
            <div class="row">
              <button class="primary" onclick={saveIntro} disabled={!!busy || introText === intro.text}>
                {busy === 'intro' ? t('pagefiles.saving') : t('site.save_intro')}
              </button>
            </div>
          {/if}
          {/if}
          <div class="row">
            {#if domains}
              <span class="muted small">
                {@html t('site.own_site', {
                  dir: `<code>sections/${esc(s.name)}/</code>`,
                  out: `<code>public/${esc(s.name)}/</code>`,
                  port: String(previewPort(sections, i)),
                })}
              </span>
              <span class="spacer"></span>
              <button onclick={() => editConfig(s.name)} disabled={!!busy || dirty} title={dirty ? t('site.save_sections_first') : ''}>
                <FileCog size={14} /> {t('site.edit_config_yaml')}
              </button>
            {:else}
              <span class="muted small">{@html t('site.at', { path: `<code>/${esc(s.name)}/</code>` })}</span>
            {/if}
          </div>
        </fieldset>
      {/each}
      <p class="muted small">
        {t('site.sections.rule')}
      </p>
      {#each problems as p (p)}<p class="error small">{p}</p>{/each}
      <div class="row">
        <button onclick={addSection} disabled={!!busy}><Plus size={14} /> {t('site.add_section')}</button>
        <button onclick={addPageSection} disabled={!!busy}><Plus size={14} /> {t('site.add_page_section')}</button>
        <button class="primary" onclick={saveSections} disabled={!!busy || !dirty || problems.length > 0}>
          {busy === 'sections' ? t('pagefiles.saving') : t('site.save_sections')}
        </button>
        {#if dirty}<button onclick={() => (sections = structuredClone(st?.sections ?? []))}>{t('site.undo')}</button>{/if}
      </div>
    </section>

    <section>
      <h3>{t('site.on_site')} <span class="muted">({st.pages?.length ?? 0})</span></h3>
      {#if st.pages?.length}
        <ul class="pages">
          {#each st.pages as p (p.id)}
            <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{p.url}</span></li>
          {/each}
        </ul>
      {:else}
        <p class="muted">{t('site.nothing')}</p>
      {/if}
      {#if st.elsewhere?.length}
        <details>
          <summary>{t('site.elsewhere', { n: st.elsewhere.length })}</summary>
          <ul class="pages">
            {#each st.elsewhere as p (p.id)}
              <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{typeName(p.type)}</span></li>
            {/each}
          </ul>
        </details>
      {/if}
    </section>
  {/if}
</div>

<style>
  .website {
    display: grid;
    gap: 0.75rem;
    max-width: 56rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  .row input {
    flex: 1;
    min-width: 12rem;
    color: var(--fg);
    font-size: 1rem;
  }
  .row button {
    display: inline-flex;
    align-items: center;
    gap: 0.4em;
    white-space: nowrap;
    font-size: 1rem;
  }
  .spacer {
    flex: 1;
  }
  section {
    border-top: 1px solid var(--border);
    padding-top: 0.75rem;
    display: grid;
    gap: 0.5rem;
  }
  h3 {
    margin: 0 0 0.2rem;
    font-size: 1.05em;
  }
  dl {
    display: grid;
    grid-template-columns: 8rem 1fr;
    gap: 0.3rem 1rem;
    margin: 0;
  }
  dt {
    color: var(--fg-muted);
  }
  dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  fieldset {
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
    display: grid;
    gap: 0.4rem;
  }
  .section label:not(.check) {
    display: flex;
    gap: 0.4rem;
    align-items: center;
    flex: 1;
  }
  .nbs {
    display: flex;
    flex-wrap: wrap;
    gap: 0.2rem 1rem;
  }
  .port input {
    width: 6rem;
    min-width: 0;
    flex: 0 0 auto;
  }
  textarea.config {
    width: 100%;
    box-sizing: border-box;
    font-family: var(--mono, monospace);
    font-size: 0.9em;
    color: var(--fg);
  }
  .pages {
    margin: 0;
    padding-left: 1.2rem;
  }
  .warn {
    color: var(--warn);
    margin: 0;
  }
  pre {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    margin: 0;
    font-size: 0.85em;
  }
  details summary {
    cursor: pointer;
    color: var(--fg-muted);
  }
  :global(html.mobile) dl {
    grid-template-columns: 1fr;
    gap: 0;
  }
  .layout-plan {
    display: flex;
    flex-direction: column;
    gap: 0.3rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }
  .layout-plan p {
    margin: 0;
  }
  .layout-plan ul {
    max-height: 16rem;
    overflow: auto;
    margin: 0.3rem 0;
    padding-left: 1.2rem;
  }
</style>
