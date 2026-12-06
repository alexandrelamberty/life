<script lang="ts">
  // A CodeMirror editor for Life Markdown, with `[[` completion by title
  // that inserts the item's ID (section 13).
  import { onMount } from 'svelte'
  import { EditorState } from '@codemirror/state'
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
    type CompletionContext,
    type CompletionResult,
  } from '@codemirror/autocomplete'
  import { ItemService } from '../lib/api'
  import { wikiLink, wikiTrigger } from '../lib/wikilink'

  let {
    value,
    onchange,
    onsave,
    placeholder = '',
    autofocus = true,
  }: {
    value: string
    onchange?: (text: string) => void
    onsave?: () => void
    placeholder?: string
    autofocus?: boolean
  } = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined

  async function wikilinks(ctx: CompletionContext): Promise<CompletionResult | null> {
    const line = ctx.state.doc.lineAt(ctx.pos)
    const t = wikiTrigger(line.text.slice(0, ctx.pos - line.from), line.from)
    if (!t) return null
    const found = await ItemService.Complete(t.query, 20)
    // Typing ]] after the query is left alone: replace through the cursor only.
    return {
      from: t.from,
      to: ctx.pos,
      filter: false,
      options: (found ?? []).map((s) => ({
        label: s.title || s.id,
        detail: s.type,
        apply: wikiLink(s.id),
      })),
    }
  }

  onMount(() => {
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: value,
        extensions: [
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
          autocompletion({ override: [wikilinks], activateOnTyping: true }),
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
          EditorView.updateListener.of((u) => {
            if (u.docChanged) onchange?.(u.state.doc.toString())
          }),
        ],
      }),
    })
    if (autofocus) view.focus()
    return () => view?.destroy()
  })

  /** set replaces the text (after a merge, the saved text is shown). */
  export function set(text: string) {
    if (view && text !== view.state.doc.toString()) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text } })
    }
  }
</script>

<div class="editor" bind:this={host}></div>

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
