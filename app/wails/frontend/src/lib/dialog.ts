// Confirmation dialogs in the app's theme, instead of window.confirm
// (decision 0045). confirmDialog (state.svelte.ts) asks through a
// ConfirmQueue; App.svelte shows the current request with ConfirmDialog.

export interface ConfirmOptions {
  title: string
  /** What happens, in a sentence or two. */
  message?: string
  /** The confirm button; default "OK". */
  confirm?: string
  /** The cancel button; default "Cancel". */
  cancel?: string
  /** A deletion or a loss: the confirm button is red and the focus starts on Cancel. */
  danger?: boolean
}

export interface ConfirmRequest extends ConfirmOptions {
  /** Answers the request; later answers are ignored. */
  answer(ok: boolean): void
}

/**
 * ConfirmQueue shows one request at a time: a question asked while another
 * is open waits for it. changed is called with the request to show, or null.
 */
export class ConfirmQueue {
  current: ConfirmRequest | null = null
  private waiting: ConfirmRequest[] = []

  constructor(private changed: (r: ConfirmRequest | null) => void = () => {}) {}

  ask(o: ConfirmOptions): Promise<boolean> {
    return new Promise((resolve) => {
      let done = false
      const r: ConfirmRequest = {
        ...o,
        answer: (ok) => {
          if (done) return
          done = true
          resolve(ok)
          this.current = this.waiting.shift() ?? null
          this.changed(this.current)
        },
      }
      if (this.current) {
        this.waiting.push(r)
        return
      }
      this.current = r
      this.changed(r)
    })
  }
}
