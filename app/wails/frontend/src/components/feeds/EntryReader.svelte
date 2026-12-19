<script lang="ts">
  // The entry open (decision 0118): a bar with how far it is read, its place
  // in the list (1 of 110) with up and down, Reader or Original, and star,
  // read later, save as a note, save as a bookmark, open in the browser and
  // more. Reader is the sanitised text (decision 0117) in a clean column
  // with the feed, author, date and reading time; Original is the page
  // itself in a sandboxed frame (the desktop; many sites refuse frames, so
  // the browser is one click away). Next shows the entry that J opens.
  // With the local player on (decision 0120), a video's picture and Play
  // start it in mpv; Open in the browser stays.
  import BookmarkPlus from '@lucide/svelte/icons/bookmark-plus'
  import BookOpen from '@lucide/svelte/icons/book-open'
  import LayoutGrid from '@lucide/svelte/icons/layout-grid'
  import List from '@lucide/svelte/icons/list'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronUp from '@lucide/svelte/icons/chevron-up'
  import Clock from '@lucide/svelte/icons/clock'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import FilePlus from '@lucide/svelte/icons/file-plus'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Play from '@lucide/svelte/icons/play'
  import Rss from '@lucide/svelte/icons/rss'
  import Star from '@lucide/svelte/icons/star'
  import IconButton from '../IconButton.svelte'
  import PanelRightClose from '@lucide/svelte/icons/panel-right-close'
  import Markdown from '../Markdown.svelte'
  import EmptyState from '../ui/EmptyState.svelte'
  import Favicon from '../ui/Favicon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import type { EntryRow, EntryView, FeedSubscription } from '../../lib/api'
  import { humanSize } from '../../lib/attach'
  import { feedsHref, progress, youTubeID, type FeedsLayout, type FeedsPlace } from '../../lib/feeds'
  import { locale, t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'

  let {
    entry,
    error,
    place,
    scope,
    position,
    total,
    next,
    feedOf,
    mode = $bindable(),
    readerEl = $bindable(),
    onhide,
    layout,
    onlayout,
    onmove,
    onstar,
    onlater,
    onnote,
    onbookmark,
    onopen,
    onmore,
    player = '',
    onplay,
  }: {
    entry: EntryView | null
    error: string
    place: FeedsPlace
    scope: string
    position: number // 1-based; 0 = not in the list
    total: number
    next: EntryRow | null
    feedOf: Map<string, FeedSubscription>
    mode: 'reader' | 'original'
    readerEl?: HTMLElement
    /** hides the reader (the list layout only); absent elsewhere */
    onhide?: () => void
    /** the reader alone: the layout switch is here, the list being hidden */
    layout?: FeedsLayout
    onlayout?: (l: FeedsLayout) => void
    onmove: (dir: 1 | -1) => void
    onstar: () => void
    onlater: () => void
    onnote: () => void
    onbookmark: () => void
    onopen: (url: string) => void
    onmore: (anchor: HTMLElement) => void
    /** the local player's name ("mpv") when entries play in it here; "" = they open in the browser (decision 0120) */
    player?: string
    onplay?: () => void
  } = $props()

  const canPlay = $derived(!!player && !!entry?.play && !!onplay)

  let read = $state(0)
  let moreEl: HTMLElement | undefined = $state()
  const modes = $derived([
    { id: 'reader', label: t('feeds.mode.reader') },
    { id: 'original', label: t('feeds.mode.original') },
  ])
  const layouts = $derived([
    { id: 'list', label: t('feeds.layout.list'), icon: List, iconOnly: true },
    { id: 'cards', label: t('feeds.layout.cards'), icon: LayoutGrid, iconOnly: true },
    { id: 'reader', label: t('feeds.layout.reader'), icon: BookOpen, iconOnly: true },
  ])
  const longDate = $derived(new Intl.DateTimeFormat(locale(), { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }))
  const thumb = (e: { url: string; image: string }) => e.image || (youTubeID(e.url) ? `https://i.ytimg.com/vi/${youTubeID(e.url)}/hqdefault.jpg` : '')

  $effect(() => {
    void entry?.id
    read = 0
  })

  function scrolled() {
    if (readerEl) read = progress(readerEl.scrollTop, readerEl.scrollHeight, readerEl.clientHeight)
  }

  function pickMode(id: string) {
    if (id === 'original' && app.mobile) {
      if (entry?.url) onopen(entry.url)
      return
    }
    mode = id as 'reader' | 'original'
  }
</script>

<article class="reader">
  {#if entry}
    <div class="bar" style:--read={mode === 'reader' ? read : 0}></div>
    <header class="top">
      {#if app.mobile}
        <a class="back" href={feedsHref({ ...place, entry: '' })} aria-label={scope}><ChevronLeft size={20} /></a>
      {:else if layout === 'reader' && onlayout}
        <Segmented options={layouts} value={layout} label={t('feeds.layout')} onchange={(id) => onlayout(id as FeedsLayout)} />
      {:else if onhide}
        <IconButton icon={PanelRightClose} label={t('feeds.reader.hide')} onclick={onhide} />
      {/if}
      <IconButton icon={ChevronUp} label={t('feeds.previous')} disabled={position <= 1} onclick={() => onmove(-1)} />
      <IconButton icon={ChevronDown} label={t('feeds.next')} disabled={!next} onclick={() => onmove(1)} />
      {#if position && total}<span class="pos">{t('feeds.position', { n: position, total })}</span>{/if}
      <span class="spacer"></span>
      {#if entry.url && !app.mobile}
        <Segmented options={modes} value={mode} label={t('feeds.mode')} onchange={pickMode} />
      {/if}
      <IconButton icon={Star} label={entry.starred ? t('feeds.unstar') : t('feeds.star')} pressed={entry.starred} onclick={onstar} flat />
      {#if entry.url}
        <IconButton icon={Clock} label={entry.later ? t('feeds.later.off') : t('feeds.later')} pressed={entry.later} onclick={onlater} flat />
      {/if}
      {#if app.mobile}
        <!-- the phone has no Original view: the page opens in the browser -->
        {#if entry.url}<IconButton icon={ExternalLink} label={t('feeds.open')} onclick={() => entry && onopen(entry.url)} flat />{/if}
      {:else}
        <IconButton icon={FilePlus} label={t('feeds.save_note')} onclick={onnote} flat />
        {#if entry.url}<IconButton icon={BookmarkPlus} label={t('feeds.save_bookmark')} onclick={onbookmark} flat />{/if}
        {#if canPlay}<IconButton icon={Play} label={t('feeds.play', { program: player })} onclick={() => onplay?.()} flat />{/if}
        <IconButton icon={ExternalLink} label={t('feeds.open')} disabled={!entry.url} onclick={() => entry && onopen(entry.url)} flat />
      {/if}
      <span class="anchor" bind:this={moreEl}><IconButton icon={Ellipsis} label={t('feeds.more')} onclick={() => moreEl && onmore(moreEl)} flat /></span>
    </header>

    {#if mode === 'original' && entry.url && !app.mobile}
      <div class="original">
        <p class="note">
          {t('feeds.original.note')}
          <button class="link" onclick={() => entry && onopen(entry.url)}>{t('feeds.open')}</button>
        </p>
        <iframe src={entry.url} title={entry.title} sandbox="allow-scripts allow-forms" referrerpolicy="no-referrer"></iframe>
      </div>
    {:else}
      <div class="scroll" bind:this={readerEl} onscroll={scrolled}>
        <div class="column">
          <p class="byline">
            <Favicon url={feedOf.get(entry.feed_id)?.site || entry.url} size={16} />
            <a class="feed" href={feedsHref({ feed: entry.feed_id })}>{entry.feed}</a>
            <span class="muted">
              {#if entry.author && entry.author !== entry.feed}· {entry.author}{/if}
              · <time datetime={entry.published}>{longDate.format(new Date(entry.published))}</time>
              {#if entry.minutes}· {t('feeds.minutes', { n: entry.minutes })}{/if}
            </span>
          </p>
          <h1>{entry.title || t('feeds.untitled')}</h1>
          {#if youTubeID(entry.url)}
            <button
              class="video"
              onclick={() => (canPlay ? onplay?.() : entry && onopen(entry.url))}
              aria-label={canPlay ? t('feeds.play', { program: player }) : t('feeds.watch')}
              title={canPlay ? t('feeds.play', { program: player }) : t('feeds.watch')}
            >
              <img src={thumb(entry)} alt="" referrerpolicy="no-referrer" />
              <span class="play">▶</span>
            </button>
          {:else if entry.image && !entry.html.includes('<img')}
            <img class="lead" src={entry.image} alt="" loading="lazy" referrerpolicy="no-referrer" />
          {/if}
          {#if entry.enclosure}
            <p class="enclosure">
              <Paperclip size={14} />
              <a href={entry.enclosure.url} onclick={(e) => (e.preventDefault(), entry?.enclosure && onopen(entry.enclosure.url))}>
                {t('feeds.attached', { type: entry.enclosure.type || '?' })}{#if entry.enclosure.length}{' · ' + humanSize(entry.enclosure.length)}{/if}
              </a>
              {#if canPlay && entry.play === entry.enclosure.url}
                <button class="link play-file" onclick={() => onplay?.()}><Play size={14} />{t('feeds.play', { program: player })}</button>
              {/if}
            </p>
          {/if}
          {#if entry.html}
            <div class="content"><Markdown html={entry.html} embeds={false} /></div>
          {:else}
            <p class="muted">{t('feeds.no_text')}</p>
          {/if}
          {#if entry.url}
            <p class="more"><button onclick={() => entry && onopen(entry.url)}><ExternalLink size={14} />{t('feeds.read_on_site')}</button></p>
          {/if}
          {#if next}
            <a class="next" href={feedsHref({ ...place, entry: next.id })}>
              <span class="label">{t('feeds.next')}</span>
              <Favicon url={feedOf.get(next.feed_id)?.site || next.url} size={16} />
              <span class="title">{next.title || t('feeds.untitled')}</span>
              {#if !app.mobile}<kbd>J</kbd>{/if}
            </a>
          {/if}
        </div>
      </div>
    {/if}
  {:else if error}
    <p class="error">{error}</p>
  {:else if !app.mobile}
    {#if onhide}
      <header class="top empty"><IconButton icon={PanelRightClose} label={t('feeds.reader.hide')} onclick={onhide} /></header>
    {/if}
    <div class="placeholder">
      <EmptyState title={t('feeds.pick')} hint={t('feeds.keys')} icon={Rss} />
    </div>
  {/if}
</article>

<style>
  .reader {
    position: relative;
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    background: var(--bg);
  }
  .bar {
    flex: none;
    height: 3px;
    background: linear-gradient(to right, var(--accent) calc(var(--read) * 100%), var(--border) 0);
  }
  .top {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.6rem 1.25rem;
    min-width: 0;
  }
  :global(html.mobile) .top {
    padding: 0.5rem 0.6rem;
    gap: 0.15rem;
  }
  .back {
    display: inline-flex;
    color: var(--fg-muted);
  }
  .anchor {
    display: inline-flex;
  }
  .pos {
    margin-left: 0.4rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  .spacer {
    flex: 1;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 1.5rem 2.5rem 2rem;
  }
  :global(html.mobile) .scroll {
    padding: 0.75rem 1rem 1.5rem;
  }
  .column {
    max-width: 50rem;
    margin: 0 auto;
  }
  .byline {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.4rem;
    margin: 0 0 0.6rem;
    font-size: var(--text-sm);
  }
  .byline .feed {
    color: var(--accent);
    font-weight: 600;
    text-decoration: none;
  }
  .muted {
    color: var(--fg-faint);
  }
  h1 {
    margin: 0 0 1.5rem;
    font-size: 2.1rem;
    line-height: 1.2;
    letter-spacing: -0.01em;
  }
  :global(html.mobile) h1 {
    font-size: 1.4rem;
    margin-bottom: 1rem;
  }
  .lead {
    display: block;
    width: 100%;
    max-height: 28rem;
    object-fit: cover;
    border-radius: var(--radius-lg);
    margin-bottom: 1.5rem;
  }
  .video {
    position: relative;
    display: block;
    width: 100%;
    padding: 0;
    margin-bottom: 1.5rem;
    border: none;
    border-radius: var(--radius-lg);
    overflow: hidden;
    background: #000;
    cursor: pointer;
  }
  .video img {
    display: block;
    width: 100%;
    aspect-ratio: 16 / 9;
    object-fit: cover;
    opacity: 0.9;
  }
  .video .play {
    position: absolute;
    inset: 0;
    display: flex;
    align-items: center;
    justify-content: center;
    color: #fff;
    font-size: 3rem;
    text-shadow: 0 0 1rem rgb(0 0 0 / 0.6);
  }
  .enclosure {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: var(--text-sm);
  }
  .play-file {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    margin-left: 0.5rem;
  }
  .content {
    font-size: 1.15rem;
    line-height: 1.75;
  }
  :global(html.mobile) .content {
    font-size: 1.05rem;
    line-height: 1.65;
  }
  .content :global(img) {
    max-width: 100%;
    height: auto;
    border-radius: var(--radius-lg);
  }
  .content :global(figcaption) {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .content :global(pre) {
    overflow-x: auto;
  }
  .content :global(table) {
    display: block;
    overflow-x: auto;
  }
  .more {
    margin-top: 2rem;
  }
  .more button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
  }
  .next {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    margin-top: 2.5rem;
    padding: 0.8rem 1rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    color: var(--fg);
    text-decoration: none;
  }
  .next:hover {
    border-color: var(--accent);
  }
  .next .label {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
  .next .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
  }
  kbd {
    padding: 0.05rem 0.45rem;
    border-radius: var(--radius-sm);
    background: var(--control);
    color: var(--fg-muted);
    font-family: var(--mono);
    font-size: var(--text-xs);
  }
  .original {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .original .note {
    margin: 0;
    padding: 0.4rem 1.25rem;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    background: var(--bg-alt);
    color: var(--fg-muted);
    font-size: var(--text-sm);
  }
  .link {
    border: none;
    background: none;
    padding: 0;
    color: var(--accent);
    font: inherit;
    cursor: pointer;
  }
  iframe {
    flex: 1;
    width: 100%;
    border: none;
    background: #fff;
  }
  .error {
    padding: 1rem 1.5rem;
    color: var(--danger);
  }
  .top.empty {
    /* in line with the bar of an entry open: its progress line is 3px */
    padding-top: calc(0.6rem + 3px);
  }
  .placeholder {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 1;
    min-height: 0;
  }
</style>
