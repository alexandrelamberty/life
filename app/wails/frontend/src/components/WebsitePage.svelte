<script lang="ts">
  // Settings → Website: the Hugo site of the website items and the items
  // marked published (decisions 0042, 0127), as `life site` makes it, in
  // three tabs (decision 0128). Site: this device's folder, a new site, the
  // Hugo found and the theme. Sections: which items feed which section,
  // edited one at a time in a dialog and saved at once; a page section
  // takes none and holds files you write. Advanced: the Hugo configs and
  // the layout (a site per section, decision 0052). Building and the
  // preview live in the Website area (SitePanel).
  import { esc, t, typesName } from '../lib/i18n.svelte'
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FileCog from '@lucide/svelte/icons/file-cog'
  import FileInput from '@lucide/svelte/icons/file-input'
  import FilePen from '@lucide/svelte/icons/file-pen'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Globe from '@lucide/svelte/icons/globe'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import IconButton from './IconButton.svelte'
  import PageFiles from './PageFiles.svelte'
  import SectionDialog from './SectionDialog.svelte'
  import Tabs from './ui/Tabs.svelte'
  import {
    ItemService,
    SiteService,
    UI,
    events,
    message,
    on,
    type Collection,
    type SiteConfigFile,
    type SiteLayoutPlan,
    type SitePageText,
    type SiteSection,
    type SiteState,
  } from '../lib/api'
  import { href } from '../lib/route'
  import { app, confirmDialog } from '../lib/state.svelte'
  import { canMove, isHome, isPage, moveSection, newPageSection, newSection, previewPort, takes } from '../lib/website'

  let st = $state<SiteState | null>(null)
  let notebooks: Collection[] = $state([])
  let dir = $state('')
  let busy = $state('')
  let error = $state('')
  let tab = $state('site')

  // New site
  let title = $state('')
  let baseURL = $state('')
  let createNotebooks: string[] = $state([])
  let layout = $state<'single' | 'domains'>('single')

  // The Hugo config being edited
  let cfg = $state<SiteConfigFile | null>(null)
  let cfgText = $state('')

  let themeSrc = $state('')

  let repo = $state('')

  async function setupGitHub(e: SubmitEvent) {
    e.preventDefault()
    const s = await act('github', () => SiteService.SetupGitHub(repo))
    if (s) {
      st = s
      app.notify(t('site.github.done', { repo: s.github }))
    }
  }

  // The section dialog: the list with the edited section at index.
  let editing = $state<{ list: SiteSection[]; index: number; isNew: boolean } | null>(null)

  async function load() {
    try {
      const s = await SiteService.State()
      st = s
      if (s && !dir) dir = s.dir
    } catch (e) {
      error = message(e)
    }
  }

  $effect(() => {
    void app.version // published marks and notebooks change
    load()
    ItemService.Notebooks().then((n) => (notebooks = n ?? []))
  })

  $effect(() => on(events.siteServer, () => load()))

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
      cfg = null
      intro = null
      filesOf = ''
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

  /** importPages moves the pages you wrote into Life as page items (decision 0129), after a look at the list. */
  async function importPages() {
    const dry = await act('import', () => SiteService.ImportPages(true))
    if (!dry) return
    const pages = dry.pages ?? []
    const skipped = (dry.skipped ?? []).map((s) => `${s.file}: ${s.reason}`)
    if (!pages.length) {
      app.notify(skipped.length ? t('site.import.none_skipped', { n: skipped.length }) : t('site.import.none'))
      return
    }
    const ok = await confirmDialog({
      title: t('site.import.q', { n: pages.length }),
      message: [pages.map((p) => p.file).join(', '), t('site.import.hint'), ...skipped].join('\n\n'),
      confirm: t('site.import.do'),
    })
    if (!ok) return
    const res = await act('import', () => SiteService.ImportPages(false))
    if (res) {
      app.notify(t('site.import.done', { n: res.pages?.length ?? 0 }))
      load()
    }
  }

  /** saveSections writes site.toml with the sections given; true when saved. */
  async function saveSections(list: SiteSection[]): Promise<boolean> {
    const s = await act('sections', () => SiteService.SaveSections(list))
    if (!s) return false
    st = s
    app.notify(t('site.sections_saved'))
    return true
  }

  function addSection(page: boolean) {
    const list = structuredClone($state.snapshot(sections)) as SiteSection[]
    list.push(page ? newPageSection(list) : newSection(list))
    editing = { list, index: list.length - 1, isNew: true }
  }

  function editSection(i: number) {
    editing = { list: structuredClone($state.snapshot(sections)) as SiteSection[], index: i, isNew: false }
  }

  async function saveEdited(list: SiteSection[]) {
    if (await saveSections(list)) editing = null
  }

  async function removeSection(i: number) {
    const s = sections[i]
    const ok = await confirmDialog({
      title: t('site.remove_section_q', { name: s.title || s.name }),
      message: t('site.remove_section.hint'),
      confirm: t('site.remove_section'),
      danger: true,
    })
    if (!ok) return
    if (filesOf === s.name) filesOf = ''
    if (intro?.section === s.name) intro = null
    await saveSections(sections.filter((_, j) => j !== i))
  }

  function move(i: number, d: -1 | 1) {
    saveSections(moveSection(sections, i, d, domains))
  }

  /** editConfig opens a Hugo config: the site's ('') or a section's own. */
  async function editConfig(section: string) {
    const f = await act('config', () => SiteService.ConfigFile(section))
    if (f) {
      cfg = f
      cfgText = f.text
      tab = 'advanced'
    }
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

  async function closeConfig() {
    if (cfg && cfgText !== cfg.text) {
      const drop = await confirmDialog({ title: t('site.drop_config'), confirm: t('pagefiles.drop'), cancel: t('pagefiles.keep'), danger: true })
      if (!drop) return
    }
    cfg = null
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
      filesOf = ''
    }
  }

  function toggleFiles(name: string) {
    filesOf = filesOf === name ? '' : name
    if (filesOf) intro = null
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
      layoutPlan = null
      cfg = null
      app.notify(to === 'domains' ? t('site.now_domains') : t('site.now_single'))
    }
  }

  let sections = $derived(st?.sections ?? [])
  let domains = $derived(st?.layout === 'domains')
  let counts = $derived.by(() => {
    const m = new Map<string, number>()
    for (const p of st?.pages ?? []) if (p.section) m.set(p.section, (m.get(p.section) ?? 0) + 1)
    return m
  })
  const typeLabel = (ty: string) => (ty === 'whiteboard' ? typesName('board') : typesName(ty))
  const nbLabel = (slug: string) => notebooks.find((n) => n.slug === slug)?.name || slug
  /** where says where a section is served: its path, or its own site. */
  const where = (s: SiteSection, i: number) => (domains ? `:${previewPort(sections, i)}` : `/${s.name}/`)
  let tabs = $derived([
    { id: 'site', label: t('site.tab.site') },
    { id: 'sections', label: t('site.tab.sections'), count: st?.exists ? sections.length : undefined },
    { id: 'advanced', label: t('site.tab.advanced') },
  ])
