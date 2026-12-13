<script lang="ts">
  // {{< render <id> height=30rem >}}: an attached Markdown, HTML or SVG file,
  // rendered by Go (decision 0058): Markdown as a body of its own, HTML
  // sanitised, SVG as an image. HTML and SVG attachments get it by type.
  // A sketch (an SVG the sketch pad made, decision 0059) gets an Edit
  // button: the edited drawing takes the old one's place.
  import PenLine from '@lucide/svelte/icons/pen-line'
  import EmbedFrame from './EmbedFrame.svelte'
  import IconButton from '../IconButton.svelte'
  import Markdown from '../Markdown.svelte'
  import { ItemService, message } from '../../lib/api'
  import { cssLength, type Embed } from '../../lib/embeds/embed'
  import { readRendered } from '../../lib/embeds/source'
  import { fromSVG, type Sketch } from '../../lib/sketch'
  import { openSketch, utf8Base64 } from '../../lib/sketchpad.svelte'
  import { app } from '../../lib/state.svelte'

  let { embed }: { embed: Embed } = $props()
  let html = $state('')
  let note = $state('')
  let loaded = $state(false)
  let sketch = $state.raw<Sketch | null>(null) // plain data, handed to the pad

  $effect(() => {
    const e = embed
    note = ''
    readRendered(e)
      .then((r) => {
        html = r?.html ?? ''
        loaded = true
      })
      .catch((err) => (note = 'cannot show it: ' + message(err)))
    sketch = null
    // A share's SVG is not edited here: the sketch pad replaces attachments.
    if (!e.share && (e.mime.startsWith('image/svg') || /\.svg$/i.test(e.name))) {
      fetch(e.src)
        .then((r) => (r.ok ? r.text() : ''))
        .then((t) => (sketch = fromSVG(t)))
        .catch(() => {}) // not editable here
    }
  })

  function edit() {
    const e = embed
    if (!sketch) return
    openSketch({
      sketch,
      save: async (svg) => {
        const n = await ItemService.ReplaceAttachment(e.id, e.name || 'sketch.svg', utf8Base64(svg))
        // The item's open edit holds the old ID: put the new one in its text too.
        if (n && app.editor?.id === n.owner_id) app.editor.replace(e.id, n.id)
        app.changed()
      },
    })
  }
</script>

<EmbedFrame {embed} info={sketch ? 'sketch' : loaded ? 'rendered' : ''} {note} flush>
  {#snippet tools()}
    {#if sketch}<IconButton flat icon={PenLine} size={15} label="Edit the sketch" onclick={edit} />{/if}
  {/snippet}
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
