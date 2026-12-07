<script lang="ts">
  // {{< text <id> lang=go height=30rem >}}: a text file, highlighted as
  // code, or rendered when it is Markdown. Go renders both (a fenced block
  // through ItemService.Preview), so they look like the rest of the text.
  import Caption from './Caption.svelte'
  import Markdown from '../Markdown.svelte'
  import { ItemService, message } from '../../lib/api'
  import { cssLength, fence, languageOf, type Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
  const MAX = 1 << 20
  let html = $state('')
  let note = $state('')

  $effect(() => {
    const e = embed
    load(e)
  })

  async function load(e: Embed) {
    try {
      const res = await fetch(e.src)
      if (!res.ok) throw new Error((await res.text()) || res.statusText)
      const buf = await res.arrayBuffer()
      if (buf.byteLength > MAX) note = 'the first megabyte'
      const text = new TextDecoder().decode(buf.slice(0, MAX))
      const markdown = e.mime === 'text/markdown' || /\.(md|markdown)$/i.test(e.name)
      const src = markdown && !e.args.lang ? text : fence(text, e.args.lang ?? languageOf(e.name))
      html = (await ItemService.Preview(src))?.html ?? ''
    } catch (err) {
      note = 'cannot show it: ' + message(err)
    }
  }
</script>

<figure>
  <div class="text" style:max-height={cssLength(embed.args.height) ?? '24rem'}>
    <Markdown {html} embeds={false} />
  </div>
  <Caption {embed} caption={embed.args.caption} {note} />
</figure>

<style>
  figure {
    margin: 0;
  }
  .text {
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 0 0.75rem;
  }
  .text :global(pre) {
    margin: 0.5rem -0.75rem;
  }
</style>
