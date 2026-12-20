<script lang="ts">
  // Files' left pane (v0.9 redesign, decision 0104): the locations (every
  // share, its protocol and whether it answers, its folders as a compact
  // tree), the pinned folders, and how full each share is. + adds a share
  // in Settings → Network shares.
  import { t } from '../../lib/i18n.svelte'
  import Pin from '@lucide/svelte/icons/pin'
  import Plus from '@lucide/svelte/icons/plus'
  import X from '@lucide/svelte/icons/x'
  import FileTree from '../FileTree.svelte'
  import Section from '../ui/Section.svelte'
  import type { PinnedFolder, ShareStatus, ShareView } from '../../lib/api'
  import { humanSize } from '../../lib/attach'
  import { baseName, filesHref, storageLevel } from '../../lib/files'
  import { href } from '../../lib/route'

  let {
    shares,
    share,
    path,
    status,
    pins,
    showHidden,
    dragging = null,
    ondropto,
    ondragfolder,
    ondragend,
    onunpin,
    onshowhidden,
  }: {
    shares: ShareView[]
    share: string
    path: string
    status: Record<string, ShareStatus | undefined>
    pins: PinnedFolder[]
    showHidden: boolean
    dragging?: { share: string; paths: string[] } | null
    ondropto?: (dir: string) => void
    ondragfolder?: (e: DragEvent, share: string, path: string) => void
    ondragend?: () => void
    onunpin: (p: PinnedFolder) => void
    onshowhidden: (show: boolean) => void
  } = $props()

  let tree: FileTree | undefined = $state()
  let used = $derived(shares.map((s) => status[s.name]).filter((s): s is ShareStatus => !!s?.has_usage))

  /** reload reads a folder's subfolders again, if the tree has read them. */
  export function reload(sh: string, p: string) {
    tree?.reload(sh, p)
  }
</script>

<div class="locations">
  <header>
    <h2>{t('files.locations')}</h2>
    <a class="add" href={href('settings', 'shares')} title={t('files.add_location')} aria-label={t('files.add_location')}><Plus size={17} /></a>
  </header>
  <!-- Only the shares' tree (and the pins under it) scrolls: the header stays on top, Storage at the bottom. -->
  <div class="scroll">
    <div class="tree">
      <FileTree bind:this={tree} {shares} {share} {path} {dragging} {ondropto} {ondragfolder} {ondragend} {status} {showHidden} {onshowhidden} />
    </div>
    {#if pins.length}
      <div class="group">
        <Section title={t('files.pinned')}>
          <ul class="pins">
            {#each pins as p (p.share + '\0' + p.path)}
              <li class:here={p.share === share && p.path === path}>
                <a href={filesHref(p.share, p.path)} title={p.path ? `${p.share} / ${p.path}` : p.share}>
                  <Pin size={14} />
                  <span>{p.path ? baseName(p.path) : p.share}</span>
                </a>
                <button class="unpin" onclick={() => onunpin(p)} aria-label={t('files.unpin_name', { name: p.path ? baseName(p.path) : p.share })}><X size={13} /></button>
              </li>
            {/each}
          </ul>
        </Section>
      </div>
    {/if}
  </div>
  {#if used.length}
    <div class="group storage-group">
      <Section title={t('files.storage')}>
        <ul class="storage">
          {#each used as u (u.name)}
            {@const level = storageLevel(u.used, u.total)}
            <li>
              <div class="line">
                <span class="name">{u.name}</span>
                <span class="muted">{t('files.storage_of', { used: humanSize(u.used), total: humanSize(u.total) })}</span>
              </div>
              <div
                class="bar {level}"
                role="meter"
                aria-label={t('files.storage_use', { name: u.name })}
                aria-valuemin={0}
                aria-valuemax={u.total}
                aria-valuenow={u.used}
                aria-valuetext={t('files.storage_of', { used: humanSize(u.used), total: humanSize(u.total) })}
              >
                <span style:width="{Math.min(100, (u.used / u.total) * 100)}%"></span>
              </div>
            </li>
          {/each}
        </ul>
      </Section>
    </div>
  {/if}
</div>

<style>
  .locations {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 100%;
    padding: 0 0.75rem;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding-bottom: 0.75rem;
  }
  .storage-group {
    flex: none;
    margin-top: 0;
    padding-bottom: 1rem;
  }
  header {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 1.1rem 0.25rem 0.4rem;
  }
  h2 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
  }
  .add {
    display: inline-flex;
    padding: 0.25rem;
    border-radius: var(--radius-sm);
    color: var(--fg-muted);
  }
  .add:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .tree {
    flex: none;
  }
  .tree :global(.tree) {
    padding: 0;
    font-size: var(--text-base, 1em);
    overflow: visible;
  }
  .group {
    border-top: 1px solid var(--border);
    margin-top: 0.75rem;
    padding-top: 0.5rem;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .pins li {
    display: flex;
    align-items: center;
    border-radius: var(--radius-sm);
  }
  .pins li:hover,
  .pins li.here {
    background: var(--bg-hover);
  }
  .pins a {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.35rem;
    color: inherit;
    text-decoration: none;
  }
  .pins a :global(svg) {
    flex: none;
    color: var(--fg-faint);
  }
  .pins span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .unpin {
    display: none;
    border: none;
    background: none;
    padding: 0.25rem;
    color: var(--fg-muted);
    cursor: pointer;
  }
  .pins li:hover .unpin,
  .unpin:focus-visible {
    display: inline-flex;
  }
  .storage li {
    padding: 0.35rem 0.1rem 0.5rem;
  }
  .line {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    margin-bottom: 0.35rem;
  }
  .line .name {
    font-weight: 600;
  }
  .line .muted {
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .bar {
    height: 0.3rem;
    border-radius: 999px;
    background: var(--control);
    overflow: hidden;
  }
  .bar span {
    display: block;
    height: 100%;
    border-radius: inherit;
    background: var(--accent);
  }
  .bar.warn span {
    background: var(--c-orange);
  }
  .bar.full span {
    background: var(--danger);
  }
  :global(html.mobile) .unpin {
    display: inline-flex;
  }
</style>
