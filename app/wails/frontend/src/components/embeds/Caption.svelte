<script lang="ts">
  // The line under an embedded attachment: its name (a click opens the file,
  // Markdown.svelte handles it), optional facts about it (info) and a note
  // when something went wrong.
  import type { Embed } from '../../lib/embeds/embed'

  let { embed, note = '', caption = '', info = '' }: { embed: Embed; note?: string; caption?: string; info?: string } = $props()
</script>

<div class="caption-line">
  {#if caption}<span class="caption">{caption}</span> ·{/if}
  <a href={embed.src}>{embed.name}</a>{#if info}<span>{' · ' + info}</span>{/if}{#if note}<span class="note">{' · ' + note}</span>{/if}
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
