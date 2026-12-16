<script lang="ts">
  // "Move to…" in Files (decision 0086): pick a folder of the same share.
  // It starts in the folder shown; a folder's name goes into it, the path
  // above goes back up, "New folder…" makes one here. A folder the move
  // cannot go into (one being moved, or below one) is shown but not offered.
  import { t } from '../lib/i18n.svelte'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import Dialog from './Dialog.svelte'
  import { FileService, message } from '../lib/api'
  import { canMoveInto, crumbs, joinPath, validFileName } from '../lib/files'

  let {
    share,
    start,
    paths,
    onanswer,
  }: { share: string; start: string; paths: string[]; onanswer: (dir: string | null) => void } = $props()

  // svelte-ignore state_referenced_locally
  let at = $state(start)
  let folders: string[] = $state([])
  let error = $state('')
  let loading = $state(false)
  let naming = $state(false)
  let name = $state('')

  $effect(() => {
    const want = at
    loading = true
    FileService.List(share, want)
      .then((l) => {
        if (want !== at) return
        folders = (l?.entries ?? []).filter((e) => e.dir).map((e) => e.name)
        error = ''
      })
      .catch((e) => {
        if (want === at) (folders = []), (error = message(e))
      })
      .finally(() => {
        if (want === at) loading = false
      })
  })

  let ok = $derived(canMoveInto(paths, at))
  let what = $derived(paths.length === 1 ? (paths[0].split('/').pop() ?? '') : t('movefolder.items', { n: paths.length }))

  async function mkdir() {
    const n = name.trim()
    if (!validFileName(n)) return
    try {
      const e = await FileService.Mkdir(share, at, n)
      naming = false
      name = ''
      if (e) at = e.path
    } catch (err) {
      error = message(err)
    }
  }

  function keys(e: KeyboardEvent) {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (naming) mkdir()
    else if (ok) onanswer(at)
  }
</script>

<Dialog labelledby="move-title" onclose={() => onanswer(null)} onkey={keys} width="32rem">
  <h2 id="move-title">{t('movefolder.title', { what })}</h2>
  <div class="crumbs" aria-label={t('files.folder')}>
    {#each crumbs(share, at) as c, i (c.path)}
      {#if i}<ChevronRight size={13} />{/if}
      <button class="link" class:here={c.path === at} onclick={() => (at = c.path)}>{c.label}</button>
    {/each}
  </div>
  <ul class="folders">
    {#each folders as f (f)}
      {@const p = joinPath(at, f)}
      {@const moving = paths.some((x) => p === x || p.startsWith(x + '/'))}
      <li>
        <button class="folder" disabled={moving} title={moving ? t('movefolder.being_moved') : t('movefolder.open', { name: f })} onclick={() => (at = p)}>
          <Folder size={15} />
          <span>{f}</span>
        </button>
      </li>
    {:else}
      <li class="muted none">{loading ? t('movefolder.reading') : t('movefolder.none')}</li>
    {/each}
  </ul>
  {#if error}<p class="error small">{error}</p>{/if}
  {#if naming}
    <div class="row">
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={name} placeholder={t('files.new_folder')} aria-label={t('movefolder.name')} spellcheck="false" autofocus />
      <button onclick={mkdir} disabled={!validFileName(name)}>{t('files.make')}</button>
    </div>
  {/if}
  <div class="row actions">
    {#if !naming}<button onclick={() => (naming = true)}><FolderPlus size={14} /> {t('movefolder.new')}</button>{/if}
    <span class="spacer"></span>
    <button onclick={() => onanswer(null)}>{t('common.cancel')}</button>
    <button class="primary" disabled={!ok} onclick={() => onanswer(at)}>{t('movefolder.here')}</button>
  </div>
</Dialog>

<style>
  .crumbs {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.2rem;
    margin: 0.5rem 0;
    color: var(--fg-muted);
  }
  .link {
    border: none;
    background: none;
    padding: 0.1rem 0.2rem;
    color: var(--accent);
    cursor: pointer;
    font: inherit;
  }
  .link.here {
    color: var(--fg);
    font-weight: 600;
  }
  .folders {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    height: 16rem;
    overflow: auto;
  }
  .folder {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    border: none;
    background: none;
    padding: 0.4rem 0.6rem;
    text-align: left;
    cursor: pointer;
    font: inherit;
    color: var(--fg);
  }
  .folder:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .folder:disabled {
    color: var(--fg-muted);
    cursor: default;
  }
  .none {
    padding: 0.5rem 0.6rem;
  }
  .row {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    margin-top: 0.6rem;
  }
  .row input {
    flex: 1;
  }
  .actions button {
    display: inline-flex;
    align-items: center;
    gap: 0.35em;
  }
  .spacer {
    flex: 1;
  }
  .small {
    font-size: 0.85em;
    margin: 0.4rem 0 0;
  }
</style>
