<script lang="ts">
  // A CodeMirror editor for Life Markdown, with `[[` completion by title
  // that inserts the item's ID (section 13). Files pasted or dropped in are
  // handed to attach, and the references it returns are inserted.
  import { t } from '../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import { Compartment, EditorState, Prec } from '@codemirror/state'
  import { EditorView, keymap, placeholder as ph, drawSelection, highlightActiveLine } from '@codemirror/view'
  import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
  import { markdown } from '@codemirror/lang-markdown'
  import { syntaxHighlighting, defaultHighlightStyle, indentOnInput, bracketMatching } from '@codemirror/language'
  import { searchKeymap, highlightSelectionMatches } from '@codemirror/search'
  import {
    autocompletion,
    completionKeymap,
    closeBrackets,
    closeBracketsKeymap,
    completionStatus,
    moveCompletionSelection,
    startCompletion,
    type CompletionContext,
    type CompletionResult,
  } from '@codemirror/autocomplete'
  import { ItemService, events, on } from '../lib/api'
  import { closedAfter, linkMime, placeLink, wikiLink, wikiTrigger } from '../lib/wikilink'
  import { placeRefs, refMime } from '../lib/attach'
  import { shortcode, shortcodeTrigger } from '../lib/embeds/embed'
  import { spell as spellChecker } from '../lib/spell/checker'
  import { spellcheck, type SpellMenu } from '../lib/spell/extension'
  import { wordCompletion } from '../lib/spell/complete'
  import { inVimNormal, vimKeys } from '../lib/vim'
  import { app } from '../lib/state.svelte'
  import ContextMenu, { type MenuEntry } from './ContextMenu.svelte'

  let {
    value,
    onchange,
    onsave,
    placeholder = '',
    autofocus = true,
    attach,
    attachPaths,
    attachments,
    spell,
    vim = false,
    onquit,
    oncursor,
  }: {
    value: string
    onchange?: (text: string) => void
    onsave?: () => void
    placeholder?: string
    autofocus?: boolean
    /** attach stores files and returns a reference for each; without it files are not taken. */
    attach?: (files: File[]) => Promise<string[]>
    /**
     * attachPaths stores files dropped from the file manager, given as paths
     * (desktop: the webview's own drop has no files there), and returns a
     * reference for each; without it such drops are not taken.
     */
    attachPaths?: (paths: string[]) => Promise<string[]>
    /** attachments lists the files `{{<` offers to embed; without it there is no such completion. */
    attachments?: () => Promise<{ id: string; filename: string; mime: string }[]>
    /**
     * spell checks spelling in this language: an item's lang field, '' for
     * the default one (decision 0094). Without it nothing is checked.
     */
    spell?: string
    /** vim turns on Vim keys (app.vim, decision 0095). */
    vim?: boolean
    /** onquit is Vim's :q (force: :q!). */
    onquit?: (force: boolean) => void
    /** oncursor is told where the cursor is when it moves. */
    oncursor?: (pos: number) => void
  } = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined
  const spelling = new Compartment()
  const keys = new Compartment()

  function vimExtension(on: boolean) {
    return on ? vimKeys({ save: () => onsave?.(), quit: (force) => onquit?.(force) }) : []
  }

  // Vim keys turned on or off in Settings.
  $effect(() => {
    const on = vim
    view?.dispatch({ effects: keys.reconfigure(vimExtension(on)) })
  })

  /**
   * Ctrl+N and Ctrl+P complete the word (decision 0095), or move in the
   * open list; in Vim's normal mode they stay Vim's.
   */
  const completeKeys = Prec.highest(
    keymap.of([
      { key: 'Ctrl-n', run: (v) => !inVimNormal(v) && (completionStatus(v.state) === 'active' ? moveCompletionSelection(true)(v) : startCompletion(v)) },
      { key: 'Ctrl-p', run: (v) => !inVimNormal(v) && (completionStatus(v.state) === 'active' ? moveCompletionSelection(false)(v) : startCompletion(v)) },
    ]),
  )
  let spellMenu = $state<SpellMenu | null>(null)

  function spellExtension(lang: string | undefined) {
    if (lang === undefined) return []
    const checker = spellChecker()
    return spellcheck(checker, lang, (m) => {
      spellMenu = m
    })
  }

  // A new language (the lang field changed): check again with it.
  $effect(() => {
    const lang = spell
    view?.dispatch({ effects: spelling.reconfigure(spellExtension(lang)) })
  })

  // A dictionary that does not load is told once.
  $effect(() => {
    if (spell === undefined) return
    return spellChecker().onChange(() => {
      const c = spellChecker()
      if (c.error) {
        app.notify(c.error, true)
        c.error = ''
      }
    })
  })

  /** The menu closed (a pick, Escape, a click elsewhere): typing goes on in the editor. */
  function closeSpellMenu() {
    spellMenu = null
    view?.focus()
  }

  function spellEntries(m: SpellMenu): MenuEntry[] {
    const list: MenuEntry[] = m.suggestions.map((s) => ({ label: s, action: () => m.replace(s) }))
    if (list.length === 0) list.push({ label: t('spell.no_suggestions'), action: () => {}, disabled: true })
    list.push(null, { label: t('spell.add_word', { word: m.word }), action: m.add })
    return list
  }

  async function wikilinks(ctx: CompletionContext): Promise<CompletionResult | null> {
    const line = ctx.state.doc.lineAt(ctx.pos)
    const t = wikiTrigger(line.text.slice(0, ctx.pos - line.from), line.from)
    if (!t) return null
    const found = await ItemService.Complete(t.query, 20)
    // The ]] the editor added when [[ was typed is replaced too.
    const after = line.text.slice(ctx.pos - line.from)
    return {
      from: t.from,
      to: ctx.pos + closedAfter(after, ']]'),
      filter: false,
      options: (found ?? []).map((s) => ({
        label: s.title || s.id,
        detail: s.type,
        apply: wikiLink(s.id),
      })),
    }
  }

  /** shortcodes completes `{{<` at the start of a line with the item's attachments (decision 0037). */
  async function shortcodes(ctx: CompletionContext): Promise<CompletionResult | null> {
    if (!attachments) return null
    const line = ctx.state.doc.lineAt(ctx.pos)
    const t = shortcodeTrigger(line.text.slice(0, ctx.pos - line.from), line.from)
    if (!t) return null
    const q = t.query.toLowerCase()
    const list = (await attachments()).filter((a) => a.filename.toLowerCase().includes(q))
    const after = line.text.slice(ctx.pos - line.from)
    return {
      from: t.from,
      to: ctx.pos + closedAfter(after, '}}'),
      filter: false,
      options: list.map((a) => ({ label: a.filename, detail: a.mime, apply: shortcode(a.id) })),
    }
  }

  /** files takes the files of a paste or drop, if attachments are on. */
  function files(list: FileList | null | undefined, pos: () => number): boolean {
    const fs = Array.from(list ?? [])
    if (!attach || fs.length === 0) return false
    const at = pos()
    attach(fs).then((refs) => refs.length && insertAt(at, refs))
    return true
  }

  function insertAt(pos: number, refs: string[]) {
    if (!view) return
    pos = Math.min(pos, view.state.doc.length)
    const ins = placeRefs(view.state.doc.toString(), pos, refs)
    view.dispatch({ changes: { from: ins.from, insert: ins.insert }, selection: { anchor: ins.cursor } })
    view.focus()
  }

  /** insert adds references where the cursor is. */
  export function insert(refs: string[]) {
    if (view && refs.length) insertAt(view.state.selection.main.head, refs)
  }

  function linkAt(pos: number, ref: string) {
    if (!view) return
    pos = Math.min(pos, view.state.doc.length)
    const ins = placeLink(view.state.doc.toString(), pos, wikiLink(ref))
    view.dispatch({ changes: { from: ins.from, insert: ins.insert }, selection: { anchor: ins.cursor } })
    view.focus()
  }

  /** insertLink adds a wikilink to ref where the cursor is, inside the line. */
  export function insertLink(ref: string) {
    if (view && ref) linkAt(view.state.selection.main.head, ref)
  }

  // Files dropped from the file manager arrive from the backend as paths,
  // with the drop point: attached and referenced at that point in the text.
  $effect(() => {
    const take = attachPaths
    if (!take) return
    return on(events.filesDropped, (d: { paths: string[]; x: number; y: number }) => {
      const el = document.elementFromPoint(d.x, d.y)
      if (!view || !el || !host.contains(el) || !d.paths?.length) return
      const at = view.posAtCoords({ x: d.x, y: d.y }) ?? view.state.selection.main.head
      take(d.paths).then((refs) => refs.length && insertAt(at, refs))
    })
  })

  onMount(() => {
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: value,
        extensions: [
          keys.of(vimExtension(vim)), // before the other keymaps
          completeKeys,
          history(),
          drawSelection(),
          highlightActiveLine(),
          indentOnInput(),
          bracketMatching(),
          closeBrackets(),
          highlightSelectionMatches(),
          // Frontmatter ends with ---, which would make the line above it a
          // setext heading: Life Markdown uses ATX headings only in the editor.
          markdown({ extensions: [{ remove: ['SetextHeading'] }] }),
          syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
          autocompletion({ override: [wikilinks, shortcodes, wordCompletion(spellChecker(), () => spell ?? '')], activateOnTyping: true }),
          spelling.of(spellExtension(spell)),
          EditorView.lineWrapping,
          ph(placeholder),
          keymap.of([
            { key: 'Mod-s', preventDefault: true, run: () => (onsave?.(), true) },
            { key: 'Mod-Enter', preventDefault: true, run: () => (onsave?.(), true) },
            ...closeBracketsKeymap,
            ...defaultKeymap,
            ...searchKeymap,
            ...historyKeymap,
            ...completionKeymap,
            indentWithTab,
          ]),
          EditorView.domEventHandlers({
            paste: (e, v) => {
              if (!files(e.clipboardData?.files, () => v.state.selection.main.head)) return false
              e.preventDefault()
              return true
            },
            drop: (e, v) => {
              const pos = () => v.posAtCoords({ x: e.clientX, y: e.clientY }) ?? v.state.selection.main.head
              // An attachment dragged from the Attachments panel: its reference on a line of its own.
              const ref = e.dataTransfer?.getData(refMime)
              if (ref) {
                e.preventDefault()
                insertAt(pos(), [ref])
                return true
              }
              // A link dragged from the Links panel: a wikilink where it is dropped.
              const link = e.dataTransfer?.getData(linkMime)
              if (link) {
                e.preventDefault()
                linkAt(pos(), link)
                return true
              }
              if (!files(e.dataTransfer?.files, pos)) return false
              e.preventDefault()
              return true
            },
          }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged) onchange?.(u.state.doc.toString())
            if (u.docChanged || u.selectionSet) oncursor?.(u.state.selection.main.head)
          }),
        ],
      }),
    })
    if (autofocus) view.focus()
    return () => view?.destroy()
  })

  /** edit replaces from–to with text (a box ticked in the preview), the cursor left where it is. */
  export function edit(from: number, to: number, text: string) {
    if (view && to <= view.state.doc.length) view.dispatch({ changes: { from, to, insert: text } })
  }

  /** reveal puts the cursor at pos and scrolls its line to the top (a heading of the outline). */
  export function reveal(pos: number) {
    if (!view) return
    pos = Math.min(pos, view.state.doc.length)
    view.dispatch({ selection: { anchor: pos }, effects: EditorView.scrollIntoView(pos, { y: 'start', yMargin: 8 }) })
    view.focus()
  }

  /** replaceText replaces every from with to (an attachment ID, decision 0059), one undoable change. */
  export function replaceText(from: string, to: string) {
    if (!view || !from) return
    const text = view.state.doc.toString()
    const changes = []
    for (let i = text.indexOf(from); i >= 0; i = text.indexOf(from, i + from.length)) changes.push({ from: i, to: i + from.length, insert: to })
    if (changes.length) view.dispatch({ changes })
  }

  /** set replaces the text (after a merge, the saved text is shown). */
  export function set(text: string) {
    if (view && text !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } })
    }
  }