</script>

<div class="website">
  <div class="head">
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
    {#if st?.exists}
      <a class="area" href={href('website')}><Globe size={14} /> {t('site.open_area')}</a>
    {/if}
  </div>

  {#if st?.exists}
    <Tabs {tabs} bind:value={tab} label={t('site.tabs')} />
  {/if}

  {#if error}<pre class="error">{error}</pre>{/if}

  {#if tab === 'site' || !st?.exists}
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
          <p class="muted small">{t('site.sections.hint')}</p>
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
          <dd>{domains ? t('site.layout.is_domains') : t('site.layout.is_single')}</dd>
          <dt>Hugo</dt>
          <dd>{#if st.hugo}<code>{st.hugo}</code>{:else}<span class="error">{t('site.not_found')}</span>{/if}</dd>
          <dt>{t('site.theme')}</dt>
          <dd>{st.theme || t('site.none')}{#if st.theme_source}<br /><span class="muted small">{st.theme_source}</span>{/if}</dd>
          <dt>{t('site.on_site')}</dt>
          <dd>
            <a href={href('website')}>{t('site.pages_n', { n: st.pages?.length ?? 0 })}</a>
            {#if st.scheduled?.length}<span class="muted">· {t('site.scheduled_n', { n: st.scheduled.length })}</span>{/if}
          </dd>
        </dl>
        {#each st.warnings ?? [] as w (w)}<p class="warn">{w}</p>{/each}
        {#if st.error}<p class="error">{st.error}</p>{/if}
        <div class="row">
          <button onclick={() => act('', () => SiteService.OpenFolder())} disabled={!!busy}><FolderOpen size={14} /> {t('site.show_files')}</button>
          <button onclick={importPages} disabled={!!busy} title={t('site.import.title')}>
            <FileInput size={14} /> {busy === 'import' ? t('site.import.busy') : t('site.import')}
          </button>
        </div>
      </section>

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
        <h3>{t('site.github')}</h3>
        {#if st.github}
          {@const url = `https://github.com/${st.github}`}
          <p class="muted small">{t('site.github.ready')}</p>
          <dl>
            <dt>{t('site.github.repo')}</dt>
            <dd><a href={url} onclick={(e) => (e.preventDefault(), UI.OpenURL(url))}>{st.github}</a></dd>
          </dl>
          {#if st.images?.length}
            <table class="sections">
              <thead><tr><th>{t('site.github.image')}</th><th>{t('site.address')}</th><th>{t('site.github.port')}</th></tr></thead>
              <tbody>
                {#each st.images as i (i.name)}
                  <tr>
                    <td><code>{i.name}</code></td>
                    <td class:warn={i.local}>{i.address || t('site.none')}</td>
                    <td>{i.port}</td>
                  </tr>
                {/each}
              </tbody>
            </table>
            {#if st.images.some((i) => i.local)}<p class="warn small">{t('site.github.local')}</p>{/if}
          {:else}
            <p class="muted small">{t('site.github.no_images')}</p>
          {/if}
          <div class="row">
            <button onclick={() => act('', () => SiteService.OpenServerFiles())} disabled={!!busy}><FolderOpen size={14} /> {t('site.github.files')}</button>
          </div>
        {:else}
          <form class="form" onsubmit={setupGitHub}>
            <div class="row">
              <input bind:value={repo} placeholder={t('site.github.ph')} aria-label={t('site.github.repo')} />
              <button type="submit" disabled={!!busy || !repo.trim()}>{busy === 'github' ? t('site.github.busy') : t('site.github.connect')}</button>
            </div>
            <span class="muted small">{t('site.github.hint')}</span>
          </form>
        {/if}
      </section>
    {/if}
  {:else if tab === 'sections'}
    <p class="muted small">{t('site.sections.rule')}</p>
    <table class="sections">
      <thead>
        <tr>
          <th>{domains ? t('site.name') : t('site.path')}</th>
          <th>{t('site.takes')}</th>
          <th class="n">{t('site.pages')}</th>
          <th aria-label={t('site.actions')}></th>
        </tr>
      </thead>
      <tbody>
        {#each sections as s, i (s.name)}
          {@const home = isHome(s, i, domains)}
          <tr class:open={filesOf === s.name || intro?.section === s.name}>
            <td>
              <div class="name">
                <strong>{s.title || s.name}</strong>
                <span class="muted small"><code>{where(s, i)}</code></span>
              </div>
            </td>
            <td class="takes">{takes(s, typeLabel, nbLabel)}{#if s.include_archived}<span class="muted small"> · {t('site.with_archived')}</span>{/if}{#if s.no_menu}<span class="muted small"> · {t('site.not_in_menu')}</span>{/if}</td>
            <td class="n">{isPage(s) ? '' : (counts.get(s.name) ?? 0)}</td>
            <td class="acts">
              <IconButton icon={ArrowUp} label={t('site.move_up')} disabled={!!busy || !canMove(sections, i, -1, domains)} onclick={() => move(i, -1)} />
              <IconButton icon={ArrowDown} label={t('site.move_down')} disabled={!!busy || !canMove(sections, i, 1, domains)} onclick={() => move(i, 1)} />
              {#if isPage(s)}
                <IconButton icon={FilePen} label={filesOf === s.name ? t('site.close_files') : t('site.pages_files')} pressed={filesOf === s.name} disabled={!!busy} onclick={() => toggleFiles(s.name)} />
              {:else}
                <IconButton icon={FilePen} label={intro?.section === s.name ? t('site.close_intro') : t('site.intro')} pressed={intro?.section === s.name} disabled={!!busy} onclick={() => editIntro(s.name)} />
              {/if}
              {#if domains}
                <IconButton icon={FileCog} label={t('site.edit_config_yaml')} disabled={!!busy} onclick={() => editConfig(s.name)} />
              {/if}
              <IconButton icon={Pencil} label={t('site.edit_section')} disabled={!!busy} onclick={() => editSection(i)} />
              {#if !home}
                <IconButton icon={Trash} kind="danger" label={t('site.remove_section')} disabled={!!busy} onclick={() => removeSection(i)} />
              {/if}
            </td>
          </tr>
          {#if filesOf === s.name}
            <tr class="detail">
              <td colspan="4">
                <p class="muted small">
                  {@html t(home ? 'site.page.home' : 'site.page.section', {
                    ex: '<code>example.org</code>',
                    base: '<code>baseURL</code>',
                    file: `<code>${esc(domains ? `sections/${s.name}/content/_index.md` : `content/${s.name}/_index.md`)}</code>`,
                  })}
                </p>
                <PageFiles section={s.name} {domains} preview={sectionPreview(s.name)} />
              </td>
            </tr>
          {:else if intro?.section === s.name}
            <tr class="detail">
              <td colspan="4">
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
                  <button onclick={() => editIntro(s.name)} disabled={!!busy}>{t('common.close')}</button>
                </div>
              </td>
            </tr>
          {/if}
        {:else}
          <tr><td colspan="4" class="muted">{t('site.no_sections')}</td></tr>
        {/each}
      </tbody>
    </table>
    <div class="row">
      <button onclick={() => addSection(false)} disabled={!!busy}><Plus size={14} /> {t('site.add_section')}</button>
      <button onclick={() => addSection(true)} disabled={!!busy}><Plus size={14} /> {t('site.add_page_section')}</button>
    </div>
    {#if st.elsewhere?.length}
      <p class="warn small">{t('site.elsewhere', { n: st.elsewhere.length })} <a href={href('website')}>{t('site.see_area')}</a></p>
    {/if}
  {:else}
    <section class="first">
      <h3>{t('site.hugo_config')}</h3>
      {#if domains || !cfg}
      <div class="row">
        <button onclick={() => editConfig('')} disabled={!!busy} title={domains ? t('site.config.title_shared') : t('site.config.title')}>
          <FileCog size={14} /> {domains ? t('site.edit_config_yaml') : t('site.edit_hugo')}
        </button>
        {#if domains}
          {#each sections as s (s.name)}
            <button onclick={() => editConfig(s.name)} disabled={!!busy}><FileCog size={14} /> {s.name}</button>
          {/each}
        {/if}
      </div>
      {/if}
      {#if cfg}
        {#if domains}<h4>{cfg.section ? t('site.config_of', { name: cfg.section }) : t('site.config.shared_title')}</h4>{/if}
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
        <textarea class="config" bind:value={cfgText} spellcheck="false" rows="18" aria-label={t('site.config_text')}></textarea>
        <div class="row">
          <button class="primary" onclick={saveConfig} disabled={!!busy || cfgText === cfg.text}>
            {busy === 'config' ? t('pagefiles.saving') : t('site.save_config')}
          </button>
          <button onclick={closeConfig} disabled={!!busy}>{t('common.close')}</button>
        </div>
      {/if}
    </section>

    <section>
      <h3>{t('site.layout')}</h3>
      <p>
        {domains ? t('site.layout.is_domains') : t('site.layout.is_single')}
        {#if !layoutPlan}
          <button class="link" onclick={planLayout} disabled={!!busy} title={t('site.layout.see')}>{t('site.layout.change_ellipsis')}</button>
        {/if}
      </p>
      {#if layoutPlan}
        <div class="layout-plan">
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
        </div>
      {/if}
    </section>
  {/if}
</div>

{#if editing}
  <SectionDialog
    sections={editing.list}
    index={editing.index}
    isNew={editing.isNew}
    {domains}
    {notebooks}
    busy={busy === 'sections'}
    onsave={saveEdited}
    onclose={() => (editing = null)}
  />
{/if}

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
  textarea.config {
    width: 100%;
    box-sizing: border-box;
    font-family: var(--mono, monospace);
    font-size: 0.9em;
    color: var(--fg);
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
  .head {
    display: flex;
    gap: 1rem;
    align-items: baseline;
  }
  .head p {
    flex: 1;
    margin: 0;
  }
  .area {
    display: inline-flex;
    align-items: center;
    gap: 0.3em;
    white-space: nowrap;
  }
  section.first {
    border-top: none;
    padding-top: 0;
  }
  h4 {
    margin: 0.5rem 0 0;
    font-size: 1em;
  }
  table.sections {
    width: 100%;
    border-collapse: collapse;
  }
  .sections th {
    text-align: left;
    font-weight: 500;
    color: var(--fg-muted);
    font-size: 0.9em;
    padding: 0.3rem 0.5rem;
    border-bottom: 1px solid var(--border);
  }
  .sections td {
    padding: 0.4rem 0.5rem;
    border-bottom: 1px solid var(--border);
    vertical-align: middle;
  }
  .sections .name {
    display: flex;
    flex-direction: column;
  }
  .sections .n {
    text-align: right;
    width: 4rem;
    font-variant-numeric: tabular-nums;
  }
  .sections .acts {
    white-space: nowrap;
    text-align: right;
    width: 1%;
  }
  .sections tr.open td {
    border-bottom: none;
  }
  .sections tr.detail td {
    padding-top: 0;
  }
  .sections tr.detail td > * + * {
    margin-top: 0.5rem;
  }
  .sections .detail p {
    margin: 0;
  }
  .small.warn a {
    margin-left: 0.3em;
  }
  :global(html.mobile) .sections thead {
    display: none;
  }
  :global(html.mobile) .sections tr:not(.detail) {
    display: grid;
    grid-template-columns: 1fr auto;
  }
  :global(html.mobile) .sections tr:not(.detail) td {
    border-bottom: none;
  }
  :global(html.mobile) .sections .takes {
    grid-column: 1 / -1;
    padding-top: 0;
  }
  label.check {
    display: inline-flex;
    flex-direction: row;
    align-items: center;
    gap: 0.4em;
    color: var(--fg);
    font-size: 1rem;
  }
</style>
