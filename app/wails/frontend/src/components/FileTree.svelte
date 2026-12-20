<script lang="ts">
  // The folders of every share as a tree (Files, decision 0076): a share's
  // folders are read when it is opened, a folder's when it is expanded, and
  // the way down to the folder shown is opened by itself. A click shows the
  // folder; the chevron opens or closes it without going there. While files
  // or folders of a share are dragged (decisions 0086, 0130), its folders take
  // the drop; one held over a while opens. The folders here drag too.
  //
  // The v0.9 redesign (decision 0104): each share shows its protocol and a
  // dot, green when it answers; system folders (#recycle, @eaDir, ._DAV,
  // dot folders) are hidden behind "N hidden folders · Show".
  import { t } from '../lib/i18n.svelte'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Server from '@lucide/svelte/icons/server'
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { FileService, message, type ShareStatus, type ShareView } from '../lib/api'
  import { canMoveInto, crumbs, filesHref, isSystemName, treeKey } from '../lib/files'
  import { kindLabel } from '../lib/shares'

  let {
    shares,
    share,
    path,
    dragging = null,
    ondropto,
    ondragfolder,
    ondragend,
    status = {},
    showHidden = false,
    onshowhidden,
  }: {
    shares: ShareView[]
    share: string
    path: string
    /** the paths being dragged and their share, or null */
    dragging?: { share: string; paths: string[] } | null
    /** what is dragged was dropped on a folder of its share */
    ondropto?: (dir: string) => void
    /** a folder of the tree starts to be dragged; without it they do not drag */
    ondragfolder?: (e: DragEvent, share: string, path: string) => void
    ondragend?: () => void
    /** whether each share answers, by name (undefined while asking) */
    status?: Record<string, ShareStatus | undefined>
    /** system folders shown */
    showHidden?: boolean
    onshowhidden?: (show: boolean) => void
  } = $props()

  let dropAt: string | null = $state(null)
  let openTimer: ReturnType<typeof setTimeout> | undefined

  $effect(() => {
    if (!dragging) dropAt = null
  })

  function takes(sh: string, dir: string): boolean {
    return !!dragging && sh === dragging.share && !!ondropto && canMoveInto(dragging.paths, dir)
  }

  function over(e: DragEvent, sh: string, dir: string) {
    if (!takes(sh, dir)) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
    const key = treeKey(sh, dir)
    if (dropAt !== key) {
      dropAt = key
      clearTimeout(openTimer)
      if (!open.has(key)) openTimer = setTimeout(() => dropAt === key && !open.has(key) && toggle(sh, dir), 700)
    }
  }

  function leave(e: DragEvent, sh: string, dir: string) {
    const to = e.relatedTarget as Element | null
    if (to && (e.currentTarget as Element).contains(to)) return
    if (dropAt === treeKey(sh, dir)) {
      dropAt = null
      clearTimeout(openTimer)
    }
  }

  function drop(e: DragEvent, sh: string, dir: string) {
    if (!takes(sh, dir)) return
    e.preventDefault()
    clearTimeout(openTimer)
    dropAt = null
    ondropto?.(dir)
  }

  type Node = { name: string; path: string }
  type Listing = { nodes: Node[] } | { error: string } | 'loading'
  const folders = new SvelteMap<string, Listing>()
  const open = new SvelteSet<string>()

  async function load(sh: string, p: string, again = false) {
    const key = treeKey(sh, p)
    if (!again && folders.has(key)) return
    if (!folders.has(key)) folders.set(key, 'loading')
    try {
      const l = await FileService.List(sh, p)
      folders.set(key, { nodes: (l?.entries ?? []).filter((e) => e.dir).map((e) => ({ name: e.name, path: e.path })) })
    } catch (e) {
      folders.set(key, { error: message(e) })
    }
  }

  /** reload reads a folder's subfolders again (after a change in it), if the tree has read them. */
  export function reload(sh: string, p: string) {
    if (folders.has(treeKey(sh, p))) load(sh, p, true)
  }

  // The folder shown, and every folder above it, open.
  $effect(() => {
    if (!share) return
    for (const c of crumbs(share, path)) {
      open.add(treeKey(share, c.path))
      load(share, c.path)
    }
  })

  function toggle(sh: string, p: string) {
    const key = treeKey(sh, p)
    if (open.has(key)) open.delete(key)
    else {
      open.add(key)
      load(sh, p)
    }
  }
</script>

