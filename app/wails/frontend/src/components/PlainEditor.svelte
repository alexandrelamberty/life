<script lang="ts">
  // The phone's editor (section 12: a plain Markdown editor with a
  // toolbar): a text area, a row of buttons above the keyboard, and `[[`
  // completion by title that inserts the item's ID, as in the desktop
  // editor. It has the same props and the same insert and set as Editor.
  // variant "page" (the journal, decision 0101) puts the toolbar above the
  // text with a hint, in the text's font, without a box.
  import { t, tx } from '../lib/i18n.svelte'
  import Bold from '@lucide/svelte/icons/bold'
  import Code from '@lucide/svelte/icons/code'
  import Heading from '@lucide/svelte/icons/heading'
  import Italic from '@lucide/svelte/icons/italic'
  import Link from '@lucide/svelte/icons/link'
  import List from '@lucide/svelte/icons/list'
  import ListChecks from '@lucide/svelte/icons/list-checks'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import Brackets from '@lucide/svelte/icons/brackets'
  import { onMount } from 'svelte'
  import { ItemService, type ItemSummary } from '../lib/api'
  import { placeRefs } from '../lib/attach'
  import { apply, type Action } from '../lib/mdtoolbar'
  import { placeLink, wikiLink, wikiTrigger, type Trigger } from '../lib/wikilink'

  let {
    value,
    onchange,
    onsave,
    placeholder = '',
    autofocus = true,
    attach,
    variant = 'box',
    hint = '',
    label,
  }: {
    value: string
    onchange?: (text: string) => void
    onsave?: () => void
    placeholder?: string
    autofocus?: boolean
    /** attach stores files and returns a reference for each; without it there is no attach button. */
    attach?: (files: File[]) => Promise<string[]>
    variant?: 'box' | 'page'
    /** page: a hint at the toolbar's end */
    hint?: string
    /** the text area's accessible name */
    label?: string
  } = $props()

  let area: HTMLTextAreaElement
  let picker: HTMLInputElement | undefined = $state()
  let trigger: Trigger | null = $state(null)
  let found: ItemSummary[] = $state([])
  let asked = 0

  const buttons: { action: Action; icon: typeof Bold }[] = [
    // i18n: toolbar.*
    { action: 'heading', icon: Heading },
    { action: 'bold', icon: Bold },
    { action: 'italic', icon: Italic },
    { action: 'list', icon: List },
    { action: 'task', icon: ListChecks },
    { action: 'link', icon: Link },
    { action: 'wikilink', icon: Brackets },
    { action: 'code', icon: Code },
  ]

  onMount(() => {
    area.value = value
    grow()
    // The page keeps its top (the date, the mood) in view; the cursor waits at the end.
    if (autofocus) area.focus({ preventScroll: variant === 'page' })
  })

  /** grow fits the page variant's text area to its text: the page scrolls, not the area. */
  function grow() {
    if (variant !== 'page' || !area) return
    area.style.height = 'auto'
    area.style.height = `${area.scrollHeight}px`
  }

  function changed() {
    onchange?.(area.value)
    grow()
    complete()
  }

  /** complete looks for an open [[ before the cursor and asks for titles. */
  function complete() {
    const pos = area.selectionStart
    if (pos !== area.selectionEnd) return close()
    const lineStart = area.value.lastIndexOf('\n', pos - 1) + 1
    const t = wikiTrigger(area.value.slice(lineStart, pos), lineStart)
    if (!t) return close()
    trigger = t
    const n = ++asked
    ItemService.Complete(t.query, 8)
      .then((s) => n === asked && (found = s ?? []))
      .catch(() => n === asked && (found = []))
  }

  function close() {
    asked++
    trigger = null
    found = []
  }

  function replace(from: number, to: number, text: string, cursor: number) {
    area.focus()
    area.setSelectionRange(from, to)
    // execCommand keeps the web view's undo; fall back to setting the text.
    if (!document.execCommand?.('insertText', false, text)) {
      area.value = area.value.slice(0, from) + text + area.value.slice(to)
    }
    area.setSelectionRange(cursor, cursor)
    onchange?.(area.value)
    grow()
  }

  function pick(s: ItemSummary) {
    if (!trigger) return
    const link = wikiLink(s.id)
    const at = trigger.from
    replace(at, area.selectionStart, link, at + link.length)
    close()
  }

  function run(action: Action) {
    const before = area.value
    const e = apply(action, before, area.selectionStart, area.selectionEnd)
    // Replace only what changed, so undo and the cursor behave.
    let a = 0
    while (a < before.length && a < e.text.length && before[a] === e.text[a]) a++
    let b = 0
    while (b < before.length - a && b < e.text.length - a && before[before.length - 1 - b] === e.text[e.text.length - 1 - b]) b++
    replace(a, before.length - b, e.text.slice(a, e.text.length - b), e.end)
    area.setSelectionRange(e.start, e.end)
    complete()
  }

  async function files(list: FileList | null) {
    const fs = Array.from(list ?? [])
    if (picker) picker.value = ''
    if (!attach || !fs.length) return
    insert(await attach(fs))
  }

  /** insert adds references where the cursor is. */
  export function insert(refs: string[]) {
    if (!refs.length) return
    const ins = placeRefs(area.value, area.selectionStart, refs)
    replace(ins.from, ins.from, ins.insert, ins.cursor)
  }

  /** insertLink adds a wikilink to ref where the cursor is, inside the line. */
  export function insertLink(ref: string) {
    if (!ref) return
    const ins = placeLink(area.value, area.selectionStart, wikiLink(ref))
    replace(ins.from, ins.from, ins.insert, ins.cursor)
  }

  /** edit replaces from–to with text (a box ticked in the preview), the cursor left in its place in the text. */
  export function edit(from: number, to: number, text: string) {
    if (!area || to > area.value.length) return
    const at = (p: number) => (p <= from ? p : p >= to ? p + text.length - (to - from) : from)
    const [s, e] = [at(area.selectionStart), at(area.selectionEnd)]
    area.value = area.value.slice(0, from) + text + area.value.slice(to)
    area.setSelectionRange(s, e)
    onchange?.(area.value)
    grow()
  }

  /** reveal puts the cursor at pos; the web view scrolls to it. */
  export function reveal(pos: number) {
    if (!area) return
    area.setSelectionRange(pos, pos)
    area.blur() // focusing again scrolls to the cursor
    area.focus()
  }

  /** replaceText replaces every from with to (an attachment ID, decision 0059). */
  export function replaceText(from: string, to: string) {
    if (!area || !from || !area.value.includes(from)) return
    const [s, e] = [area.selectionStart, area.selectionEnd]
    area.value = area.value.replaceAll(from, to)
    area.setSelectionRange(s, e)
    onchange?.(area.value)
  }

  /** set replaces the text (after a merge, the saved text is shown). */
  export function set(text: string) {
    if (area && text !== area.value) area.value = text
    grow()
  }

  function keys(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'Enter')) {
      e.preventDefault()
      onsave?.()
    } else if (e.key === 'Escape' && trigger) {
      e.preventDefault()
      close()
    }
  }
