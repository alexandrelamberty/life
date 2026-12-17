<script lang="ts">
  // The file open in Files (v0.9 redesign, decision 0105): its name and
  // facts, Open / Download / Link to… / Rename with the rest under ⋯, the
  // file in its viewer (a PDF with its pages and zoom), its details, what
  // it is linked to and its tags. Tags and links are kept on this device
  // (FileService.Info, SetTags, Link, Unlink).
  import { locale, t, typeName } from '../../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Copy from '@lucide/svelte/icons/copy'
  import Download from '@lucide/svelte/icons/download'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Link2 from '@lucide/svelte/icons/link-2'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import X from '@lucide/svelte/icons/x'
  import { untrack, type Component } from 'svelte'
  import ContextMenu, { type MenuEntry } from '../ContextMenu.svelte'
  import IconButton from '../IconButton.svelte'
  import Chip from '../ui/Chip.svelte'
  import PropertyGrid from '../ui/PropertyGrid.svelte'
  import Property from '../ui/Property.svelte'
  import Section from '../ui/Section.svelte'
  import TypeIcon from '../ui/TypeIcon.svelte'
  import PdfPreview from './PdfPreview.svelte'
  import TypeBadge from './TypeBadge.svelte'
  import { FileService, message, type FileEntry, type FileInfo } from '../../lib/api'
  import { humanSize } from '../../lib/attach'
  import type { Embed } from '../../lib/embeds/embed'
  import { viewers } from '../../lib/embeds/viewers'
  import { tagList } from '../../lib/fields'
  import { crumbs, kindText } from '../../lib/files'
  import { routeFor } from '../../lib/route'
  import { app } from '../../lib/state.svelte'

  let {
    share,
    file,
    embed,
    canOpen,
    busy,
    back,
    onopen,
    onsave,
    onlink,
    onrename,
    onpopout,
    onattach,
    onmove,
    ondelete,
    onclose,
    ontags,
  }: {
    share: string
    file: FileEntry
    embed: Embed
    canOpen: boolean
    busy: string
    /** the folder's route, for the phone's way back */
    back: string
    onopen: () => void
    onsave?: () => void
    onlink: () => void
    onrename: () => void
    onpopout?: () => void
    onattach: () => void
    onmove: () => void
    ondelete: () => void
    onclose: () => void
    /** the tags changed: the list shows them */
    ontags?: () => void
  } = $props()

  let info: { tags: string[]; links: NonNullable<FileInfo['links']> } | null = $state(null)

  // Go slices come as T[] | null.
  const norm = (v: FileInfo | null) => (v ? { tags: v.tags ?? [], links: v.links ?? [] } : null)
  let pages = $state(0)
  let menu: { x: number; y: number } | null = $state(null)
  let adding = $state(false)
  let tagText = $state('')
  let tagField: HTMLInputElement | undefined = $state()

  // The file's tags and links, again when another file is shown (not when
  // the folder is read again: the same path keeps its page count).
  let fileKey = $derived(share + '\0' + file.path)
  $effect(() => {
    const key = fileKey
    pages = 0
    info = null
    untrack(() => FileService.Info(share, file.path))
      .then((v) => {
        if (key === untrack(() => fileKey)) info = norm(v)
      })
      .catch(() => (info = { tags: [], links: [] }))
  })

  /** reload reads the tags and links again (after Link to…). */
  export async function reload() {
    info = norm(await FileService.Info(share, file.path).catch(() => null)) ?? info
  }

  // The viewer, loaded the first time a kind is shown; a PDF has its own.
  let Viewer: Component<{ embed: Embed }> | null = $state(null)
  let viewerKind = $derived(file.viewer)
  $effect(() => {
    const kind = viewerKind
    Viewer = null
    if (kind === 'pdf' || !(kind in viewers)) return
    viewers[kind]().then((m) => {
      if (untrack(() => viewerKind) === kind) Viewer = m.default
    })
  })

  function when(s: string, time = true): string {
    if (!s) return ''
    const d = new Date(s)
    const day = d.toLocaleDateString(locale(), { year: 'numeric', month: 'short', day: 'numeric' })
    return time ? day + ', ' + d.toLocaleTimeString(locale(), { hour: '2-digit', minute: '2-digit' }) : day
  }

  let place = $derived(
    crumbs(share, file.path.split('/').slice(0, -1).join('/'))
      .map((c) => c.label)
      .join(' / '),
  )
  let facts = $derived(
    [kindText(file), humanSize(file.size), pages ? t('embed.pages', { n: pages }) : '', when(file.modified, false)].filter(Boolean).join(' · '),
  )

  async function setTags(tags: string[]) {
    try {
      info = norm(await FileService.SetTags(share, file.path, tags))
      ontags?.()
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  function addTags(e: SubmitEvent) {
    e.preventDefault()
    const more = tagList(tagText)
    tagText = ''
    adding = false
    if (more.length) setTags([...(info?.tags ?? []), ...more])
  }

  function openAdd() {
    adding = true
    queueMicrotask(() => tagField?.focus())
  }

  async function unlink(ref: string) {
    try {
      info = norm(await FileService.Unlink(share, file.path, ref))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function copyPlace() {
    try {
      await navigator.clipboard.writeText(`${place} / ${file.name}`)
      app.notify(t('files.copied_path'))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  let entries = $derived<MenuEntry[]>([
    ...(onpopout && file.viewer !== 'file' ? [{ label: t('embed.pop_out'), action: onpopout }] : []),
    { label: t('files.attach'), action: onattach },
    { label: t('common.move_to'), action: onmove },
    null,
    { label: t('common.delete'), action: ondelete, danger: true },
  ])
</script>

<div class="preview">
  {#if app.mobile}<a class="back" href={back}><ChevronLeft size={20} />{place.split(' / ').pop()}</a>{/if}
  <header>
    <TypeBadge name={file.name} mime={file.mime} size="lg" />
    <div class="title">
      <h2 title={file.name}>{file.name}</h2>
      <p class="muted">{facts}</p>
    </div>
    {#if !app.mobile}
      <IconButton icon={X} label={t('files.close_preview')} onclick={onclose} flat />
    {/if}
  </header>
  <div class="actions">
    {#if canOpen}
      <button class="primary" onclick={onopen} disabled={busy === 'open'}><ExternalLink size={15} />{t('files.open')}</button>
    {/if}
    {#if onsave}<button onclick={onsave} disabled={busy === 'save'}><Download size={15} />{t('files.download')}</button>{/if}
    <button onclick={onlink}><Link2 size={15} />{t('files.link_to')}</button>
    <button onclick={onrename}><Pencil size={15} />{t('common.rename')}</button>
    <button
      class="more"
      aria-label={t('files.more')}
      title={t('files.more')}
      aria-haspopup="menu"
      onclick={(e) => {
        const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
        menu = { x: r.left, y: r.bottom + 4 }
      }}><Ellipsis size={16} /></button
    >
  </div>

  <div class="view" class:pdf={file.viewer === 'pdf'}>
    {#if file.viewer === 'pdf'}
      {#key file.url}<PdfPreview {embed} onpages={(n) => (pages = n)} />{/key}
    {:else if file.viewer === 'file'}
      <p class="muted cannot">{canOpen ? t('files.cannot_show.open') : t('files.cannot_show.attach')}</p>
    {:else if Viewer}
      {#key file.url}<div class="body"><Viewer {embed} /></div>{/key}
    {/if}
  </div>

  <div class="sections">
    <Section title={t('files.details')}>
      <PropertyGrid labelWidth="7rem">
        <Property label={t('files.location')}>
          <span class="loc"
            ><span>{place}</span>
            <IconButton icon={Copy} label={t('files.copy_path')} onclick={copyPlace} size={14} flat /></span
          >
        </Property>
        <Property label={t('files.kind')}>{kindText(file)}{pages ? ', ' + t('embed.pages', { n: pages }) : ''}</Property>
        <Property label={t('files.size')}>{t('files.size_bytes', { size: humanSize(file.size), n: file.size })}</Property>
        {#if file.modified}<Property label={t('files.modified')}>{when(file.modified)}</Property>{/if}
      </PropertyGrid>
    </Section>

    <Section title={t('files.linked_to')} count={info?.links.length || undefined}>
      {#snippet actions()}
        <IconButton icon={Plus} label={t('files.link_to')} onclick={onlink} size={16} flat />
      {/snippet}
      {#if info?.links.length}
        <ul class="links">
          {#each info.links as l (l.ref)}
            {@const to = routeFor(l.kind, l.id)}
            <li>
              {#if l.kind}<TypeIcon type={l.kind} size={15} />{/if}
              {#if to}<a href={to}>{l.title || t('common.untitled_plain')}</a>{:else}<span class="muted">{t('files.link_missing')}</span>{/if}
              <span class="kind muted">{l.kind ? typeName(l.kind).toLowerCase() : ''}</span>
              <span class="unlink"><IconButton icon={X} label={t('files.unlink', { name: l.title })} onclick={() => unlink(l.ref)} size={13} flat /></span>
            </li>
          {/each}
        </ul>
      {:else if info}
        <p class="muted none">{t('files.no_links')}</p>
      {/if}
    </Section>

    <div class="tags">
      <h3 class="section-label">{t('props.tags')}</h3>
      <div class="chips" role="list" aria-label={t('props.tags')}>
        {#each info?.tags ?? [] as tag (tag)}
          <span role="listitem"><Chip tone="tag" label={`#${tag}`} onremove={() => setTags((info?.tags ?? []).filter((x) => x !== tag))} /></span>
        {/each}
        {#if adding}
          <form onsubmit={addTags}>
            <input
              bind:this={tagField}
              bind:value={tagText}
              onkeydown={(e) => e.key === 'Escape' && (e.preventDefault(), (tagText = ''), (adding = false))}
              onblur={() => !tagText.trim() && (adding = false)}
              placeholder={t('props.add_tags')}
              aria-label={t('props.add_tags')}
              spellcheck="false"
              autocomplete="off"
            />
          </form>
        {:else}
          <span role="listitem"><Chip icon={Plus} label={t('item.tag.add')} onclick={openAdd} /></span>
        {/if}
      </div>
    </div>
  </div>
</div>

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} {entries} onclose={() => (menu = null)} />
{/if}

<style>
  .preview {
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    height: 100%;
    overflow-y: auto;
  }
  header {
    display: flex;
    align-items: flex-start;
    gap: 0.75rem;
    padding: 1.1rem 1.25rem 0.75rem;
  }
  .title {
    flex: 1;
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .title p {
    margin: 0.15rem 0 0;
    font-size: var(--text-sm);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    padding: 0 1.25rem 0.9rem;
    border-bottom: 1px solid var(--border);
  }
  .actions button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .view {
    flex: none;
    height: min(62vh, 42rem);
    min-height: 16rem;
    padding: 1rem 1.25rem;
    display: flex;
    flex-direction: column;
    border-bottom: 1px solid var(--border);
  }
  .cannot {
    margin: auto 0;
    text-align: center;
  }
  /* The viewer fills the box, as in a popped-out window. */
  .body {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }
  .body :global(figure.frame) {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    margin: 0;
  }
  .body :global(figure.frame > .body) {
    flex: 1;
    min-height: 0;
    overflow: auto;
  }
  .body :global(figure.frame > .body > .pic),
  .body :global(figure.frame > .body > div:has(> video)) {
    height: 100%;
  }
  .body :global(.pic img),
  .body :global(video) {
    width: 100%;
    height: 100%;
    max-width: none;
    object-fit: contain;
  }
  .sections {
    padding: 0.75rem 1.25rem 1.5rem;
    display: grid;
    /* One column no wider than the panel, so a long path wraps. */
    grid-template-columns: minmax(0, 1fr);
    gap: 0.9rem;
  }
  .loc {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.5rem;
  }
  /* A long path wraps onto more lines instead of running out of the column. */
  .loc > span {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .loc > :global(:last-child) {
    flex: none;
  }
  .links {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .links li {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.3rem 0;
  }
  .links a {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .links .muted:not(.kind) {
    flex: 1;
  }
  .links .kind {
    font-size: var(--text-sm);
  }
  .unlink {
    visibility: hidden;
  }
  .links li:hover .unlink,
  .unlink:focus-within {
    visibility: visible;
  }
  .none {
    margin: 0.2rem 0;
    font-size: var(--text-sm);
  }
  .tags {
    display: flex;
    align-items: center;
    gap: 1rem;
    border-top: 1px solid var(--border);
    padding-top: 0.9rem;
  }
  .tags h3 {
    margin: 0;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.35rem;
  }
  .chips input {
    width: 10rem;
    padding: 0.15rem 0.5rem;
    font-size: var(--text-sm);
  }
  .back {
    display: flex;
    align-items: center;
    gap: 0.2rem;
    padding: 0.75rem 1rem 0;
  }
  :global(html.mobile) .view {
    height: 60vh;
    padding: 0.75rem;
  }
  :global(html.mobile) header,
  :global(html.mobile) .actions,
  :global(html.mobile) .sections {
    padding-left: 1rem;
    padding-right: 1rem;
  }
  :global(html.mobile) .unlink {
    visibility: visible;
  }
</style>
