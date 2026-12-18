<script lang="ts">
  // A bookmark opened in place in the library (decision 0119): the page's
  // picture and what it says about itself, its address with a copy button, its read state,
  // the start of its notes, what it links to, when it was added, opened and
  // checked, and Open, Edit, Move, Delete. A moved link offers its new
  // address; copies of the same address offer Merge.
  import Copy from '@lucide/svelte/icons/copy'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import Merge from '@lucide/svelte/icons/merge'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash from '@lucide/svelte/icons/trash'
  import Segmented from '../ui/Segmented.svelte'
  import { BookmarkService, type BookmarkDetail } from '../../lib/api'
  import { origin } from '../../lib/bookmarks'
  import { locale, t } from '../../lib/i18n.svelte'
  import { routeFor } from '../../lib/route'
  import { app } from '../../lib/state.svelte'

  let {
    detail,
    onopen,
    oncopy,
    onedit,
    onmove,
    ondelete,
    onstatus,
    onfix,
    onmerge,
    side = false,
  }: {
    detail: BookmarkDetail
    /** in the details column: the preview is above it, so no picture of its own */
    side?: boolean
    onopen: () => void
    oncopy: () => void
    onedit: () => void
    onmove: (anchor: HTMLElement) => void
    ondelete: () => void
    onstatus: (status: string) => void
    onfix: () => void
    onmerge: () => void
  } = $props()

  // The picture; a page never checked is checked as it loads, and then its
  // description is there too.
  let pictureFailed = $state(false)
  let lateDescription = $state('')
  $effect(() => {
    void detail.row.id
    pictureFailed = false
    lateDescription = ''
  })
  const description = $derived(detail.description || lateDescription)
  async function pictureLoaded() {
    if (detail.description || detail.checked) return
    const id = detail.row.id
    const d = await BookmarkService.Detail(id).catch(() => null)
    if (d && d.row.id === detail.row.id) lateDescription = d.description
  }
  async function pictureMissing() {
    pictureFailed = true
    await pictureLoaded()
  }

  const date = (s: string) => (s ? new Date(s).toLocaleDateString(locale(), { day: 'numeric', month: 'short', year: 'numeric' }) : '')
  const statuses = $derived([
    { id: '', label: t('bookmarks.status.none') },
    { id: 'unread', label: t('bookmarks.status.later') },
    { id: 'reading', label: t('bookmarks.status.reading') },
    { id: 'read', label: t('bookmarks.status.read') },
  ])
  // i18n: bookmarks.via.*
  const from = $derived(origin(detail.row.added_via))
  const fromText = $derived(
    from.kind === 'import' ? t('bookmarks.via.import', { browser: from.browser }) : from.kind ? t(`bookmarks.via.${from.kind}` as 'bookmarks.via.app') : '',
  )
  const links = $derived([...(detail.links ?? []), ...(detail.backlinks ?? [])].filter((l) => l.id))
  let moveEl: HTMLElement | undefined = $state()
</script>

