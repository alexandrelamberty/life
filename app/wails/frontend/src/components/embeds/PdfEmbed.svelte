<script lang="ts">
  // {{< pdf <id> page=3 height=40rem >}}: pdf.js in a sandboxed frame
  // (lib/embeds/pdfframe.ts). pdf.js is loaded only when a PDF is shown.
  // The frame may not print: Print (a file's window, decision 0085) asks it
  // for its pages as images, shows them only on paper, and prints.
  import { t } from '../../lib/i18n.svelte'
  import { onMount, tick } from 'svelte'
  import EmbedFrame from './EmbedFrame.svelte'
  import { cssLength, positive, type Embed } from '../../lib/embeds/embed'
  import { maxPages, pdfFrame } from '../../lib/embeds/pdfframe'

  let { embed }: { embed: Embed } = $props()
  let frame: HTMLIFrameElement
  let note = $state('')
  let pages = $state(0)
  let printPages: string[] = $state([])
  let printed: ((pages: Blob[]) => void) | null = null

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
          note = t('embed.cannot_show', { error: e instanceof Error ? e.message : String(e) })
        }
      } else if (typeof ev.data.pages === 'number') {
        pages = ev.data.pages
      } else if (Array.isArray(ev.data.printPages)) {
        printed?.(ev.data.printPages.filter((b: unknown) => b instanceof Blob))
        printed = null
      } else if (ev.data.error) {
        note = t('embed.pdf.open_it')
      }
    }
    addEventListener('message', onMessage)
    return () => {
      removeEventListener('message', onMessage)
      clear()
    }
  })

  function clear() {
    for (const u of printPages) URL.revokeObjectURL(u)
    printPages = []
  }

  async function print() {
    const blobs = await new Promise<Blob[]>((resolve) => {
      printed = resolve
      frame.contentWindow?.postMessage({ print: true }, '*')
    })
    if (!blobs.length) throw new Error(t('embed.pdf.no_print'))
    clear()
    printPages = blobs.map((b) => URL.createObjectURL(b))
    await tick()
    const imgs = [...document.querySelectorAll<HTMLImageElement>('.print-pages img')]
    await Promise.all(imgs.map((i) => i.decode().catch(() => {})))
    addEventListener('afterprint', clear, { once: true })
    window.print()
  }
</script>

<EmbedFrame
  {embed}
  info={pages ? t('embed.pages', { n: pages }) + (pages > maxPages ? t('embed.pages.shown', { n: maxPages }) : '') : ''}
  {note}
  print={pages ? print : undefined}
  flush
>
  <iframe
    bind:this={frame}
    title={embed.name}
    sandbox="allow-scripts"
    srcdoc={pdfFrame()}
    style:height={cssLength(embed.args.height) ?? '40rem'}
  ></iframe>
  {#if printPages.length}
    <div class="print-pages">
      {#each printPages as u (u)}<img src={u} alt="" />{/each}
    </div>
  {/if}
</EmbedFrame>

<style>
  iframe {
    width: 100%;
    border: 0;
    display: block;
  }
  .print-pages {
    display: none;
  }
  @media print {
    iframe {
      display: none;
    }
    .print-pages {
      display: block;
    }
    .print-pages img {
      display: block;
      width: 100%;
      max-height: 100vh;
      object-fit: contain;
    }
    .print-pages img:not(:last-child) {
      break-after: page;
    }
  }
</style>
