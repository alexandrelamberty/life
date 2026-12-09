<script lang="ts">
  // The files of a page section (decision 0042): its page (content/_index.md),
  // pages under it (content/cv/index.md, at /cv/), the files they show, and
  // data files for the theme's shortcodes (data/movies.json). All are the
  // user's: builds never change them. Text files open in the editor below.
  import Copy from '@lucide/svelte/icons/copy'
  import FilePen from '@lucide/svelte/icons/file-pen'
  import FilePlus from '@lucide/svelte/icons/file-plus'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Trash from '@lucide/svelte/icons/trash'
  import IconButton from './IconButton.svelte'
  import { SiteService, UI, message, type SitePageFile, type SitePageText } from '../lib/api'
  import { app, confirmDialog } from '../lib/state.svelte'
  import { isPageFile, pageFolders, pageURL, shortcodeFor } from '../lib/website'

  let {
    section,
    domains,
    preview = '',
  }: {
    section: string
    domains: boolean
    /** the running preview's URL of the site that serves this section; "" = stopped */
    preview?: string
  } = $props()

  let files: SitePageFile[] = $state([])
  let open = $state<SitePageText | null>(null)
  let text = $state('')
  let busy = $state('')
  let error = $state('')
  let newPage = $state('')
  let newData = $state('')
  let folder = $state('content')

  let folders = $derived(pageFolders(files))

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

  async function list() {
    const fs = await act('list', () => SiteService.PageFiles(section))
    if (fs) files = fs
    if (!folders.includes(folder)) folder = 'content'
  }

  $effect(() => {
    void section
    list()
  })

  const dropChanges = (path: string) =>
    confirmDialog({ title: `Drop the changes to ${path}?`, confirm: 'Drop', cancel: 'Keep editing', danger: true })

  async function close() {
    if (open && (text === open.text || (await dropChanges(open.path)))) open = null
  }

  async function edit(path: string) {
    if (open && text !== open.text && !(await dropChanges(open.path))) return
    const f = await act('open', () => SiteService.ReadPageFile(section, path))
    if (f) {
      open = f
      text = f.text
    }
  }

  async function save() {
    if (!open) return
    const f = await act('save', () => SiteService.SavePageFile(section, open!.path, text))
    if (f) {
      open = f
      text = f.text
      app.notify(preview ? `${f.path} saved: the preview shows it` : `${f.path} saved: the next build uses it`)
      list()
    }
  }

  async function addPage(e: SubmitEvent) {
    e.preventDefault()
    const name = newPage.trim()
    if (!name) return
    const slug = name.toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '')
    const rel = await act('page', () => SiteService.NewSubpage(section, slug, name))
    if (rel) {
      newPage = ''
      await list()
      folder = rel.split('/').slice(0, -1).join('/')
      edit(rel)
    }
  }

  async function addData(e: SubmitEvent) {
    e.preventDefault()
    let name = newData.trim()
    if (!name) return
    if (!/\.(json|ya?ml|toml)$/i.test(name)) name += '.json'
    const path = `data/${name}`
    if (files.some((f) => f.path === path)) {
      edit(path)
      return
    }
    const starter = name.endsWith('.json') ? '[\n  {"title": ""}\n]\n' : name.endsWith('.toml') ? '' : '- title: ""\n'
    const f = await act('data', () => SiteService.SavePageFile(section, path, starter))
    if (f) {
      newData = ''
      await list()
      edit(path)
    }
  }

  async function addFiles() {
    const paths = await act('choose', () => UI.ChooseFiles(folder === 'data' ? 'Data files (.json, .yaml, .toml)' : 'Files for the page'))
    if (!paths?.length) return
    const added = await act('add', () => SiteService.AddPageFiles(section, folder, paths))
    await list()
    if (added?.length) app.notify(`Added ${added.join(', ')}`)
  }

  async function remove(path: string) {
    if (!(await confirmDialog({ title: `Delete ${path}?`, message: 'It is not in the trash afterwards.', confirm: 'Delete', danger: true }))) return
    const ok = await act('remove', async () => {
      await SiteService.RemovePageFile(section, path)
      return true
    })
    if (ok) {
      if (open?.path === path) open = null
      list()
    }
  }

  async function copy(s: string) {
    await navigator.clipboard.writeText(s)
    app.notify(`Copied ${s}`)
  }

  function size(n: number): string {
    return n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(0)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`
  }

  function href(path: string): string | null {
    const u = pageURL(path, section, domains)
    return u && preview ? preview.replace(/\/$/, '') + u : null
  }

  /** depth indents a file under its folder. */
  function depth(path: string): number {
    return path.split('/').length - 2
  }
</script>

<div class="pagefiles">
  {#if error}<p class="error small">{error}</p>{/if}
  <ul>
    {#each files as f (f.path)}
      {@const sc = shortcodeFor(f, files)}
      {@const url = pageURL(f.path, section, domains)}
      {@const link = href(f.path)}
      <li class:open={open?.path === f.path} style="padding-left: {depth(f.path) * 1.1}rem">
        <span class="name">
          {#if f.text}
            <button class="link" onclick={() => edit(f.path)} disabled={!!busy}>{f.path}</button>
          {:else}{f.path}{/if}
        </span>
        {#if url}
          {#if link}
            <a class="muted small" href={link} onclick={(e) => { e.preventDefault(); UI.OpenURL(link) }}>{url}</a>
          {:else}<span class="muted small">{url}</span>{/if}
        {:else if f.size || !isPageFile(f.path)}
          <span class="muted small">{size(f.size)}</span>
        {/if}
        <span class="spacer"></span>
        {#if sc}<IconButton icon={Copy} size={14} label={`Copy ${sc}`} onclick={() => copy(sc)} />{/if}
        {#if f.text}<IconButton icon={FilePen} size={14} label="Edit" onclick={() => edit(f.path)} disabled={!!busy} />{/if}
        {#if f.size || f.path !== 'content/_index.md'}
          <IconButton icon={Trash} size={14} kind="danger" label="Delete" onclick={() => remove(f.path)} disabled={!!busy} />
        {/if}
      </li>
    {/each}
  </ul>

  <div class="row adds">
    <form class="row" onsubmit={addPage}>
      <input bind:value={newPage} placeholder="cv" aria-label="New page name" />
      <button type="submit" disabled={!!busy || !newPage.trim()}><FilePlus size={14} /> New page</button>
    </form>
    <form class="row" onsubmit={addData}>
      <input bind:value={newData} placeholder="movies.json" aria-label="New data file name" />
      <button type="submit" disabled={!!busy || !newData.trim()}><FilePlus size={14} /> New data file</button>
    </form>
    <span class="row">
      <select bind:value={folder} aria-label="Folder to add files to">
        {#each folders as d (d)}<option value={d}>{d}/</option>{/each}
      </select>
      <button onclick={addFiles} disabled={!!busy}><Paperclip size={14} /> Add files…</button>
    </span>
  </div>
  <p class="muted small">
    A new page is a folder of its own, at {domains ? '/name/' : `/${section}/name/`}: add its files (images, PDFs, sheets…)
    to that folder and copy their shortcode into the page. A data file in <code>data/</code> is read by the theme's
    shortcodes: <code>data/movies.json</code> by <code>{'{{< favorites type="movies" >}}'}</code>.
  </p>

  {#if open}
    <div class="editor">
      <div class="row">
        <strong>{open.path}</strong>
        <span class="muted small" title={open.file}>{open.file}</span>
      </div>
      <textarea class="config" bind:value={text} spellcheck={open.path.endsWith('.md')} rows="18" aria-label={`Text of ${open.path}`}></textarea>
      {#if open.path.endsWith('.md')}
        <details class="muted small">
          <summary>Markdown and shortcodes</summary>
          <p>
            Between the <code>---</code> lines: the page's settings (<code>title</code>, <code>description</code>). Below
            them, Markdown. Copy a file's shortcode with its <Copy size={12} /> button. Shortcodes of the lunar theme:
          </p>
          <ul>
            <li><code>{'{{< build >}}'}</code> the build (<code>release · #12 · a1b2c3d</code>); one part:
              <code>{'{{< build "number" >}}'}</code>, <code>"commit"</code>, <code>"type"</code>, <code>"hugo"</code>,
              <code>"theme"</code>, <code>{'{{< build "date" "2 January 2006" >}}'}</code></li>
            <li><code>{'{{< config "website" >}}'}</code> a setting of the Hugo config's <code>params</code>;
              <code>{'{{< config "name" >}}'}</code> the site's title</li>
            <li><code>{'{{< image src="photo.jpg" caption="…" >}}'}</code> and <code>audio</code>, <code>video</code>,
              <code>pdf</code>, <code>sheet</code>, <code>text</code>, <code>model</code>, <code>file</code>: a file of the
              page's folder</li>
            <li><code>{'{{< favorites type="movies" >}}'}</code> (books, games, movies, tv_shows): a list from
              <code>data/movies.json</code>, or from a JSON file of the page's folder with
              <code>src="movies.json"</code>; <code>title="…"</code> names it</li>
            <li><code>{'{{< callout type="note" title="…" >}}…{{< /callout >}}'}</code>,
              <code>{'{{< details title="…" >}}…{{< /details >}}'}</code></li>
            <li>A link to a page under this one: <code>[My CV](cv/)</code></li>
          </ul>
        </details>
      {/if}
      <div class="row">
        <button class="primary" onclick={save} disabled={!!busy || text === open.text}>
          {busy === 'save' ? 'Saving…' : 'Save'}
        </button>
        <button onclick={close} disabled={!!busy}>Close</button>
        <span class="muted small">Once saved the file is yours: builds never change it.</span>
      </div>
    </div>
  {/if}
</div>

<style>
  .pagefiles {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-top: 0.5rem;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 6px;
  }

  li {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.15rem 0.5rem;
    min-height: 1.9rem;
  }

  li + li {
    border-top: 1px solid var(--border);
  }

  li.open {
    background: var(--hover, rgba(127, 127, 127, 0.1));
  }

  .name {
    font-family: var(--mono, monospace);
    font-size: 0.9em;
  }

  button.link {
    background: none;
    border: none;
    padding: 0;
    color: var(--accent);
    cursor: pointer;
    font: inherit;
  }

  .spacer {
    flex: 1;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  .adds {
    gap: 1rem;
  }

  .adds input {
    width: 9rem;
  }

  .editor {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  textarea.config {
    width: 100%;
    box-sizing: border-box;
    font-family: var(--mono, monospace);
    font-size: 0.9em;
    color: var(--fg);
  }
</style>
