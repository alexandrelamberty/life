<script lang="ts">
  // The phone's editor (section 12: a plain Markdown editor with a
  // toolbar): a text area, a row of buttons above the keyboard, and `[[`
  // completion by title that inserts the item's ID, as in the desktop
  // editor. It has the same props and the same insert and set as Editor.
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
  }: {
    value: string
    onchange?: (text: string) => void
    onsave?: () => void
    placeholder?: string
    autofocus?: boolean
    /** attach stores files and returns a reference for each; without it there is no attach button. */
    attach?: (files: File[]) => Promise<string[]>
  } = $props()

  let area: HTMLTextAreaElement
  let picker: HTMLInputElement | undefined = $state()
  let trigger: Trigger | null = $state(null)
  let found: ItemSummary[] = $state([])
  let asked = 0

  const buttons: { action: Action; label: string; icon: typeof Bold }[] = [
    { action: 'heading', label: 'Heading', icon: Heading },
    { action: 'bold', label: 'Bold', icon: Bold },
    { action: 'italic', label: 'Italic', icon: Italic },
    { action: 'list', label: 'List', icon: List },
    { action: 'task', label: 'Task', icon: ListChecks },
    { action: 'link', label: 'Link', icon: Link },
    { action: 'wikilink', label: 'Link to an item', icon: Brackets },
    { action: 'code', label: 'Code', icon: Code },
  ]

  onMount(() => {
    area.value = value
    if (autofocus) area.focus()
  })

  function changed() {
    onchange?.(area.value)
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

  /** edit replaces from–to with text (a box ticked in the preview), the cursor left where it is. */
  export function edit(from: number, to: number, text: string) {
    if (!area || to > area.value.length) return
    const [s, e] = [area.selectionStart, area.selectionEnd]
    area.value = area.value.slice(0, from) + text + area.value.slice(to)
    area.setSelectionRange(s, e)
    onchange?.(area.value)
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

<div class="plain">
  <textarea
    bind:this={area}
    {placeholder}
    spellcheck="true"
    autocapitalize="sentences"
    oninput={changed}
    onclick={complete}
    onkeydown={keys}
    onblur={() => setTimeout(close, 150)}
  ></textarea>
  {#if trigger && found.length}
    <ul class="found" role="listbox" aria-label="Items">
      {#each found as s (s.id)}
        <!-- pointerdown keeps the focus (and the keyboard) in the text area -->
        <li role="option" aria-selected="false" onpointerdown={(e) => (e.preventDefault(), pick(s))}>
          <span>{s.title || s.id}</span><span class="muted">{s.type}</span>
        </li>
      {/each}
    </ul>
  {/if}
  <div class="bar" role="toolbar" aria-label="Formatting">
    {#each buttons as b (b.action)}
      <button title={b.label} aria-label={b.label} onpointerdown={(e) => e.preventDefault()} onclick={() => run(b.action)}>
        <b.icon size={18} />
      </button>
    {/each}
    {#if attach}
      <button title="Attach a file" aria-label="Attach a file" onclick={() => picker?.click()}><Paperclip size={18} /></button>
      <input bind:this={picker} type="file" multiple hidden onchange={(e) => files(e.currentTarget.files)} />
    {/if}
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
</style>
