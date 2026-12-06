<script lang="ts">
  // Rendered, sanitised Markdown (core/render). Clicks on links are handled
  // here: a wikilink opens its object, a footnote scrolls, an attachment opens
  // in its default program, anything else goes to the system browser. The webview itself never navigates away.
  import { ItemService, UI, message } from '../lib/api'
  import { routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let { html }: { html: string } = $props()
  let root: HTMLElement

  async function click(e: MouseEvent) {
    const a = (e.target as HTMLElement).closest('a')
    if (!a || !root.contains(a)) return
    e.preventDefault()
    const ref = a.dataset.ref
    const href = a.getAttribute('href') ?? ''
    try {
      if (ref) {
        const lo = await ItemService.Locate(ref)
        const to = lo && routeFor(lo.kind, lo.id)
        if (to) go(to)
        else app.notify(`Not found: ${ref}`, true)
      } else if (href.startsWith('#')) {
        root.querySelector(`[id="${CSS.escape(href.slice(1))}"]`)?.scrollIntoView({ behavior: 'smooth' })
      } else if (href.startsWith('/attachment/')) {
        await ItemService.OpenAttachment(href.slice('/attachment/'.length))
      } else if (/^(https?|mailto|tel):/i.test(href)) {
        await UI.OpenURL(href)
      }
    } catch (err) {
      app.notify(message(err), true)
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="markdown" bind:this={root} onclick={click}>
  <!-- sanitised by core/render -->
  {@html html}
</div>
