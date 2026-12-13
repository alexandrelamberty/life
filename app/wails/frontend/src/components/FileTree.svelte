<script lang="ts">
  // The folders of every share as a tree (Files, decision 0076): a share's
  // folders are read when it is opened, a folder's when it is expanded, and
  // the way down to the folder shown is opened by itself. A click shows the
  // folder; the chevron opens or closes it without going there.
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Folder from '@lucide/svelte/icons/folder'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import Server from '@lucide/svelte/icons/server'
  import { SvelteMap, SvelteSet } from 'svelte/reactivity'
  import { FileService, message, type ShareView } from '../lib/api'
  import { crumbs, filesHref, treeKey } from '../lib/files'
  import { kindLabel } from '../lib/shares'

  let { shares, share, path }: { shares: ShareView[]; share: string; path: string } = $props()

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
    <li class="note muted" style:--depth={depth}>Reading…</li>
  {:else if f && 'error' in f}
    <li class="note error" style:--depth={depth} title={f.error}>Cannot read it</li>
  {:else if f}
    {#each f.nodes as n (n.path)}
      {@render folder(sh, n, depth)}
    {/each}
  {/if}
{/snippet}

{#snippet folder(sh: string, n: Node, depth: number)}
  {@const key = treeKey(sh, n.path)}
  {@const expanded = open.has(key)}
  {@const sub = folders.get(key)}
  {@const leaf = !!sub && sub !== 'loading' && 'nodes' in sub && !sub.nodes.length}
  <li>
    <div class="row" class:here={sh === share && n.path === path} style:--depth={depth}>
      <button class="twist" class:hidden={leaf} onclick={() => toggle(sh, n.path)} aria-label={expanded ? `Close ${n.name}` : `Open ${n.name}`} tabindex="-1">
        {#if expanded}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
      </button>
      <a href={filesHref(sh, n.path)} title={n.name}>
        {#if expanded && !leaf}<FolderOpen size={15} />{:else}<Folder size={15} />{/if}
        <span>{n.name}</span>
      </a>
    </div>
    {#if expanded}<ul>{@render children(sh, n.path, depth + 1)}</ul>{/if}
  </li>
{/snippet}

<nav class="tree" aria-label="Folders">
  <ul>
    {#each shares as s (s.name)}
      {@const key = treeKey(s.name, '')}
      {@const expanded = open.has(key)}
      <li>
        <div class="row share" class:here={s.name === share && path === ''} style:--depth={0}>
          <button class="twist" onclick={() => toggle(s.name, '')} aria-label={expanded ? `Close ${s.name}` : `Open ${s.name}`} tabindex="-1">
            {#if expanded}<ChevronDown size={14} />{:else}<ChevronRight size={14} />{/if}
          </button>
          <a href={filesHref(s.name)} title="{s.name} · {kindLabel(s.kind)} · {s.url}">
            {#if s.kind === 'local'}<HardDrive size={15} />{:else}<Server size={15} />{/if}
            <span>{s.name}</span>
            <span class="kind muted">{kindLabel(s.kind)}</span>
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
    background: var(--bg-hover);
    font-weight: 600;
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
  }
  .kind {
    margin-left: auto;
    font-size: 0.8em;
    font-weight: normal;
  }
  .note {
    padding: 0.2rem 0 0.2rem calc(var(--depth) * 0.9rem + 1.6rem);
    font-size: 0.85em;
  }
</style>