<div class="detail" class:side>
  <div class="top">
    <div class="about">
      {#if description}<p class="desc">{description}</p>{/if}
      <div class="url">
        <code>{detail.row.url}</code>
        <button class="icon" onclick={oncopy} title={t('bookmarks.copy_link')} aria-label={t('bookmarks.copy_link')}><Copy size={14} /></button>
      </div>
    </div>
    {#if detail.preview && !pictureFailed && !side}
      <img class="picture" src={`/preview/${detail.row.id}`} alt="" onload={pictureLoaded} onerror={pictureMissing} />
    {/if}
  </div>
  {#if detail.row.link === 'moved' && detail.row.final_url}
    <p class="notice warn">
      {t('bookmarks.moved_to')} <code>{detail.row.final_url}</code>
      <button class="link" onclick={onfix}>{t('bookmarks.fix_url')}</button>
    </p>
  {:else if detail.row.broken}
    <p class="notice bad">{detail.row.code ? t('bookmarks.link.gone_code', { code: detail.row.code }) : t('bookmarks.link.failing', { error: detail.error })}</p>
  {/if}
  {#if detail.copies?.length}
    <p class="notice">
      {t('bookmarks.copies', { n: detail.copies.length })}
      {#each detail.copies as c (c.id)}<span class="copy">{c.title}{c.category ? ` · ${c.category}` : ''}</span>{/each}
      <button class="link" onclick={onmerge}><Merge size={14} />{t('bookmarks.merge')}</button>
    </p>
  {/if}

  <div class="line">
    <div class="status"><Segmented options={statuses} value={detail.row.read_status} label={t('bookmarks.read_status')} onchange={onstatus} stretch={app.mobile} /></div>
    {#if detail.body}<span class="note" title={detail.body}>{t('bookmarks.note', { text: detail.body.split('\n')[0] })}</span>{/if}
    {#if links.length}
      <span class="links">
        {t('bookmarks.linked')}
        {#each links as l, i (l.ref + i)}
          {@const to = routeFor(l.kind, l.id)}
          {#if i > 0}, {/if}{#if to}<a href={to}>{l.title}</a>{:else}{l.title}{/if}
        {/each}
      </span>
    {/if}
    <span class="spacer"></span>
    <div class="actions">
      <button onclick={onopen}><ExternalLink size={15} />{t('bookmarks.open')}</button>
      <button onclick={onedit}><Pencil size={15} />{t('bookmarks.edit')}</button>
      <span class="anchor" bind:this={moveEl}><button onclick={() => moveEl && onmove(moveEl)}><FolderInput size={15} />{t('bookmarks.move')}</button></span>
      <button class="danger" onclick={ondelete}><Trash size={15} />{t('bookmarks.delete')}</button>
    </div>
  </div>

  <p class="meta">
    {t('bookmarks.meta.created', { date: date(detail.row.created) })}
    {#if fromText}· {fromText}{/if}
    · {detail.row.opened ? t('bookmarks.meta.visited', { date: date(detail.row.opened) }) : t('bookmarks.meta.never_opened')}
    {#if detail.checked}· {t('bookmarks.meta.checked', { date: date(detail.checked) })}{/if}
    {#if detail.notebook}· {detail.notebook}{/if}
  </p>
</div>

<style>
  .detail {
    display: flex;
    flex-direction: column;
    gap: 0.55rem;
    padding: 0 1rem 0.85rem 4.1rem;
  }
  .detail.side {
    padding: 0;
  }
  .top {
    display: flex;
    align-items: flex-start;
    gap: 1rem;
  }
  .about {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 0.5rem;
    min-width: 0;
  }
  .picture {
    flex: none;
    width: 12rem;
    aspect-ratio: 1.91;
    object-fit: cover;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--control);
  }
  :global(html.mobile) .top {
    flex-direction: column-reverse;
  }
  :global(html.mobile) .picture {
    width: 100%;
  }
  .desc {
    margin: 0;
    color: var(--fg);
  }
  .url {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
  }
  code {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--link);
    font-family: var(--mono);
    font-size: var(--text-sm);
  }
  .icon {
    display: inline-flex;
    padding: 0.15rem;
    border: none;
    background: none;
    color: var(--fg-faint);
    cursor: pointer;
  }
  .notice {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    margin: 0;
    padding: 0.4rem 0.7rem;
    border-radius: var(--radius);
    background: var(--bg-alt);
    font-size: var(--text-sm);
  }
  .notice.warn {
    background: var(--warn-soft);
    color: var(--warn);
  }
  .notice.bad {
    background: var(--danger-soft);
    color: var(--danger);
  }
  .copy {
    color: var(--fg-muted);
  }
  .link {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    margin-left: auto;
    padding: 0;
    border: none;
    background: none;
    color: var(--accent);
    font-weight: 600;
    cursor: pointer;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem 0.9rem;
  }
  .note,
  .links {
    min-width: 0;
    max-width: 22rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .spacer {
    flex: 1;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .actions button {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
  }
  .anchor {
    display: inline-flex;
  }
  .danger {
    color: var(--danger);
  }
  .meta {
    margin: 0;
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .status {
    max-width: 100%;
    overflow-x: auto;
  }
  :global(html.mobile) .status {
    flex: 1 1 100%;
  }
  :global(html.mobile) .detail {
    padding: 0 0.75rem 0.85rem;
  }
</style>
