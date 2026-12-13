<script lang="ts">
  // The frame every shortcode viewer sits in (decision 0037), so they all
  // look alike: a header with the file's icon and name (a click opens the
  // file, Markdown.svelte handles it), its size and what the viewer knows of
  // it (pages, length, dimensions…), a note when something went wrong, the
  // viewer's own tools and an Open button; then the viewer; then the
  // shortcode's caption.
  import type { Snippet } from 'svelte'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import PictureInPicture2 from '@lucide/svelte/icons/picture-in-picture-2'
  import FileIcon from '../FileIcon.svelte'
  import { UI, message } from '../../lib/api'
  import { canPopOut, humanSize } from '../../lib/attach'
  import type { Embed } from '../../lib/embeds/embed'
  import { app } from '../../lib/state.svelte'

  let {
    embed,
    info = '',
    note = '',
    flush = false,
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
    /** buttons of the viewer, before Open */
    tools?: Snippet
    children: Snippet
  } = $props()

  let facts = $derived([embed.size ? humanSize(embed.size) : '', info].filter(Boolean).join(' · '))
  // The phone opens no other program (decision 0034).
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  // Pop the viewer out into a window of its own (decision 0063).
  let canPop = $derived(canPopOut({ mobile: app.mobile, route: app.route.name, mime: embed.mime, name: embed.name }))

  async function popOut() {
    if (embed.popOut) return embed.popOut()
    try {
      await UI.OpenFile(embed.id)
    } catch (e) {
      app.notify(message(e), true)
    }
  }
</script>

<figure class="frame">
  <div class="head">
    <FileIcon mime={embed.mime} name={embed.name} />
    {#if embed.open}
      <button class="name" onclick={embed.open} title={canOpen ? 'Open in its default program' : embed.name}>{embed.name}</button>
    {:else}
      <a class="name" href={embed.src} title={canOpen ? 'Open in its default program' : embed.name}>{embed.name}</a>
    {/if}
    {#if facts}<span class="facts">{facts}</span>{/if}
    {#if note}<span class="note">{note}</span>{/if}
    <span class="tools">
      {@render tools?.()}
      {#if canPop && (embed.id || embed.popOut)}
        <button class="open" onclick={popOut} title="Pop out into a window of its own" aria-label="Pop out into a window of its own"><PictureInPicture2 size={15} /></button>
      {/if}
      {#if canOpen && embed.open}
        <button class="open" onclick={embed.open} title="Open in its default program" aria-label="Open in its default program"><ExternalLink size={15} /></button>
      {:else if canOpen}
        <a class="open" href={embed.src} title="Open in its default program" aria-label="Open in its default program"><ExternalLink size={15} /></a>
      {/if}
    </span>
  </div>
  <div class="body" class:pad={!flush}>{@render children()}</div>
  {#if embed.args.caption}<figcaption>{embed.args.caption}</figcaption>{/if}
</figure>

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
  figcaption {
    padding: 0.4rem 0.6rem;
    border-top: 1px solid var(--border);
    color: var(--fg-muted);
    font-size: 0.85em;
    font-style: italic;
  }
</style>
