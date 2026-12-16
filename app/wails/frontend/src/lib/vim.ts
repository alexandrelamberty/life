// Vim keys in the editor (decision 0095): @replit/codemirror-vim (MIT),
// turned on by app.vim. :w, :wq and :x save as Ctrl+S does (saving ends
// the editing in Life); :q leaves an unchanged text, :q! drops the
// changes.

import type { Extension } from '@codemirror/state'
import { EditorView, ViewPlugin } from '@codemirror/view'
import { Vim, getCM, vim } from '@replit/codemirror-vim'

/** What the ex commands do in one editor. */
export interface VimActions {
  save: () => void
  /** quit leaves the editor; force (:q!) drops the changes. */
  quit: (force: boolean) => void
}

const actions = new WeakMap<EditorView, VimActions>()
let defined = false

/** bang reads the ! of :q! from an ex command's parameters. */
export function bang(p: { input?: string; argString?: string }): boolean {
  return /^\s*!/.test(p.argString ?? '') || /^\s*[a-z]+!/i.test(p.input ?? '')
}

function define() {
  if (defined) return
  defined = true
  const act = (cm: { cm6: EditorView }) => actions.get(cm.cm6)
  Vim.defineEx('write', 'w', (cm) => act(cm)?.save())
  Vim.defineEx('wq', 'wq', (cm) => act(cm)?.save())
  Vim.defineEx('xit', 'x', (cm) => act(cm)?.save())
  Vim.defineEx('quit', 'q', (cm, p) => act(cm)?.quit(bang(p)))
}

/** vimKeys is the Vim mode with its status line; put it before other keymaps. */
export function vimKeys(a: VimActions): Extension {
  define()
  return [
    vim({ status: true }),
    ViewPlugin.define((view) => {
      actions.set(view, a)
      return { destroy: () => actions.delete(view) }
    }),
  ]
}

/** inVimNormal is true when the editor has Vim keys and is not in insert mode. */
export function inVimNormal(view: EditorView): boolean {
  const cm = getCM(view)
  return !!cm && !cm.state.vim?.insertMode
}
