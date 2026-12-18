<script lang="ts">
  // A bookmarked page as a small browser window (decision 0119): the site
  // itself, live and scaled down, when it lets the app frame it (asked
  // through BookmarkService.Framable, desktop only); otherwise the page's
  // picture, or its icon and description. The page cannot be used inside:
  // a click opens it (onopen). Triage and the library's details column
  // show it on top.
  import { BookmarkService } from '../../lib/api'
  import { pageWidth } from '../../lib/bookmarks'
  import { t } from '../../lib/i18n.svelte'
  import { app } from '../../lib/state.svelte'
  import Favicon from '../ui/Favicon.svelte'

  let {
    id,
    url,
    host,
    picture,
    description = '',
    live,
    onopen,
  }: {
    /** the bookmark, for its picture at /preview/<id> */
    id: string
    url: string
    host: string
    /** a picture may be had (row.preview) */
    picture: boolean
    description?: string
    /** show the site live when it allows it */
    live: boolean
    onopen: () => void
  } = $props()

  let frame = $state<boolean | null>(null)
  let pictureFailed = $state(false)
  let w = $state(0)
  let h = $state(0)
  const scale = $derived(w > 0 ? w / pageWidth : 0.5)

  $effect(() => {
    const u = url
    frame = null
    pictureFailed = false
    if (!live || app.mobile) return
    BookmarkService.Framable(u)
      .then((ok) => u === url && (frame = ok))
      .catch(() => u === url && (frame = false))
  })
</script>

<div class="shot">
  <div class="chrome">
    <span></span><span></span><span></span><code>{host || url}</code>
    {#if live && frame}<span class="live">{t('bookmarks.preview.live')}</span>{/if}
  </div>
  <button class="pic" bind:clientWidth={w} bind:clientHeight={h} onclick={onopen} title={t('bookmarks.preview.open')}>
    {#if live && frame}
      <iframe
        src={url}
        title={t('bookmarks.preview.of', { host: host || url })}
        sandbox="allow-scripts"
        referrerpolicy="no-referrer"
        tabindex="-1"
        style:width="{pageWidth}px"
        style:height="{h / scale}px"
        style:transform="scale({scale})"
      ></iframe>
    {:else if picture && !pictureFailed}
      <img src={`/preview/${id}`} alt="" onerror={() => (pictureFailed = true)} />
    {:else}
      <span class="tile"><Favicon {url} size={40} /><span class="faint">{description}</span></span>
    {/if}
  </button>
</div>

<style>
  .shot {
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  .chrome {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.5rem 0.8rem;
    border-bottom: 1px solid var(--border);
    background: var(--bg-alt);
  }
  .chrome > span:not(.live) {
    width: 0.65rem;
    height: 0.65rem;
    border-radius: 50%;
    background: var(--border-strong);
  }
  .chrome code {
    overflow: hidden;
    min-width: 0;
    margin-left: 0.8rem;
    padding: 0.1rem 0.8rem;
    border-radius: 999px;
    background: var(--panel);
    color: var(--fg-muted);
    font-size: var(--text-xs);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .live {
    margin-left: auto;
    color: var(--fg-faint);
    font-size: var(--text-xs);
  }
  .pic {
    position: relative;
    display: block;
    overflow: hidden;
    width: 100%;
    height: var(--preview-h, 15rem);
    padding: 0;
    border: none;
    border-radius: 0;
    background: var(--panel);
    cursor: pointer;
  }
  .pic:hover {
    background: var(--panel);
  }
  :global(html.mobile) .pic {
    height: 9rem;
    min-height: 0;
  }
  iframe {
    position: absolute;
    top: 0;
    left: 0;
    border: none;
    background: #fff;
    color-scheme: light; /* a page without its own colours shows as in a browser */
    transform-origin: 0 0;
    pointer-events: none;
  }
  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
  }
  .tile {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.75rem;
    height: 100%;
    padding: 1rem 3rem;
    text-align: center;
  }
  .faint {
    color: var(--fg-faint);
    font-size: var(--text-sm);
  }
</style>