</script>

<div class="editor" bind:this={host} data-file-drop-target={attachPaths ? 'editor' : undefined}></div>
{#if spellMenu}
  <ContextMenu x={spellMenu.x} y={spellMenu.y} entries={spellEntries(spellMenu)} onclose={closeSpellMenu} />
{/if}

<style>
  .editor {
    height: 100%;
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--panel);
  }
  .editor :global(.cm-editor) {
    height: 100%;
  }
  .editor :global(.cm-scroller) {
    font-family: var(--mono);
    font-size: 13px;
    line-height: 1.55;
  }
  .editor :global(.cm-content) {
    padding: 0.75rem 0;
  }
  .editor :global(.cm-line) {
    padding: 0 0.9rem;
  }
  .editor :global(.cm-activeLine) {
    background: color-mix(in srgb, var(--bg-hover) 50%, transparent);
  }
  .editor :global(.cm-editor.cm-focused) {
    outline: none;
  }
  .editor :global(.cm-cursor) {
    border-left-color: var(--fg);
  }
  .editor :global(.cm-selectionBackground),
  .editor :global(.cm-editor.cm-focused .cm-selectionBackground) {
    background: color-mix(in srgb, var(--accent) 30%, transparent) !important;
  }
  .editor :global(.cm-tooltip) {
    background: var(--panel);
    border: 1px solid var(--border);
    color: var(--fg);
  }
  .editor :global(.cm-tooltip-autocomplete ul li[aria-selected]) {
    background: var(--accent);
    color: var(--accent-fg);
  }
</style>
