<script lang="ts">
  // The folders of every share as a tree (Files, decision 0076): a share's
  // folders are read when it is opened, a folder's when it is expanded, and
  // the way down to the folder shown is opened by itself. Drawn by Tree.svelte
  // (decision 0131): a click shows the folder; the chevron opens or closes it
  // without going there; files and folders of a share drop on its folders
  // (decisions 0086, 0130).
  //
  // The v0.9 redesign (decision 0104): each share shows its protocol and a
  // dot, green when it answers; system folders (#recycle, @eaDir, ._DAV,
  // dot folders) are hidden behind "N hidden folders · Show".
  import { t } from '../lib/i18n.svelte'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Server from '@lucide/svelte/icons/server'
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { FileService, message, type ShareStatus, type ShareView } from '../lib/api'
  import { canMoveInto, crumbs, filesHref, isSystemName, treeKey } from '../lib/files'
  import { kindLabel } from '../lib/shares'
  import type { TreeRow } from '../lib/tree'
  import type { TreeDrag } from '../lib/treedrag'
  import Tree from './Tree.svelte'

  let {
    shares,
    share,
    path,
    ondropto,
    status = {},
    showHidden = false,
    onshowhidden,
  }: {
    shares: ShareView[]
    share: string
    path: string
    /** files and folders of a share dropped on a folder of it; without it nothing drags */
    ondropto?: (share: string, paths: string[], dir: string) => void
    /** whether each share answers, by name (undefined while asking) */
    status?: Record<string, ShareStatus | undefined>
    /** system folders shown */
    showHidden?: boolean
    onshowhidden?: (show: boolean) => void
  } = $props()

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

  interface Row extends TreeRow {
    share: string
    path: string
    of?: ShareView // a share's own row
    says?: 'loading' | 'error' | 'hidden' // a note
    error?: string
    n?: number
  }

  const visible = (sh: string, n: Node) => showHidden || !isSystemName(n.name) || (sh === share && (path === n.path || path.startsWith(n.path + '/')))

  function below(sh: string, p: string, depth: number): Row[] {
    const f = folders.get(treeKey(sh, p))
    const note = (says: Row['says'], more: Partial<Row> = {}): Row => ({ key: treeKey(sh, p) + '\0' + says, name: '', share: sh, path: p, depth, parent: false, open: false, note: true, says, ...more })
    if (!f) return []
    if (f === 'loading') return [note('loading')]
    if ('error' in f) return [note('error', { error: f.error })]
    const hidden = f.nodes.filter((n) => isSystemName(n.name)).length
    return [
      ...f.nodes.filter((n) => visible(sh, n)).flatMap((n) => {
        const key = treeKey(sh, n.path)
        const sub = folders.get(key)
        const leaf = !!sub && sub !== 'loading' && 'nodes' in sub && !sub.nodes.some((x) => showHidden || !isSystemName(x.name))
        const row: Row = { key, name: n.name, share: sh, path: n.path, depth, parent: !leaf, open: open.has(key) }
        return [row, ...(open.has(key) ? below(sh, n.path, depth + 1) : [])]
      }),
      ...(hidden ? [note('hidden', { n: hidden })] : []),
    ]
  }

  const rows = $derived(
    shares.flatMap((s): Row[] => {
      const key = treeKey(s.name, '')
      const row: Row = { key, name: s.name, share: s.name, path: '', depth: 0, parent: true, open: open.has(key), of: s }
      return [row, ...(open.has(key) ? below(s.name, '', 1) : [])]
    }),
  )

  function setOpen(r: Row, value: boolean) {
    if (!value) return open.delete(r.key)
    open.add(r.key)
    load(r.share, r.path)
  }

  function title(r: Row): string {
    const st = status[r.share]
    return r.of ? `${r.name} · ${kindLabel(r.of.kind)} · ${r.of.url}${st && !st.online ? ' · ' + st.error : ''}` : r.name
  }

  const into = (d: TreeDrag, r: Row | null) => (r && d.kind === 'file' && d.share === r.share && canMoveInto(d.ids, r.path) ? r.key : null)
</script>

<Tree
  {rows}
  inline
  label={t('filetree.folders')}
  active={share ? treeKey(share, path) : ''}
  hrefOf={(r) => filesHref(r.share, r.path)}
  titleOf={title}
  look={(r) => ({ strong: !!r.of })}
  onopen={setOpen}
  drag={ondropto ? (r) => (r.path ? { kind: 'file', share: r.share, ids: [r.path] } : null) : undefined}
  into={ondropto ? into : undefined}
  ondropped={(d, r) => r && ondropto?.(r.share, d.ids, r.path)}
>
  {#snippet icon(r)}
    {#if r.of}
      {#if r.of.kind === 'local'}<HardDrive size={16} />{:else}<Server size={16} />{/if}
    {:else if r.open && r.parent}<FolderOpen size={16} />{:else}<Folder size={16} />{/if}
  {/snippet}
  {#snippet trail(r)}
    {#if r.of}
      {@const st = status[r.share]}
      <span
        class="dot"
        class:on={st?.online}
        class:off={st && !st.online}
        role="img"
        aria-label={!st ? t('filetree.checking') : st.online ? t('filetree.online') : t('filetree.offline')}
      ></span>
      <span class="kind">{r.of.kind === 'local' ? t('filetree.local') : kindLabel(r.of.kind)}</span>
    {/if}
  {/snippet}
  {#snippet note(r)}
    {#if r.says === 'loading'}
      <p class="muted">{t('movefolder.reading')}</p>
    {:else if r.says === 'error'}
      <p class="error" title={r.error}>{t('filetree.cannot_read')}</p>
    {:else if showHidden}
      <p><button class="link" onclick={() => onshowhidden?.(false)}>{t('filetree.hide_system')}</button></p>
    {:else}
      <p>
        <span class="muted">{t('filetree.hidden', { n: r.n ?? 0 })}</span> ·
        <button class="link" onclick={() => onshowhidden?.(true)}>{t('filetree.show')}</button>
      </p>
    {/if}
  {/snippet}
</Tree>

<style>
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
    min-width: 2.2rem;
    text-align: right;
    font-size: var(--text-xs);
    font-weight: 600;
    letter-spacing: 0.03em;
    color: var(--fg-faint);
    text-transform: uppercase;
  }
  p {
    margin: 0;
    padding: 0.2rem 0 0.2rem calc(var(--depth) * 1.15rem + 1.6rem);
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
</style>
