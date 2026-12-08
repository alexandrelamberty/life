<script lang="ts">
  // Settings → Website: a Hugo site of the items marked published (decision
  // 0042), as `life site` makes it. The folder is this device's; site.toml
  // in it says which notebooks feed which section; the theme comes from git,
  // an archive or a folder. Build writes public/; Preview runs hugo server.
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash'
  import IconButton from './IconButton.svelte'
  import {
    ItemService,
    SiteService,
    UI,
    events,
    message,
    on,
    type Collection,
    type SiteBuild,
    type SiteSection,
    type SiteState,
  } from '../lib/api'
  import { itemHref } from '../lib/route'
  import { app } from '../lib/state.svelte'
  import { itemTypes } from '../lib/route'
  import { newSection, sameSections, sectionProblems, toggle } from '../lib/website'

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
    on(events.siteServer, (url: string) => {
      if (st) st.serving = url
    }),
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
    const s = await act('create', () => SiteService.Create(title, baseURL, createNotebooks))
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

  async function saveSections() {
    const s = await act('sections', () => SiteService.SaveSections(sections))
    if (s) {
      st = s
      sections = structuredClone(s.sections ?? [])
      app.notify('Sections saved')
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
      if (st) st.serving = url
      UI.OpenURL(url)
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
  let problems = $derived(sectionProblems(sections))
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
        <label>
          Address
          <input bind:value={baseURL} placeholder="http://localhost:1313/" />
          <span class="muted small">Where the site will be served from (Hugo's baseURL); change it later in hugo.toml.</span>
        </label>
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
        <dt>Hugo</dt>
        <dd>{#if st.hugo}<code>{st.hugo}</code>{:else}<span class="error">not found</span>{/if}</dd>
        <dt>Theme</dt>
        <dd>{st.theme || 'none'}{#if st.theme_source}<br /><span class="muted small">{st.theme_source}</span>{/if}</dd>
        <dt>Preview</dt>
        <dd>
          {#if st.serving}
            <a href={st.serving} onclick={(e) => { e.preventDefault(); UI.OpenURL(st!.serving) }}>{st.serving}</a>
          {:else}<span class="muted">stopped</span>{/if}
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
      </div>
      {#if dirty}<p class="muted small">Save the sections first.</p>{/if}
      {#if build}
        <p class="muted small">
          Last build: {build.pages} pages, {build.written} files written, {build.removed} removed{build.missing
            ? `, ${build.missing} attachment files missing on this device`
            : ''}.
        </p>
        {#if build.output.trim()}
          <details><summary>Hugo's output</summary><pre>{build.output}</pre></details>
        {/if}
      {/if}
    </section>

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
        <fieldset class="section">
          <div class="row">
            <label>Path <input bind:value={s.name} placeholder="notes" /></label>
            <label>Title <input bind:value={s.title} placeholder={s.name} /></label>
            <span class="spacer"></span>
            <IconButton icon={Trash} kind="danger" label="Remove the section" onclick={() => (sections = sections.filter((_, j) => j !== i))} />
          </div>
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
          <label class="check"><input type="checkbox" bind:checked={s.include_archived} /> include archived items</label>
          <span class="muted small">At <code>/{s.name}/</code></span>
        </fieldset>
      {/each}
      <p class="muted small">An item goes to the first section whose types and notebooks match; a section with nothing published is left out of the site.</p>
      {#each problems as p (p)}<p class="error small">{p}</p>{/each}
      <div class="row">
        <button onclick={addSection} disabled={!!busy}><Plus size={14} /> Add section</button>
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
</style>
