<script lang="ts">
  // Rendered, sanitised Markdown (core/render). Clicks on links are handled
  // here: a wikilink opens its object, a footnote scrolls, an attachment opens
  // in its default program, anything else goes to the system browser. The webview itself never navigates away.
  // Attachment shortcodes arrive as placeholders (div.life-embed); the viewer
  // of each kind is mounted into them (decision 0037).
  import { mount, onDestroy, unmount } from 'svelte'
  import { ItemService, UI, message } from '../lib/api'
  import { embedKey, readEmbed } from '../lib/embeds/embed'
  import { viewers } from '../lib/embeds/viewers'
  import { routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  /** embeds: mount viewers into shortcode placeholders (off for a text file shown inside one). */
  let { html, embeds = true }: { html: string; embeds?: boolean } = $props()
  let root: HTMLElement

  // A mounted viewer lives in a box of its own inside its placeholder. When
  // the HTML is rendered again (the editor's preview, as you type), a box
  // whose placeholder is still there moves into the new one, so a video
  // keeps playing and a sheet keeps its tab.
  interface Live {
    box: HTMLElement
    viewer?: Record<string, unknown>
    gone?: boolean
  }
  let live = new Map<string, Live>()

  $effect(() => {
    void html
    if (!embeds || !root) return
    const next = new Map<string, Live>()
    const seen = new Map<string, number>()
    for (const el of root.querySelectorAll<HTMLElement>('div.life-embed')) {
      const e = readEmbed(el)
      const load = e && viewers[e.kind]
      if (!e || !load) continue
      const nth = seen.get(embedKey(e, 0)) ?? 0
      seen.set(embedKey(e, 0), nth + 1)
      const key = embedKey(e, nth)
      const old = live.get(key)
      if (old) {
        el.replaceChildren(old.box)
        live.delete(key)
        next.set(key, old)
        continue
      }
      const entry: Live = { box: document.createElement('div') }
      next.set(key, entry)
      load()
        .then((m) => {
          if (entry.gone) return
          el.replaceChildren(entry.box)
          entry.viewer = mount(m.default, { target: entry.box, props: { embed: e } })
        })
        .catch(() => {}) // the fallback link stays
    }
    drop(live)
    live = next
  })

  function drop(m: Map<string, Live>) {
    for (const v of m.values()) {
      v.gone = true
      if (v.viewer) unmount(v.viewer)
    }
  }
  onDestroy(() => drop(live))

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
