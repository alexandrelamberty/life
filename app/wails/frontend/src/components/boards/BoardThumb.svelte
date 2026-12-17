<script module lang="ts">
  // Pictures already read, by attachment ID (a board's picture gets a new
  // ID on each save, so an entry never goes stale); the oldest go first.
  const cache = new Map<string, string>()
  const KEEP = 120

  async function urlOf(id: string): Promise<string> {
    const hit = cache.get(id)
    if (hit) return hit
    const r = await fetch(attachmentSrc(id))
    if (!r.ok) throw new Error(String(r.status))
    const url = URL.createObjectURL(new Blob([await r.text()], { type: 'image/svg+xml' }))
    cache.set(id, url)
    for (const [k, v] of cache) {
      if (cache.size <= KEEP) break
      URL.revokeObjectURL(v)
      cache.delete(k)
    }
    return url
  }
</script>

<script lang="ts">
  // A whiteboard's thumbnail in the gallery (decision 0108): its picture,
  // board.svg. An SVG attachment cannot be an <img> source itself (it is
  // served sandboxed), so its text is read and shown from a blob URL.
  import Presentation from '@lucide/svelte/icons/presentation'
  import { attachmentSrc } from '../../lib/embeds/embed'

  let { picture }: { picture?: string } = $props()

  let src = $state('')
  $effect(() => {
    const want = picture
    src = ''
    if (!want) return
    urlOf(want)
      .then((u) => want === picture && (src = u))
      .catch(() => {})
  })
</script>

{#if src}<img {src} alt="" draggable="false" />{:else}<Presentation size={28} />{/if}

<style>
  img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
</style>