</script>

<div class="plain" class:page={variant === 'page'}>
  <textarea
    bind:this={area}
    {placeholder}
    aria-label={label}
    spellcheck="true"
    autocapitalize="sentences"
    oninput={changed}
    onclick={complete}
    onkeydown={keys}
    onblur={() => setTimeout(close, 150)}
  ></textarea>
  {#if trigger && found.length}
    <ul class="found" role="listbox" aria-label={t('nav.items')}>
      {#each found as s (s.id)}
        <!-- pointerdown keeps the focus (and the keyboard) in the text area -->
        <li role="option" aria-selected="false" onpointerdown={(e) => (e.preventDefault(), pick(s))}>
          <span>{s.title || s.id}</span><span class="muted">{s.type}</span>
        </li>
      {/each}
    </ul>
  {/if}
  <div class="bar" role="toolbar" aria-label={t('toolbar.label')}>
    {#each buttons as b (b.action)}
      <button title={tx(`toolbar.${b.action}`)} aria-label={tx(`toolbar.${b.action}`)} onpointerdown={(e) => e.preventDefault()} onclick={() => run(b.action)}>
        <b.icon size={18} />
      </button>
    {/each}
    {#if attach}
      <button title={t('toolbar.attach')} aria-label={t('toolbar.attach')} onclick={() => picker?.click()}><Paperclip size={18} /></button>
      <input bind:this={picker} type="file" multiple hidden onchange={(e) => files(e.currentTarget.files)} />
    {/if}
    {#if hint}<span class="hint">{hint}</span>{/if}
  </div>
</div>

<style>
  .plain {
    position: relative;
    display: flex;
    flex-direction: column;
    height: 100%;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
    overflow: hidden;
  }
  textarea {
    flex: 1;
    min-height: 0;
    width: 100%;
    resize: none;
    border: none !important;
    border-radius: 0 !important;
    padding: 0.75rem 0.9rem !important;
    font-family: var(--mono);
    font-size: 15px !important;
    line-height: 1.5;
    outline: none !important;
  }
  .bar {
    display: flex;
    overflow-x: auto;
    border-top: 1px solid var(--border);
    background: var(--bg-alt);
  }
  /* Nine buttons share the width; a narrow screen scrolls them. */
  .bar button {
    flex: 1 0 2.25rem;
    padding: 0;
    background: none;
    border: none;
    border-radius: 0;
    color: var(--fg);
  }
  .found {
    position: absolute;
    left: 0.5rem;
    right: 0.5rem;
    bottom: 3.25rem;
    max-height: 40%;
    overflow: auto;
    margin: 0;
    padding: 0.25rem 0;
    list-style: none;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
  }
  .found li {
    display: flex;
    justify-content: space-between;
    gap: 1rem;
    padding: 0.6rem 0.8rem;
  }
  .found li:active {
    background: var(--bg-hover);
  }

  /* The journal's page: toolbar first, then the text in the reading font. */
  .page {
    border: none;
    border-radius: 0;
    background: none;
    overflow: visible;
  }
  .page .bar {
    order: -1;
    align-items: center;
    gap: 0.15rem;
    padding: 0.35rem 0;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    background: none;
    overflow: visible;
  }
  .page .bar button {
    flex: 0 0 2rem;
    height: 2rem;
    border-radius: var(--radius-sm);
    color: var(--fg-muted);
  }
  .page .bar button:hover {
    background: var(--bg-hover);
    color: var(--fg);
  }
  .page .hint {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-left: auto;
    padding-right: 0.25rem;
    color: var(--fg-faint);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .page textarea {
    flex: none;
    min-height: 12rem;
    overflow: hidden;
    padding: 1.25rem 0 !important;
    background: none;
    font-family: inherit;
    font-size: 16px !important;
    line-height: 1.75;
  }
  .page .found {
    top: 3rem;
    bottom: auto;
    max-height: 18rem;
  }
</style>
