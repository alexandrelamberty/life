<script lang="ts">
  // The line under an embedded attachment: its name (a click opens the file,
  // Markdown.svelte handles it) and an optional note.
  import type { Embed } from '../../lib/embeds/embed'

  let { embed, note = '', caption = '' }: { embed: Embed; note?: string; caption?: string } = $props()
</script>

<div class="caption-line">
  {#if caption}<span class="caption">{caption}</span> ·{/if}
  <a href={embed.src}>{embed.name}</a>{#if note}<span class="note"> · {note}</span>{/if}
</div>

<style>
  .caption-line {
    font-size: 0.8em;
    color: var(--fg-muted);
    margin-top: 0.25rem;
  }
  .caption {
    color: var(--fg);
  }
  .note {
    color: var(--danger);
  }
</style>
