<script lang="ts">
  // {{< render <id> height=30rem >}}: an attached Markdown, HTML or SVG file,
  // rendered by Go (decision 0058): Markdown as a body of its own, HTML
  // sanitised, SVG as an image. HTML and SVG attachments get it by type.
  // A drawing (an SVG the drawing pad made, or an old sketch: decisions
  // 0059, 0088) gets an Edit button: the edited drawing takes its place.
  import { t } from '../../lib/i18n.svelte'
  import PenLine from '@lucide/svelte/icons/pen-line'
  import EmbedFrame from './EmbedFrame.svelte'
  import IconButton from '../IconButton.svelte'
  import Markdown from '../Markdown.svelte'
  import { ItemService, message } from '../../lib/api'
  import { cssLength, type Embed } from '../../lib/embeds/embed'
  import { readRendered } from '../../lib/embeds/source'
  import { editable } from '../../lib/sketch'
  import { openSketch, utf8Base64 } from '../../lib/sketchpad.svelte'
  import { app } from '../../lib/state.svelte'

  let { embed }: { embed: Embed } = $props()
  let html = $state('')
  let note = $state('')
  let loaded = $state(false)
  let drawing = $state('') // the SVG, when the pad can open it

  $effect(() => {
    const e = embed
    note = ''
    readRendered(e)
      .then((r) => {
        html = r?.html ?? ''
        loaded = true
      })
      .catch((err) => (note = t('embed.cannot_show', { error: message(err) })))
    drawing = ''
    // A share's SVG is not edited here: the pad replaces attachments. A
    // whiteboard's picture opens with its board tools from the note's
    // "Open the whiteboard" (decision 0089), not as a plain drawing.
    if (!e.share && e.name !== 'board.svg' && (e.mime.startsWith('image/svg') || /\.svg$/i.test(e.name))) {
      fetch(e.src)
        .then((r) => (r.ok ? r.text() : ''))
        .then((t) => (drawing = editable(t) ? t : ''))
        .catch(() => {}) // not editable here
    }
  })

  function edit() {
    const e = embed
    if (!drawing) return
    openSketch({
      svg: drawing,
      save: async (svg) => {
        const n = await ItemService.ReplaceAttachment(e.id, e.name || 'sketch.svg', utf8Base64(svg))
        // The item's open edit holds the old ID: put the new one in its text too.
        if (n && app.editor?.id === n.owner_id) app.editor.replace(e.id, n.id)
        app.changed()
      },
    })
  }
</script>

<EmbedFrame {embed} info={drawing ? 'drawing' : loaded ? 'rendered' : ''} {note} flush>
  {#snippet tools()}
    {#if drawing}<IconButton flat icon={PenLine} size={15} label={t('pad.edit')} onclick={edit} />{/if}
  {/snippet}
  {#if loaded}
    <div class="rendered" style:max-height={cssLength(embed.args.height) ?? '32rem'}>
      {#if html.trim()}<Markdown {html} embeds={false} />{:else}<p class="muted">{t('embed.nothing')}</p>{/if}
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
