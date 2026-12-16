<script lang="ts">
  // Rendered, sanitised Markdown (core/render). Clicks on links are handled
  // here: a wikilink opens its object, a footnote scrolls, an attachment opens
  // in its default program, anything else goes to the system browser. The webview itself never navigates away.
  // Attachment shortcodes arrive as placeholders (div.life-embed); the viewer
  // of each kind is mounted into them (decision 0037). Links to attachments
  // (a.life-file) get their file's icon and size and, beside them, Open (in
  // the default program) and Pop out (decision 0063); the error lines of
  // shortcodes a warning icon. Code blocks marked "<language> run"
  // (div.life-run) get a Run bar on the desktop (decision 0039).
  import { t } from '../lib/i18n.svelte'
  import { mount, onDestroy, unmount } from 'svelte'
  import Code from '@lucide/svelte/icons/code'
  import Copy from '@lucide/svelte/icons/copy'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import PictureInPicture2 from '@lucide/svelte/icons/picture-in-picture-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import FileIcon from './FileIcon.svelte'
  import IconButton from './IconButton.svelte'
  import RunPanel from './RunPanel.svelte'
  import { ItemService, UI, message } from '../lib/api'
  import { canPopOut, humanSize } from '../lib/attach'
  import { draw, typesetMath, type DiagramKind } from '../lib/diagrams'
  import { embedKey, readEmbed } from '../lib/embeds/embed'
  import { viewers } from '../lib/embeds/viewers'
  import { routeFor } from '../lib/route'
  import { app, go } from '../lib/state.svelte'

  let {
    html,
    embeds = true,
    runItem = '',
    runPreview = false,
    follow,
    tick,
  }: {
    html: string
    /** mount viewers into shortcode placeholders (off for a text file shown inside one) */
    embeds?: boolean
    /** the saved item html is the body of: its run blocks can run */
    runItem?: string
    /** the editor's preview: run blocks show a Run bar that asks to save first */
    runPreview?: boolean
    /** opens a wikilink's object instead of going to its page in this window (the quick viewer) */
    follow?: (kind: string, id: string) => unknown
    /** ticks (checked) or unticks task-list box n (data-task): the boxes can be clicked (decision 0054) */
    tick?: (n: number, checked: boolean) => Promise<unknown>
  } = $props()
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
  // Run bars, by block: a block whose code is unchanged keeps its bar (and a
  // run's output) when the HTML is rendered again.
  interface Bar {
    box: HTMLElement
    comp: ReturnType<typeof mount>
  }
  let bars = new Map<string, Bar>()

  $effect(() => {
    void html
    if (!root) return
    const next = new Map<string, Bar>()
    if ((runItem || runPreview) && (app.settings?.platform?.run_code ?? false)) {
      for (const el of root.querySelectorAll<HTMLElement>('div.life-run')) {
        const lang = el.dataset.lang ?? ''
        const block = Number(el.dataset.block)
        const key = [runItem, block, lang, el.querySelector('pre')?.textContent ?? ''].join('|')
        let bar = bars.get(key)
        if (bar) bars.delete(key)
        else {
          const box = document.createElement('div')
          box.className = 'life-run-bar'
          bar = { box, comp: mount(RunPanel, { target: box, props: { item: runItem, block, lang } }) }
        }
        el.append(bar.box)
        next.set(key, bar)
      }
    }
    for (const b of bars.values()) unmount(b.comp)
    bars = next
  })

  // Task-list boxes are rendered disabled; with tick they can be clicked.
  $effect(() => {
    void html
    if (!root || !tick) return
    for (const box of root.querySelectorAll<HTMLInputElement>('input[type=checkbox][data-task]')) {
      box.disabled = false
      box.title = box.checked ? t('md.untick') : t('md.tick')
    }
  })

  // Diagrams and math (decision 0056): drawn after each render. Work for an
  // element the HTML no longer holds (rendered again meanwhile) is dropped.
  // The theme, watched: diagrams are drawn for it, so a change redraws them.
  let dark = $state(document.documentElement.dataset.theme === 'dark')
  const themeWatch = new MutationObserver(() => (dark = document.documentElement.dataset.theme === 'dark'))
  themeWatch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  onDestroy(() => themeWatch.disconnect())

  $effect(() => {
    void html
    if (!root) return
    typesetMath(root).catch(() => {}) // the TeX stays as text
  })

  $effect(() => {
    void html
    const isDark = dark
    if (!root) return
    for (const box of root.querySelectorAll<HTMLElement>('div.life-diagram')) {
      box.querySelectorAll('.life-diagram-image, .life-diagram-error').forEach((el) => el.remove())
      box.classList.remove('drawn')
      const kind = box.dataset.kind as DiagramKind
      const src = box.querySelector('pre')?.textContent ?? ''
      if ((kind !== 'mermaid' && kind !== 'dot') || !src.trim()) continue
      box.classList.add('drawing')
      draw(kind, src, isDark)
        .then((url) => {
          if (!box.isConnected) return
          const img = document.createElement('img')
          img.className = 'life-diagram-image'
          img.alt = t('md.diagram', { kind: kind === 'dot' ? 'Graphviz' : 'Mermaid' })
          img.src = url
          box.append(img)
          box.classList.add('drawn')
        })
        .catch((err) => {
          if (!box.isConnected) return
          const p = document.createElement('p')
          p.className = 'life-diagram-error'
          p.textContent = message(err).split('\n').slice(0, 6).join('\n')
          box.append(p)
        })
        .finally(() => box.classList.remove('drawing'))
    }
  })

  async function change(e: Event) {
    const box = e.target as HTMLInputElement
    if (!tick || !box.matches('input[type=checkbox][data-task]')) return
    const checked = box.checked
    box.disabled = true // until the text is saved and rendered again
    try {
      await tick(Number(box.dataset.task), checked)
    } catch (err) {
      box.checked = !checked
      app.notify(message(err), true)
    } finally {
      box.disabled = false
    }
  }

  // Icons mounted into the rendered HTML; unmounted when it is rendered again.
  let marks: ReturnType<typeof mount>[] = []

  $effect(() => {
    void html
    if (!root) return
    for (const m of marks) unmount(m)
    marks = []
    for (const a of root.querySelectorAll<HTMLAnchorElement>('a.life-file')) {
      const box = a.closest<HTMLElement>('div.life-embed')
      if (embeds && box && viewers[box.dataset.kind ?? '']) continue // a viewer replaces it
      const icon = document.createElement('span')
      icon.className = 'life-file-icon'
      a.prepend(icon)
      marks.push(mount(FileIcon, { target: icon, props: { mime: a.dataset.mime ?? '', name: a.textContent ?? '', size: 15 } }))
      const size = Number(a.dataset.size)
      if (size > 0) {
        const s = document.createElement('span')
        s.className = 'life-file-size'
        s.textContent = humanSize(size)
        a.append(s)
      }
      if (a.classList.contains('missing')) {
        a.title = t('md.missing')
        continue
      }
      // Beside the link: open it in its program, or pop the app's viewer out.
      const id = (a.getAttribute('href') ?? '').replace(/^\/attachment\//, '')
      const name = a.textContent ?? ''
      const pop = canPopOut({ mobile: app.mobile, route: app.route.name, mime: a.dataset.mime ?? '', name })
      const open = app.settings?.platform?.open_files ?? true
      if (!id || (!pop && !open)) continue
      const actions = document.createElement('span')
      actions.className = 'life-file-actions'
      const act = (f: () => Promise<unknown>) => () => f().catch((err) => app.notify(message(err), true))
      if (open) {
        const props = { icon: ExternalLink, label: t('md.open_file', { name }), size: 14, flat: true, onclick: act(() => ItemService.OpenAttachment(id)) }
        marks.push(mount(IconButton, { target: actions, props }))
      }
      if (pop) {
        const props = { icon: PictureInPicture2, label: t('md.pop_out', { name }), size: 14, flat: true, onclick: act(() => UI.OpenFile(id)) }
        marks.push(mount(IconButton, { target: actions, props }))
      }
      a.after(actions)
    }
    // Code blocks (div.life-code, decision 0055) and runnable ones: the
    // language and a Copy button, over the block's top right corner.
    for (const box of root.querySelectorAll<HTMLElement>('div.life-code, div.life-run, div.life-diagram')) {
      const pre = box.querySelector('pre')
      if (!pre || box.closest('.life-embed')) continue
      const tools = document.createElement('div')
      tools.className = 'life-code-tools'
      const lang = box.classList.contains('life-run') ? '' : box.dataset.lang
      if (lang) {
        const l = document.createElement('span')
        l.className = 'life-code-lang'
        l.textContent = lang
        tools.append(l)
      }
      const copy = async () => {
        try {
          await navigator.clipboard.writeText(pre.textContent ?? '')
          app.notify(t('md.copied'))
        } catch (e) {
          app.notify(message(e), true)
        }
      }
      if (box.classList.contains('life-diagram')) {
        // The diagram or its source: Markdown.svelte draws it (drawDiagrams).
        const source = () => box.classList.toggle('show-source')
        marks.push(mount(IconButton, { target: tools, props: { icon: Code, label: t('md.source'), size: 14, flat: true, onclick: source } }))
      }
      marks.push(mount(IconButton, { target: tools, props: { icon: Copy, label: t('md.copy'), size: 14, flat: true, onclick: copy } }))
      box.prepend(tools)
    }
    // Headings with an id (h-<slug>): a # link to themselves, shown on hover.
    for (const h of root.querySelectorAll<HTMLElement>('h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]')) {
      const a = document.createElement('a')
      a.className = 'heading-anchor'
      a.href = '#' + h.id.replace(/^h-/, '')
      a.textContent = '#'
      a.setAttribute('aria-hidden', 'true')
      a.tabIndex = -1
      h.append(a)
    }
    for (const p of root.querySelectorAll<HTMLElement>('.life-embed-error')) {
      const icon = document.createElement('span')
      icon.className = 'life-file-icon'
      p.prepend(icon)
      marks.push(mount(TriangleAlert, { target: icon, props: { size: 16 } }))
    }
  })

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
  onDestroy(() => {
    drop(live)
    for (const m of marks) unmount(m)
    for (const b of bars.values()) unmount(b.comp)
  })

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
        if (!to) app.notify(t('md.not_found', { ref }), true)
        else if (follow) await follow(lo.kind, lo.id)
        else go(to)
      } else if (href.startsWith('#')) {
        // Footnotes by their id; headings by their slug (ids are h-<slug>).
        const frag = decodeURIComponent(href.slice(1))
        const el = root.querySelector(`[id="${CSS.escape(frag)}"]`) ?? root.querySelector(`[id="${CSS.escape('h-' + frag)}"]`)
        el?.scrollIntoView({ behavior: 'smooth' })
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
<div class="markdown" bind:this={root} onclick={click} onchange={change}>
  <!-- sanitised by core/render -->
  {@html html}
</div>
