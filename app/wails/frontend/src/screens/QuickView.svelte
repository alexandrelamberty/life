<script lang="ts">
  // The quick viewer window (decision 0047): one item, read only, opened
  // from the quick list or by `life-desktop --view <id>`. Escape closes it
  // (back to the list); Ctrl+Enter opens the item in Life, E edits it there.
  // A wikilink to an item shows that item in a quick viewer; to anything
  // else, in Life. The pin (P) keeps viewers open: while it is on, every
  // item opens in a viewer of its own and none is replaced (decision 0068),
  // for every viewer at once. A viewer of its own (?own=1) closes its own
  // window; the reusable one hides.
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Pin from '@lucide/svelte/icons/pin'
  import PinOff from '@lucide/svelte/icons/pin-off'
  import IconButton from '../components/IconButton.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { ItemService, SettingsService, UI, message, type Item } from '../lib/api'
  import { itemHref, itemTypes, routeFor } from '../lib/route'
  import { Cancelled, app, draftHref } from '../lib/state.svelte'
  import { onShown, windowTitle } from '../lib/quicklist'
  import { Window } from '@wailsio/runtime'

  let { id }: { id: string } = $props()

  /** This window is a viewer of its own, not the reusable one. */
  let own = $derived(app.route.query.own === '1')
  /** Viewers are kept open (the pin, the same in every viewer). */
  let keep = $state(false)

  async function readKeep() {
    try {
      keep = !!(await SettingsService.Prefs())?.keep_viewers
    } catch {
      // keeps what it shows
    }
  }
  // Another viewer may have changed it: read it again when this one shows or gets the focus.
  $effect(() => {
    readKeep()
    const off = onShown(readKeep)
    addEventListener('focus', readKeep)
    return () => (off(), removeEventListener('focus', readKeep))
  })

  async function togglePin() {
    try {
      const p = await SettingsService.Prefs()
      if (!p) return
      await SettingsService.SetPrefs({ ...p, keep_viewers: !keep })
      keep = !keep
    } catch (e) {
      error = message(e)
    }
  }

  /** close closes this viewer: its own window, or hides the reusable one. */
  function close() {
    if (own) Window.Close().catch(() => {})
    else UI.CloseQuick('viewer')
  }

  let item: Item | null = $state(null)
  let html = $state('')
  let error = $state('')
  let body: HTMLElement | undefined = $state()

  // Another item: its own content only, not the last one's while it loads.
  let loaded = ''
  $effect(() => {
    void app.version
    const want = id
    if (want !== loaded) (item = null), (html = ''), (error = '')
    loaded = want
    Promise.all([ItemService.Get(want), ItemService.Render(want)])
      .then(([it, r]) => {
        if (want !== id) return
        item = it
        html = r?.html ?? ''
        error = ''
        // The window's title is the item's (the window manager's bar, Alt+Tab).
        Window.SetTitle(windowTitle(it?.title ?? '')).catch(() => {})
      })
      .catch((e) => {
        if (want === id) (item = null), (error = message(e))
      })
  })

  // Another item: back to its top.
  $effect(() => {
    void id
    body?.scrollTo(0, 0)
  })

  /** openInLife shows the item in the main window, in its editor with edit. */
  async function openInLife(edit = false) {
    if (!item) return
    try {
      const d = edit ? await ItemService.Edit(item.id) : null
      if (edit && !d) return
      await UI.OpenMain(d ? draftHref(d) : itemHref(item.type, item.id))
      close()
    } catch (e) {
      if (!(e instanceof Cancelled)) error = message(e)
    }
  }

  async function follow(kind: string, target: string) {
    if ((itemTypes as readonly string[]).includes(kind)) await UI.OpenViewer(target)
    else await UI.OpenMain(routeFor(kind, target) ?? '')
  }

  function keys(e: KeyboardEvent) {
    if (app.confirm || app.chooser) return
    const typing = (e.target as HTMLElement)?.closest?.('input, textarea, select, [contenteditable]')
    if (e.key === 'Escape') close()
    else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) openInLife()
    else if (!typing && !e.ctrlKey && !e.metaKey && !e.altKey && e.key.toLowerCase() === 'p') togglePin()
    else if (!typing && !e.ctrlKey && !e.metaKey && !e.altKey && e.key.toLowerCase() === 'e') openInLife(true)
    else return
    e.preventDefault()
  }
</script>

<svelte:window onkeydown={keys} />

<div class="quick">
  {#if error}
    <p class="error">{error}</p>
  {:else if item}
    <header class="row">
      <div class="head">
        <h1>{item.title || '(untitled)'}</h1>
        <div class="muted small">
          {item.type} · {new Date(item.updated).toLocaleString()}{item.notebook ? ` · ${item.notebook}` : ''}{#each item.tags as t (t)}&nbsp;#{t}{/each}
        </div>
      </div>
      <span class="spacer"></span>
      <IconButton
        icon={keep ? Pin : PinOff}
        label={keep ? 'Viewers kept open: each item opens in a viewer of its own (P to turn off)' : 'Keep viewers open: the next item opens in a new viewer (P)'}
        pressed={keep}
        onclick={togglePin}
      />
      <IconButton icon={Pencil} label="Edit in Life (E)" onclick={() => openInLife(true)} />
      <IconButton icon={ExternalLink} label="Open in Life (Ctrl+Enter)" onclick={() => openInLife()} />
    </header>
    <div class="body" bind:this={body}>
      {#if html.trim()}<Markdown {html} runItem={item.id} {follow} />{:else if item.type !== 'memo'}<p class="muted">No text.</p>{/if}
    </div>
    <footer class="muted small">Esc closes · E edits in Life · Ctrl+Enter opens in Life · P {keep ? 'lets the next item replace a viewer' : 'keeps viewers open'}</footer>
  {/if}
</div>

<style>
  .quick {
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem 1rem;
    background: var(--panel);
  }
  header {
    align-items: flex-start;
    border-bottom: 1px solid var(--border);
    padding-bottom: 0.5rem;
  }
  .head {
    min-width: 0;
  }
  h1 {
    font-size: 1.2rem;
    margin: 0 0 0.2rem;
    overflow-wrap: anywhere;
  }
  .body {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }
  .small {
    font-size: 0.8em;
  }
  p {
    margin: 0;
  }
</style>
