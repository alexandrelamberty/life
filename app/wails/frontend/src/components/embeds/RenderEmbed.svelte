<script lang="ts">
  // {{< render <id> height=30rem >}}: an attached Markdown, HTML or SVG file,
  // rendered by Go (decision 0058): Markdown as a body of its own, HTML
  // sanitised, SVG as an image. HTML and SVG attachments get it by type.
  import EmbedFrame from './EmbedFrame.svelte'
  import Markdown from '../Markdown.svelte'
  import { ItemService, message } from '../../lib/api'
  import { cssLength, type Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
  let html = $state('')
  let note = $state('')
  let loaded = $state(false)

  $effect(() => {
    const e = embed
    note = ''
    ItemService.RenderFile(e.id)
      .then((r) => {
        html = r?.html ?? ''
        loaded = true
      })
      .catch((err) => (note = 'cannot show it: ' + message(err)))
  })
</script>

<EmbedFrame {embed} info={loaded ? 'rendered' : ''} {note} flush>
  {#if loaded}
    <div class="rendered" style:max-height={cssLength(embed.args.height) ?? '32rem'}>
      {#if html.trim()}<Markdown {html} embeds={false} />{:else}<p class="muted">Nothing to show.</p>{/if}
    </div>
  {/if}
</EmbedFrame>

<style>
  .rendered {
    overflow: auto;
    padding: 0.75rem 1rem;
  }
  .rendered :global(img.life-svg) {
    display: block;
    max-width: 100%;
    margin: 0 auto;
  }
</style>
