<script lang="ts">
  // A PDF of a share in Files' preview (decision 0105): its pages in the
  // sandboxed pdf.js frame (lib/embeds/pdfframe.ts), thumbnails beside them,
  // and a pill under them with the page shown and the zoom. A thumbnail or
  // the pill's arrows go to a page; − and + zoom by steps.
  import { t } from '../../lib/i18n.svelte'
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import Minus from '@lucide/svelte/icons/minus'
  import Plus from '@lucide/svelte/icons/plus'
  import { onMount } from 'svelte'
  import type { Embed } from '../../lib/embeds/embed'
  import { pdfFrame } from '../../lib/embeds/pdfframe'
  import { app } from '../../lib/state.svelte'

  let { embed, thumbs = true, onpages }: { embed: Embed; thumbs?: boolean; onpages?: (n: number) => void } = $props()

  const zooms = [0.5, 0.75, 1, 1.25, 1.5, 2, 3]
  let frame: HTMLIFrameElement
  let pages = $state(0)
  let page = $state(1)
  let zoom = $state(1)
  let note = $state('')
  let thumbURLs: string[] = $state([])

  const post = (m: unknown) => frame?.contentWindow?.postMessage(m, '*')

  onMount(() => {
    const onMessage = async (ev: MessageEvent) => {
      if (ev.source !== frame.contentWindow || typeof ev.data !== 'object' || !ev.data) return
      const d = ev.data
      if (d.ready) {
        try {
          const [lib, worker, res] = await Promise.all([
            import('pdfjs-dist/legacy/build/pdf.min.mjs?raw'),
            import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?raw'),
            fetch(embed.src),
          ])
          if (!res.ok) throw new Error((await res.text()) || res.statusText)
          const data = await res.arrayBuffer()
          const bg = getComputedStyle(frame).backgroundColor // rgb(…), which the frame accepts
          frame.contentWindow?.postMessage({ lib: lib.default, worker: worker.default, data, page: 1, bg }, '*', [data])
        } catch (e) {
          note = t('embed.cannot_show', { error: e instanceof Error ? e.message : String(e) })
        }
      } else if (typeof d.pages === 'number') {
        pages = d.pages
        onpages?.(pages)
        if (thumbs && pages > 1) post({ thumbs: 120 })
      } else if (typeof d.page === 'number') {
        page = d.page
      } else if (Array.isArray(d.thumbs)) {
        clear()
        thumbURLs = d.thumbs.filter((b: unknown) => b instanceof Blob).map((b: Blob) => URL.createObjectURL(b))
      } else if (d.error) {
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
    for (const u of thumbURLs) URL.revokeObjectURL(u)
    thumbURLs = []
  }

  function goto(n: number) {
    if (n < 1 || n > pages) return
    page = n
    post({ goto: n })
  }

  function zoomBy(step: number) {
    const i = zooms.indexOf(zoom)
    const next = zooms[Math.max(0, Math.min(zooms.length - 1, (i < 0 ? 2 : i) + step))]
    if (next === zoom) return
    zoom = next
    post({ zoom })
  }
</script>

<div class="pdf" class:thumbs={thumbs && thumbURLs.length > 1 && !app.mobile}>
  {#if thumbs && thumbURLs.length > 1 && !app.mobile}
    <ol class="strip" aria-label={t('files.pages')}>
      {#each thumbURLs as u, i (u)}
        <li>
          <button class:here={page === i + 1} onclick={() => goto(i + 1)} aria-label={t('files.page_n', { n: i + 1 })} aria-current={page === i + 1 ? 'page' : undefined}>
            <img src={u} alt="" />
          </button>
        </li>
      {/each}
    </ol>
  {/if}
  <div class="view">
    <div class="frame-wrap">
      <iframe bind:this={frame} title={embed.name} sandbox="allow-scripts" srcdoc={pdfFrame()}></iframe>
    </div>
    {#if note}<p class="muted note">{note}</p>{/if}
    {#if pages}
      <div class="pill" role="toolbar" aria-label={t('files.pages')}>
        {#if pages > 1}
          <button class="icon" onclick={() => goto(page - 1)} disabled={page <= 1} aria-label={t('files.page_prev')}><ChevronLeft size={15} /></button>
        {/if}
        <span class="where">{t('files.page_of', { n: page, total: pages })}</span>
        {#if pages > 1}
          <button class="icon" onclick={() => goto(page + 1)} disabled={page >= pages} aria-label={t('files.page_next')}><ChevronRight size={15} /></button>
        {/if}
        <span class="sep"></span>
        <button class="icon" onclick={() => zoomBy(-1)} disabled={zoom <= zooms[0]} aria-label={t('files.zoom_out')}><Minus size={15} /></button>
        <button class="zoom" onclick={() => ((zoom = 1), post({ zoom }))} title={t('files.zoom_fit')}>{Math.round(zoom * 100)} %</button>
        <button class="icon" onclick={() => zoomBy(1)} disabled={zoom >= zooms[zooms.length - 1]} aria-label={t('files.zoom_in')}><Plus size={15} /></button>
      </div>
    {/if}
  </div>
</div>

<style>
  .pdf {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.75rem;
    height: 100%;
    min-height: 0;
  }
  .pdf.thumbs {
    grid-template-columns: 4.5rem minmax(0, 1fr);
  }
  .strip {
    list-style: none;
    margin: 0;
    padding: 0.25rem;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 0.6rem;
  }
  .strip button {
    display: block;
    width: 100%;
    padding: 0;
    border: 2px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--panel);
    cursor: pointer;
    overflow: hidden;
  }
  .strip button.here {
    border-color: var(--accent);
  }
  .strip img {
    display: block;
    width: 100%;
    height: auto;
  }
  .view {
    position: relative;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
  }
  .frame-wrap {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  iframe {
    flex: 1;
    width: 100%;
    border: 0;
    display: block;
    border-radius: var(--radius);
    background: var(--page);
  }
  .note {
    margin: 0.5rem 0;
  }
  .pill {
    align-self: center;
    margin-top: 0.6rem;
    display: inline-flex;
    align-items: center;
    gap: 0.15rem;
    padding: 0.2rem 0.4rem;
    border: 1px solid var(--border);
    border-radius: 999px;
    background: var(--panel);
    box-shadow: var(--shadow-sm);
    font-size: var(--text-sm);
  }
  .pill button {
    border: none;
    background: none;
    padding: 0.2rem 0.35rem;
    border-radius: 999px;
    color: var(--fg);
    display: inline-flex;
    align-items: center;
  }
  .pill button:hover:not(:disabled) {
    background: var(--bg-hover);
  }
  .pill button:disabled {
    opacity: 0.35;
  }
  .where {
    font-weight: 600;
    padding: 0 0.3rem;
    white-space: nowrap;
  }
  .zoom {
    color: var(--fg-muted) !important;
    min-width: 3.4rem;
    justify-content: center;
  }
  .sep {
    width: 1px;
    height: 1rem;
    background: var(--border);
    margin: 0 0.25rem;
  }
</style>
