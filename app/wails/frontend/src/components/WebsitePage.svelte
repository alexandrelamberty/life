<script lang="ts">
  // Settings → Website: a Hugo site of the items marked published (decision
  // 0042), as `life site` makes it. The folder is this device's; site.toml
  // in it says which items feed which section (a page section takes none);
  // the theme comes from git, an archive or a folder. Build writes public/;
  // Preview runs hugo server. With layout domains every section is a Hugo
  // site of its own, with its own config.yaml and preview server.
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
  import { itemTypes } from '../lib/route'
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
    const d = await act('', () => UI.ChooseFolder('Website folder'))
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
      app.notify('Site created')
    }
  }

  async function chooseTheme(kind: 'file' | 'folder') {
    const p = await act('', () =>
      kind === 'file' ? UI.ChooseFile('Theme archive (.zip, .tar.gz)') : UI.ChooseFolder('Theme folder'),
    )
    if (p) themeSrc = p
  }

  async function installTheme(src: string) {
    const s = await act('theme', () => SiteService.InstallTheme(src.trim()))
    if (s) {
      st = s
      themeSrc = ''
      app.notify(`Theme ${s.theme} installed`)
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
        (await confirmDialog({ title: 'Drop the changes to the introduction?', confirm: 'Drop', cancel: 'Keep editing', danger: true }))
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
      app.notify(sectionPreview(f.section) ? 'Introduction saved: the preview shows it' : 'Introduction saved: the next build uses it')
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
      app.notify('Config saved: the next build uses it')
      load()
    }
  }

  async function saveSections() {
    const s = await act('sections', () => SiteService.SaveSections(sections))
    if (s) {
      st = s
      sections = structuredClone(s.sections ?? [])
      app.notify('Sections saved')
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
      app.notify(to === 'domains' ? 'Now a site per section: build it to see the result' : 'Now one site: build it to see the result')
    }
  }

  async function runBuild() {
    const b = await act('build', () => SiteService.Build())
    if (b) {
      build = b
      app.notify(`Site built: ${b.pages} pages in ${b.public}`, b.missing > 0)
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
    if (b) app.notify(`Content updated: ${b.written} files written, ${b.removed} removed`)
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
    Builds a static website with <a href="https://gohugo.io" onclick={(e) => { e.preventDefault(); UI.OpenURL('https://gohugo.io') }}>Hugo</a>
    from the items you publish (the globe button on an item), like <code>life site build</code>. Each section takes the
    published items of its types (and notebooks, if you choose some). Hugo must be installed on this computer.
  </p>

  <form
    class="form"
    onsubmit={(e) => {
      e.preventDefault()
      useDir()
    }}
  >
    <label>
      Site folder
      <div class="row">
        <input bind:value={dir} placeholder="~/sites/garden" />
        <button type="button" onclick={chooseDir} disabled={!!busy}><FolderOpen size={14} /> Choose folder…</button>
        <button type="submit" disabled={!!busy || !dir.trim() || dir.trim() === st?.dir}>Use</button>
      </div>
      <span class="muted small">An empty folder becomes a new site; a folder made with <code>life site init</code> is opened.</span>
    </label>
  </form>

  {#if error}<pre class="error">{error}</pre>{/if}

  {#if st?.dir && !st.exists}
    <section>
      <h3>New site in <code>{st.dir}</code></h3>
      <form class="form" onsubmit={create}>
        <label>Title <input bind:value={title} placeholder="My site" /></label>
        <fieldset>
          <legend>Layout</legend>
          <label class="check">
            <input type="radio" name="layout" value="single" bind:group={layout} />
            One site: every section a folder of it (/notes/, /projects/, …)
          </label>
          <label class="check">
            <input type="radio" name="layout" value="domains" bind:group={layout} />
            A site per section, each for a (sub)domain of its own, with a page section “home” first
          </label>
        </fieldset>
        {#if layout === 'single'}
          <label>
            Address
            <input bind:value={baseURL} placeholder="http://localhost:1313/" />
            <span class="muted small">Where the site will be served from (Hugo's baseURL); change it later in hugo.toml.</span>
          </label>
        {:else}
          <p class="muted small">
            Each section gets <code>sections/&lt;name&gt;/config.yaml</code>: set its address (baseURL) there. Every
            section shares the site's <code>config.yaml</code> (theme, params).
          </p>
        {/if}
        <p class="muted small">
          The site gets a section per type (/notes/, /projects/, /articles/, …) with the items you publish, whatever
          their notebook; a type with nothing published is left out. Or tick notebooks to make a section per notebook
          instead.
        </p>
        <fieldset>
          <legend>Sections per notebook instead (optional)</legend>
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
        <div class="row"><button class="primary" type="submit" disabled={!!busy}>{busy === 'create' ? 'Creating…' : 'Create site'}</button></div>
      </form>
    </section>
  {/if}

  {#if st?.exists}
    <section>
      <h3>Site</h3>
      <dl>
        <dt>Layout</dt>
        <dd>
          {domains ? 'a site per section (domains)' : 'one site'}
          {#if !layoutPlan}
            <button class="link" onclick={planLayout} disabled={!!busy || dirty}
              title={dirty ? 'Save the sections first' : 'See what moves before anything changes'}>Change layout…</button>
          {/if}
        </dd>
        {#if layoutPlan}
          <dt></dt>
          <dd class="layout-plan">
            <strong>{layoutPlan.to === 'domains' ? 'To a site per section' : 'To one site'}</strong>
            {#each layoutPlan.notes ?? [] as n (n)}<p class="muted small">{n}</p>{/each}
            {#each layoutPlan.conflicts ?? [] as c (c)}<p class="error small">In the way: {c}</p>{/each}
            {#if layoutPlan.moves?.length}
              <details>
                <summary>{layoutPlan.moves.filter((m) => !(m.same && m.copy)).length} files move or are copied</summary>
                <ul class="small">
                  {#each layoutPlan.moves.filter((m) => !(m.same && m.copy)) as m (m.from + m.to)}
                    <li><code>{m.from}</code> {m.copy ? 'copied to' : m.same ? 'already at' : '→'} <code>{m.to}</code></li>
                  {/each}
                </ul>
              </details>
            {/if}
            <p class="muted small">The preview stops. Build the site afterwards.</p>
            <div class="row">
              <button class="primary" onclick={switchLayout} disabled={!!busy || !!layoutPlan.conflicts?.length}>
                {busy === 'layout' ? 'Changing…' : 'Change layout'}
              </button>
              <button onclick={() => (layoutPlan = null)} disabled={!!busy}>Cancel</button>
            </div>
          </dd>
        {/if}
        <dt>Hugo</dt>
        <dd>{#if st.hugo}<code>{st.hugo}</code>{:else}<span class="error">not found</span>{/if}</dd>
        <dt>Theme</dt>
        <dd>{st.theme || 'none'}{#if st.theme_source}<br /><span class="muted small">{st.theme_source}</span>{/if}</dd>
        <dt>Preview</dt>
        <dd>
          {#each st.previews ?? [] as p (p.url)}
            <div>
              {#if p.section}<span class="muted">{p.section}</span>{/if}
              <a href={p.url} onclick={(e) => { e.preventDefault(); UI.OpenURL(p.url) }}>{p.url}</a>
            </div>
          {:else}<span class="muted">stopped</span>{/each}
        </dd>
      </dl>
      {#each st.warnings ?? [] as w (w)}<p class="warn">{w}</p>{/each}
      {#if st.error}<p class="error">{st.error}</p>{/if}
      <div class="row actions">
        <button class="primary" onclick={runBuild} disabled={!!busy || !st.sections?.length || dirty}>
          {busy === 'build' ? 'Building…' : 'Build site'}
        </button>
        {#if st.serving}
          <button onclick={refresh} disabled={!!busy || dirty} title="Write the content again so the preview shows changed items">
            {busy === 'refresh' ? 'Updating…' : 'Update preview'}
          </button>
          <button onclick={stop} disabled={!!busy}>Stop preview</button>
        {:else}
          <button onclick={preview} disabled={!!busy || !st.sections?.length || dirty} title="Run hugo server on this computer and open it in the browser">
            {busy === 'serve' ? 'Starting…' : 'Preview in browser'}
          </button>
        {/if}
        <button onclick={() => act('', () => SiteService.OpenFolder())} disabled={!!busy}><FolderOpen size={14} /> Show files</button>
        <button onclick={() => editConfig('')} disabled={!!busy} title="Hugo's settings of the site{domains ? ', shared by every section' : ''}">
          <FileCog size={14} /> Edit {domains ? 'config.yaml' : 'Hugo config'}
        </button>
      </div>
      {#if dirty}<p class="muted small">Save the sections first.</p>{/if}
      {#if build}
        <p class="muted small">
          Last build: {build.pages} pages, {build.written} files written, {build.removed} removed{build.missing
            ? `, ${build.missing} attachment files missing on this device`
            : ''}.
        </p>
        {#each build.notes ?? [] as n (n)}
          <p class="muted small">{n}</p>
        {/each}
        {#if build.output.trim()}
          <details><summary>Hugo's output</summary><pre>{build.output}</pre></details>
        {/if}
      {/if}
    </section>

    {#if cfg}
      <section>
        <h3>{cfg.section ? `Config of “${cfg.section}”` : 'Hugo config'}</h3>
        <span class="muted small"><code>{cfg.path}</code>{cfg.section
            ? ' — merged over the shared config.yaml; set baseURL to where this section is published.'
            : domains
              ? ' — shared by every section; each section’s own config.yaml overrides it.'
              : ''}
          The site's name, slogan and license are Hugo's <code>title</code>, <code>params.description</code> and
          <code>params.license</code>{cfg.section ? ' (set them in the shared config)' : ''}. The menu
          (params.navigation, menus.main) is generated from the sections at each build; a menu you set here replaces
          it.</span>
        <textarea class="config" bind:value={cfgText} spellcheck="false" rows="14" aria-label="Config text"></textarea>
        <div class="row">
          <button class="primary" onclick={saveConfig} disabled={!!busy || cfgText === cfg.text}>
            {busy === 'config' ? 'Saving…' : 'Save config'}
          </button>
          <button onclick={() => (cfg = null)} disabled={!!busy}>Close</button>
        </div>
      </section>
    {/if}

    <section>
      <h3>Theme</h3>
      <form
        class="form"
        onsubmit={(e) => {
          e.preventDefault()
          installTheme(themeSrc)
        }}
      >
        <div class="row">
          <input bind:value={themeSrc} placeholder="https://github.com/user/theme, an archive, or a folder" aria-label="Theme source" />
          <button type="button" onclick={() => chooseTheme('file')} disabled={!!busy}><FileArchive size={14} /> Archive…</button>
          <button type="button" onclick={() => chooseTheme('folder')} disabled={!!busy}><FolderOpen size={14} /> Folder…</button>
        </div>
        <div class="row">
          <button type="submit" disabled={!!busy || !themeSrc.trim()}>{busy === 'theme' ? 'Installing…' : 'Install theme'}</button>
          {#if st.theme_source}
            <button type="button" onclick={() => installTheme('')} disabled={!!busy} title={st.theme_source}>Reinstall (update)</button>
          {/if}
        </div>
        <span class="muted small">A git URL is cloned; a .zip or .tar.gz is unpacked; a folder is copied. The new theme replaces the old one.</span>
      </form>
    </section>

    <section>
      <h3>Sections</h3>
      {#each sections as s, i (i)}
        {@const home = isHome(s, i, domains)}
        <fieldset class="section">
          <div class="row">
            <label>{domains ? 'Name' : 'Path'} <input bind:value={s.name} placeholder="notes" readonly={home}
                title={home ? 'The main domain’s site: always “home”' : undefined} /></label>
            <label>Title <input bind:value={s.title} placeholder={s.name} /></label>
            {#if domains}
              <label class="port">
                Port
                <input type="number" min="1" max="65535" placeholder={String(1313 + i)}
                  value={s.port || ''} oninput={(e) => (s.port = Number(e.currentTarget.value) || 0)} />
              </label>
            {/if}
            <span class="spacer"></span>
            {#if !home}
              <IconButton icon={Trash} kind="danger" label="Remove the section" onclick={() => (sections = sections.filter((_, j) => j !== i))} />
            {/if}
          </div>
          {#if isPage(s)}
            <div class="row">
              <span class="muted small">
                {#if home}
                  The main domain’s site (such as <code>example.org</code>), always first: set its address as
                  <code>baseURL</code> in its config.yaml. A page section:
                {:else}
                  Page section:
                {/if}
                no items, you write its page
                (<code>{domains ? `sections/${s.name}/content/_index.md` : `content/${s.name}/_index.md`}</code>); the menu
                links to it.
              </span>
              <span class="spacer"></span>
              <button onclick={() => (filesOf = filesOf === s.name ? '' : s.name)} disabled={!!busy || dirty}
                title={dirty ? 'Save the sections first' : 'Its pages, their files and data files'}>
                <FilePen size={14} /> {filesOf === s.name ? 'Close files' : 'Pages and files'}
              </button>
            </div>
            {#if filesOf === s.name && !dirty}
              <PageFiles section={s.name} {domains} preview={sectionPreview(s.name)} />
            {/if}
          {:else}
          <div class="nbs">
            <span class="muted">Types</span>
            {#each itemTypes as t (t)}
              <label class="check">
                <input
                  type="checkbox"
                  checked={(s.types ?? []).includes(t)}
                  onchange={(e) => (s.types = toggle(s.types, t, e.currentTarget.checked))}
                />
                {t}
              </label>
            {/each}
            {#if !s.types?.length}<span class="muted small">(every type)</span>{/if}
          </div>
          <div class="nbs">
            <span class="muted">Notebooks</span>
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
            {#if !s.notebooks?.length}<span class="muted small">(every notebook)</span>{/if}
          </div>
          <div class="row">
            <label class="check"><input type="checkbox" bind:checked={s.include_archived} /> include archived items</label>
            <span class="spacer"></span>
            <button onclick={() => editIntro(s.name)} disabled={!!busy || dirty}
              title={dirty ? 'Save the sections first' : 'Markdown shown before the list of items'}>
              <FilePen size={14} /> {intro?.section === s.name ? 'Close introduction' : 'Introduction'}
            </button>
          </div>
          {#if intro?.section === s.name && !dirty}
            <textarea class="config" bind:value={introText} spellcheck="true" rows="10" aria-label={`Introduction of ${s.name}`}></textarea>
            <span class="muted small">
              Shown before the list of {s.title || s.name}: Markdown, and the theme's shortcodes. Between the
              <code>---</code> lines, the section page's <code>title</code> and <code>description</code>. In
              <code title={intro.file}>{domains ? `sections/${s.name}/content/${s.name}/_index.md` : `content/${s.name}/_index.md`}</code>;
              once saved it is yours: builds never change it.
            </span>
            <div class="row">
              <button class="primary" onclick={saveIntro} disabled={!!busy || introText === intro.text}>
                {busy === 'intro' ? 'Saving…' : 'Save introduction'}
              </button>
            </div>
          {/if}
          {/if}
          <div class="row">
            {#if domains}
              <span class="muted small">
                A site of its own in <code>sections/{s.name}/</code>, built into <code>public/{s.name}/</code>, preview on
                port {previewPort(sections, i)}
              </span>
              <span class="spacer"></span>
              <button onclick={() => editConfig(s.name)} disabled={!!busy || dirty} title={dirty ? 'Save the sections first' : ''}>
                <FileCog size={14} /> Edit config.yaml
              </button>
            {:else}
              <span class="muted small">At <code>/{s.name}/</code></span>
            {/if}
          </div>
        </fieldset>
      {/each}
      <p class="muted small">
        An item goes to the first section whose types and notebooks match; a section with nothing published is left out
        of the site. A page section is always built. The menu lists the sections built, in this order.
      </p>
      {#each problems as p (p)}<p class="error small">{p}</p>{/each}
      <div class="row">
        <button onclick={addSection} disabled={!!busy}><Plus size={14} /> Add section</button>
        <button onclick={addPageSection} disabled={!!busy}><Plus size={14} /> Add page section</button>
        <button class="primary" onclick={saveSections} disabled={!!busy || !dirty || problems.length > 0}>
          {busy === 'sections' ? 'Saving…' : 'Save sections'}
        </button>
        {#if dirty}<button onclick={() => (sections = structuredClone(st?.sections ?? []))}>Undo changes</button>{/if}
      </div>
    </section>

    <section>
      <h3>On the site <span class="muted">({st.pages?.length ?? 0})</span></h3>
      {#if st.pages?.length}
        <ul class="pages">
          {#each st.pages as p (p.id)}
            <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{p.url}</span></li>
          {/each}
        </ul>
      {:else}
        <p class="muted">Nothing published for these sections yet: open an item and press its globe button.</p>
      {/if}
      {#if st.elsewhere?.length}
        <details>
          <summary>Published but no section takes them ({st.elsewhere.length})</summary>
          <ul class="pages">
            {#each st.elsewhere as p (p.id)}
              <li><a href={itemHref(p.type, p.id)}>{p.title}</a> <span class="muted small">{p.type}</span></li>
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
