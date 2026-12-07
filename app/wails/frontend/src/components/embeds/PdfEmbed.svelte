<script lang="ts">
  // {{< pdf <id> page=3 height=40rem >}}: pdf.js in a sandboxed frame
  // (lib/embeds/pdfframe.ts). pdf.js is loaded only when a PDF is shown.
  import { onMount } from 'svelte'
  import Caption from './Caption.svelte'
  import { cssLength, positive, type Embed } from '../../lib/embeds/embed'
  import { maxPages, pdfFrame } from '../../lib/embeds/pdfframe'

  let { embed }: { embed: Embed } = $props()
  let frame: HTMLIFrameElement
  let note = $state('')
  let pages = $state(0)

  onMount(() => {
    const onMessage = async (ev: MessageEvent) => {
      if (ev.source !== frame.contentWindow || typeof ev.data !== 'object' || !ev.data) return
      if (ev.data.ready) {
        try {
          const [lib, worker, res] = await Promise.all([
            import('pdfjs-dist/legacy/build/pdf.min.mjs?raw'),
            import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?raw'),
            fetch(embed.src),
          ])
          if (!res.ok) throw new Error((await res.text()) || res.statusText)
          const data = await res.arrayBuffer()
          frame.contentWindow?.postMessage({ lib: lib.default, worker: worker.default, data, page: positive(embed.args.page) ?? 1 }, '*', [data])
        } catch (e) {
          note = 'cannot show it: ' + (e instanceof Error ? e.message : String(e))
        }
      } else if (typeof ev.data.pages === 'number') {
        pages = ev.data.pages
      } else if (ev.data.error) {
        note = 'cannot show it here: open it'
      }
    }
    addEventListener('message', onMessage)
    return () => removeEventListener('message', onMessage)
  })
</script>

<figure>
  <iframe
    bind:this={frame}
    title={embed.name}
    sandbox="allow-scripts"
    srcdoc={pdfFrame}
    style:height={cssLength(embed.args.height) ?? '40rem'}
  ></iframe>
  <Caption {embed} caption={embed.args.caption} note={note || (pages > maxPages ? `the first ${maxPages} pages` : '')} />
</figure>

<style>
  figure {
    margin: 0;
  }
  iframe {
    width: 100%;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    display: block;
  }
</style>
