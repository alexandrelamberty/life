<script lang="ts">
  // {{< doc <id> height=30rem >}}: a DOCX or ODT document, read by Go
  // (core/office, decision 0057) into simple HTML, sanitised there: its
  // headings, paragraphs, lists, tables, links and pictures, not its
  // layout. The Open button opens it in the program that edits it.
  import { locale, t } from '../../lib/i18n.svelte'
  import EmbedFrame from './EmbedFrame.svelte'
  import Markdown from '../Markdown.svelte'
  import { message, type OfficeDocument } from '../../lib/api'
  import { readDocument } from '../../lib/embeds/source'
  import { cssLength, type Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
  let doc = $state<OfficeDocument | null>(null)
  let note = $state('')
  let info = $derived.by(() => {
    if (!doc) return ''
    const words = t('embed.words', { n: doc.words.toLocaleString(locale()) })
    return doc.cut ? t('embed.first_part', { what: words }) : words
  })

  $effect(() => {
    const e = embed
    note = ''
    readDocument(e)
      .then((d) => (doc = d))
      .catch((err) => (note = t('embed.cannot_show', { error: message(err) })))
  })
</script>

<EmbedFrame {embed} {info} {note} flush>
  {#if doc}
    <div class="doc" style:max-height={cssLength(embed.args.height) ?? '32rem'}>
      {#if doc.html.trim()}<Markdown html={doc.html} embeds={false} />{:else}<p class="muted">{t('item.no_text')}</p>{/if}
    </div>
  {/if}
</EmbedFrame>

<style>
  .doc {
    overflow: auto;
    padding: 0.75rem 1rem;
  }
  .doc :global(table) {
    display: table;
    width: auto;
  }
  .doc :global(td > p:last-child) {
    margin-bottom: 0;
  }
  .doc :global(.life-doc-note) {
    color: var(--fg-muted);
    font-style: italic;
  }
</style>
