<script lang="ts">
  // The frame every shortcode viewer sits in (decision 0037), so they all
  // look alike: a header with the file's icon and name (a click opens the
  // file, Markdown.svelte handles it), its size and what the viewer knows of
  // it (pages, length, dimensions…), a note when something went wrong, the
  // viewer's own tools and an Open button; then the viewer; then the
  // shortcode's caption.
  //
  // In a file's own window (decisions 0063, 0085) the viewer fills the
  // window, edge to edge, and the header's text and buttons go to a status
  // bar under it, with Save… and Print.
  import { t } from '../../lib/i18n.svelte'
  import type { Snippet } from 'svelte'
  import Download from '@lucide/svelte/icons/download'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import PictureInPicture2 from '@lucide/svelte/icons/picture-in-picture-2'
  import Printer from '@lucide/svelte/icons/printer'
  import FileIcon from '../FileIcon.svelte'
  import { UI, message } from '../../lib/api'
  import { canPopOut, canPrint, humanSize, inFileWindow } from '../../lib/attach'
  import type { Embed } from '../../lib/embeds/embed'
  import { app } from '../../lib/state.svelte'

  let {
    embed,
    info = '',
    note = '',
    flush = false,
    print,
    tools,
    children,
  }: {
    embed: Embed
    /** what the viewer knows: "12 pages", "3:05", "1920 × 1080" */
    info?: string
    /** what went wrong, in red */
    note?: string
    /** no padding around the viewer: it fills the frame (video, PDF, tables) */
    flush?: boolean
    /** prints the file, for a viewer that cannot print the page as it is (PDF); else the page prints */
    print?: () => Promise<void>
    /** buttons of the viewer, before Open */
    tools?: Snippet
    children: Snippet
  } = $props()

  let facts = $derived([embed.size ? humanSize(embed.size) : '', info].filter(Boolean).join(' · '))
  // The phone opens no other program (decision 0034).
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  // Pop the viewer out into a window of its own (decision 0063).
  let canPop = $derived(canPopOut({ mobile: app.mobile, route: app.route.name, mime: embed.mime, name: embed.name }))

  // A file's own window: status bar, Save… and Print (decision 0085).
  let win = $derived(inFileWindow(app.route.name))
  let save = $derived(embed.save ?? (embed.id ? () => UI.SaveAttachment(embed.id, embed.name) : undefined))
  let printing = $state(false)

  async function saveCopy() {
    try {
      if (await save?.()) app.notify(t('embed.saved', { name: embed.name }))
    } catch (e) {
      app.notify(message(e), true)
    }
  }

  async function printFile() {
    printing = true
    try {
      if (print) await print()
      else window.print()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      printing = false
    }
  }

  async function popOut() {
    if (embed.popOut) return embed.popOut()
    try {
      await UI.OpenFile(embed.id)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

{#if win}
  <figure class="frame window">
    <div class="body">{@render children()}</div>
    {#if embed.args.caption}<figcaption>{embed.args.caption}</figcaption>{/if}
    <div class="status">
      <FileIcon mime={embed.mime} name={embed.name} />
      <span class="name" title={embed.share ? `${embed.share.share}: ${embed.share.path}` : embed.name}>{embed.name}</span>
      {#if facts}<span class="facts">{facts}</span>{/if}
      {#if note}<span class="note">{note}</span>{/if}
      <span class="tools">
        {@render tools?.()}
        {#if canOpen}
          {#if embed.open}
            <button class="act" onclick={embed.open} title={t('embed.open.title')}><ExternalLink size={14} /> {t('embed.open')}</button>
          {:else}
            <a class="act" href={embed.src} title={t('embed.open.title')}><ExternalLink size={14} /> {t('embed.open')}</a>
          {/if}
        {/if}
        {#if save}
          <button class="act" onclick={saveCopy} title={t('embed.save.title')}><Download size={14} /> {t('embed.save')}</button>
        {/if}
        {#if canPrint(embed.kind)}
          <button class="act" onclick={printFile} disabled={printing} title={t('embed.print.title')}>
            <Printer size={14} />
            {printing ? t('embed.preparing') : t('embed.print')}
          </button>
        {/if}
      </span>
      <span class="hint">{t('embed.esc')}</span>
    </div>
  </figure>
{:else}
<figure class="frame">
  <div class="head">
    <FileIcon mime={embed.mime} name={embed.name} />
    {#if embed.open}
      <button class="name" onclick={embed.open} title={canOpen ? t('embed.open.title') : embed.name}>{embed.name}</button>
    {:else}
      <a class="name" href={embed.src} title={canOpen ? t('embed.open.title') : embed.name}>{embed.name}</a>
    {/if}
    {#if facts}<span class="facts">{facts}</span>{/if}
    {#if note}<span class="note">{note}</span>{/if}
    <span class="tools">
      {@render tools?.()}
      {#if canPop && (embed.id || embed.popOut)}
        <button class="open" onclick={popOut} title={t('embed.pop_out')} aria-label={t('embed.pop_out')}><PictureInPicture2 size={15} /></button>
      {/if}
      {#if canOpen && embed.open}
        <button class="open" onclick={embed.open} title={t('embed.open.title')} aria-label={t('embed.open.title')}><ExternalLink size={15} /></button>
      {:else if canOpen}
        <a class="open" href={embed.src} title={t('embed.open.title')} aria-label={t('embed.open.title')}><ExternalLink size={15} /></a>
      {/if}
    </span>
  </div>
  <div class="body" class:pad={!flush}>{@render children()}</div>
  {#if embed.args.caption}<figcaption>{embed.args.caption}</figcaption>{/if}
</figure>
{/if}

<style>
  .frame {
    margin: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    overflow: hidden;
  }
  .head {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 2.1rem;
    padding: 0.25rem 0.4rem 0.25rem 0.6rem;
    background: var(--bg-alt);
    border-bottom: 1px solid var(--border);
    font-size: 0.82em;
    line-height: 1.3;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--fg);
    font-weight: 600;
    text-decoration: none;
  }
  button.name {
    border: none;
    background: none;
    padding: 0;
    font: inherit;
    font-weight: 600;
    cursor: pointer;
  }
  .name:hover {
    text-decoration: underline;
  }
  .facts {
    flex: none;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  .note {
    min-width: 0;
    color: var(--danger);
  }
  .tools {
    margin-left: auto;
    display: flex;
    flex: none;
    align-items: center;
    gap: 0.15rem;
  }
  .open {
    display: inline-flex;
    border: none;
    background: none;
    cursor: pointer;
    padding: 0.3rem;
    border-radius: 4px;
    color: var(--fg-muted);
  }
  .open:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .body.pad {
    padding: 0.6rem;
  }
  /* A file's own window (decision 0085): no border, no padding; the
     status bar holds what the header did. */
  .frame.window {
    border: none;
    border-radius: 0;
  }
  .status {
    flex: none;
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2rem;
    padding: 0.2rem 0.5rem 0.2rem 0.6rem;
    background: var(--bg-alt);
    border-top: 1px solid var(--border);
    font-size: 0.82em;
    line-height: 1.3;
  }
  .act {
    display: inline-flex;
    align-items: center;
    gap: 0.3em;
    border: none;
    background: none;
    cursor: pointer;
    padding: 0.25rem 0.45rem;
    border-radius: 4px;
    color: var(--fg-muted);
    font: inherit;
    text-decoration: none;
    white-space: nowrap;
  }
  .act:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .hint {
    flex: none;
    color: var(--fg-muted);
    white-space: nowrap;
  }
  @media print {
    .status {
      display: none;
    }
  }
  figcaption {
    padding: 0.4rem 0.6rem;
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
    font-size: 0.85em;
    font-style: italic;
  }
</style>