{#snippet children(sh: string, p: string, depth: number)}
  {@const f = folders.get(treeKey(sh, p))}
  {#if f === 'loading'}
    <li class="note muted" style:--depth={depth}>{t('movefolder.reading')}</li>
  {:else if f && 'error' in f}
    <li class="note error" style:--depth={depth} title={f.error}>{t('filetree.cannot_read')}</li>
  {:else if f}
    {@const hidden = f.nodes.filter((n) => isSystemName(n.name)).length}
    {#each f.nodes as n (n.path)}
      {#if showHidden || !isSystemName(n.name) || (sh === share && (path === n.path || path.startsWith(n.path + '/')))}
        {@render folder(sh, n, depth)}
      {/if}
    {/each}
    {#if hidden}
      <li class="note hidden-note" style:--depth={depth}>
        {#if showHidden}
          <button class="link" onclick={() => onshowhidden?.(false)}>{t('filetree.hide_system')}</button>
        {:else}
          <span class="muted">{t('filetree.hidden', { n: hidden })}</span> ·
          <button class="link" onclick={() => onshowhidden?.(true)}>{t('filetree.show')}</button>
        {/if}
      </li>
    {/if}
  {/if}
{/snippet}

{#snippet folder(sh: string, n: Node, depth: number)}
  {@const key = treeKey(sh, n.path)}
  {@const expanded = open.has(key)}
  {@const sub = folders.get(key)}
  {@const leaf = !!sub && sub !== 'loading' && 'nodes' in sub && !sub.nodes.some((x) => showHidden || !isSystemName(x.name))}
  <li>
    <div
      class="row"
      class:here={sh === share && n.path === path}
      class:drop={dropAt === key}
      style:--depth={depth}
      role="group"
      ondragover={(e) => over(e, sh, n.path)}
      ondragleave={(e) => leave(e, sh, n.path)}
      ondrop={(e) => drop(e, sh, n.path)}
    >
      <button class="twist" class:hidden={leaf} onclick={() => toggle(sh, n.path)} aria-label={expanded ? t('filetree.close', { name: n.name }) : t('movefolder.open', { name: n.name })} tabindex="-1">
        {#if expanded}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
      </button>
      <a href={filesHref(sh, n.path)} title={n.name} draggable={!!ondragfolder} ondragstart={(e) => ondragfolder?.(e, sh, n.path)} {ondragend}>
        {#if expanded && !leaf}<FolderOpen size={15} />{:else}<Folder size={15} />{/if}
        <span>{n.name}</span>
      </a>
    </div>
    {#if expanded}<ul>{@render children(sh, n.path, depth + 1)}</ul>{/if}
  </li>
{/snippet}

<nav class="tree" aria-label={t('filetree.folders')}>
  <ul>
    {#each shares as s (s.name)}
      {@const key = treeKey(s.name, '')}
      {@const expanded = open.has(key)}
      {@const st = status[s.name]}
      <li>
        <div
          class="row share"
          class:here={s.name === share && path === ''}
          class:drop={dropAt === key}
          style:--depth={0}
          role="group"
          ondragover={(e) => over(e, s.name, '')}
          ondragleave={(e) => leave(e, s.name, '')}
          ondrop={(e) => drop(e, s.name, '')}
        >
          <button class="twist" onclick={() => toggle(s.name, '')} aria-label={expanded ? t('filetree.close', { name: s.name }) : t('movefolder.open', { name: s.name })} tabindex="-1">
            {#if expanded}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
          </button>
          <a href={filesHref(s.name)} title="{s.name} · {kindLabel(s.kind)} · {s.url}{st && !st.online ? ' · ' + st.error : ''}">
            {#if s.kind === 'local'}<HardDrive size={16} />{:else}<Server size={16} />{/if}
            <span class="share-name">{s.name}</span>
            <span
              class="dot"
              class:on={st?.online}
              class:off={st && !st.online}
              role="img"
              aria-label={!st ? t('filetree.checking') : st.online ? t('filetree.online') : t('filetree.offline')}
            ></span>
            <span class="kind">{s.kind === 'local' ? t('filetree.local') : kindLabel(s.kind)}</span>
          </a>
        </div>
        {#if expanded}<ul>{@render children(s.name, '', 1)}</ul>{/if}
      </li>
    {/each}
  </ul>
</nav>

<style>
  .tree {
    overflow: auto;
    padding: 0.5rem 0.4rem;
    font-size: 0.92em;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 0.1rem;
    padding-left: calc(var(--depth) * 0.9rem);
    border-radius: 5px;
  }
  .row:hover {
    background: var(--bg-hover);
  }
  .row.here {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .row.here a :global(svg) {
    color: var(--accent);
  }
  .row.drop {
    box-shadow: inset 0 0 0 2px var(--accent);
  }
  .twist {
    flex: none;
    display: inline-flex;
    border: none;
    background: none;
    padding: 0.2rem;
    color: var(--fg-muted);
    cursor: pointer;
  }
  .twist.hidden {
    visibility: hidden;
  }
  a {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.25rem 0.3rem 0.25rem 0;
    color: inherit;
    text-decoration: none;
  }
  a :global(svg) {
    flex: none;
    color: var(--fg-muted);
  }
  a span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .share a {
    font-weight: 600;
    padding-top: 0.35rem;
    padding-bottom: 0.35rem;
  }
  .share-name {
    flex: 1;
  }
  .dot {
    flex: none;
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 50%;
    background: var(--border-strong);
  }
  .dot.on {
    background: var(--accent);
  }
  .dot.off {
    background: var(--danger);
  }
  .kind {
    flex: none;
    min-width: 2.2rem;
    text-align: right;
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--fg-faint);
    text-transform: uppercase;
  }
  .hidden-note {
    font-size: var(--text-sm);
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--fg-muted);
    font: inherit;
    cursor: pointer;
  }
  .link:hover {
    color: var(--link);
    text-decoration: underline;
  }
  .note {
    padding: 0.2rem 0 0.2rem calc(var(--depth) * 0.9rem + 1.6rem);
    font-size: 0.85em;
  }
</style>
