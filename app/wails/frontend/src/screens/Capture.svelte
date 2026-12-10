<script lang="ts">
  // The quick-capture window (decision 0030): opened by `life-desktop
  // --capture` (bound to a desktop shortcut) or the tray. It opens on the
  // kind buttons: Tab or ←/→ move among them, Enter takes one and goes to
  // the text (opened on a kind, ?kind=task, it opens on the text). In the
  // text, Enter saves and closes; Escape closes.
  import { onMount, untrack } from 'svelte'
  import { ItemService, TaskService, UI, message } from '../lib/api'
  import { href, routeFor } from '../lib/route'
  import { tagList } from '../lib/fields'
  import { onShown } from '../lib/quicklist'
  import { Cancelled, app, withCollection } from '../lib/state.svelte'

  const kinds = ['memo', 'task', 'idea', 'note'] as const
  type Kind = (typeof kinds)[number]
  // ?kind=task (the palette's New task): the kind it starts on.
  const asKind = (k: string | undefined): Kind => (kinds as readonly string[]).includes(k ?? '') ? (k as Kind) : 'memo'
  let start = $derived(asKind(app.route.query.kind))
  let kind: Kind = $state('memo')
  // Only start counts: taking another kind must not run this again.
  $effect(() => {
    const k = start
    untrack(() => {
      kind = k
      focusStart()
    })
  })
  let text = $state('')
  let tags = $state('')
  let error = $state('')
  let busy = $state(false)
  let input: HTMLTextAreaElement
  let kindButtons: HTMLElement

  /** focusStart focuses the button of the kind, or the text when the window was opened on a kind. */
  function focusStart() {
    if (app.route.query.kind) input?.focus()
    else kindButtons?.querySelectorAll('button')[kinds.indexOf(kind)]?.focus()
  }

  /** take selects kind k and goes to the text. */
  function take(k: Kind) {
    kind = k
    input.focus()
  }

  /** kindKeys moves among the kind buttons with ←/→ (Tab does too). */
  function kindKeys(e: KeyboardEvent) {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
    const all = [...kindButtons.querySelectorAll('button')]
    const i = all.indexOf(document.activeElement as HTMLButtonElement)
    all[(i + (e.key === 'ArrowRight' ? 1 : all.length - 1)) % all.length]?.focus()
    e.preventDefault()
  }

  // Shown again (life:shown, quick_desktop.go): an empty form on its kind.
  // The page gets it while the window is still hidden, and WebKit gives the
  // focus back to the last element when the window gets it: focus again
  // then.
  let refocus = false
  onMount(() => {
    focusStart()
    return onShown(() => {
      reset()
      focusStart()
      refocus = true
    })
  })
  function windowFocus() {
    if (refocus) focusStart()
    refocus = false
  }

  /**
   * close hides the window (Go keeps it). It first takes the focus off the
   * text and lets a frame paint: a hidden window paints nothing, so its next
   * showing would start on the old picture of a focused text box.
   */
  async function close() {
    ;(document.activeElement as HTMLElement | null)?.blur()
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
    UI.CloseCapture()
  }

  function reset() {
    text = ''
    tags = ''
    error = ''
    kind = start
  }

  async function save(): Promise<{ kind: string; id: string } | null> {
    const t = text.trim()
    if (!t || busy) return null
    busy = true
    try {
      if (kind === 'task') {
        const task = await withCollection((list) =>
          TaskService.Save({ id: '', list, summary: t, due: { date: '', time: '' }, priority: 0, project: '', body: '' }),
        )
        return task ? { kind: 'task', id: task.id } : null
      }
      // A memo's first line is its text; other types take it as the title.
      const [first, ...rest] = t.split('\n')
      const it = await ItemService.Create({
        type: kind,
        title: kind === 'memo' ? t : first.trim(),
        body: kind === 'memo' ? '' : rest.join('\n').trim(),
        notebook: '',
        tags: tagList(tags),
      })
      return it ? { kind: it.type, id: it.id } : null
    } catch (e) {
      if (!(e instanceof Cancelled)) error = message(e)
      return null
    } finally {
      busy = false
    }
  }

  async function saveAndClose() {
    if (await save()) {
      reset()
      close()
    }
  }

  async function saveAndOpen() {
    const r = await save()
    if (!r) return
    reset()
    await UI.OpenMain(routeFor(r.kind, r.id) ?? href('today'))
    close()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      reset()
      close()
    } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      saveAndOpen()
    } else if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      saveAndClose()
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && !app.chooser && key(e)} onfocus={windowFocus} />

<div class="capture">
  <!-- svelte-ignore a11y_interactive_supports_focus -->
  <div class="row kinds" role="radiogroup" aria-label="Kind" bind:this={kindButtons} onkeydown={kindKeys}>
    {#each kinds as k (k)}
      <button class:active={kind === k} role="radio" aria-checked={kind === k} onclick={() => take(k)}>{k}</button>
    {/each}
  </div>
  <textarea
    bind:this={input}
    bind:value={text}
    onkeydown={key}
    rows="3"
    placeholder={kind === 'task' ? 'What needs doing?' : kind === 'memo' ? 'Jot it down…' : 'Title, then details on the next lines (Shift+Enter)'}
    aria-label="Text"
  ></textarea>
  {#if kind !== 'task'}
    <input bind:value={tags} placeholder="tags (optional)" aria-label="Tags" onkeydown={key} />
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
  <div class="row hint muted">
    <span>Tab/←→ kind, Enter to write · Enter saves · Ctrl+Enter saves and opens · Esc closes</span>
    <span class="spacer"></span>
    <button class="primary" onclick={saveAndClose} disabled={busy || !text.trim()}>Save</button>
  </div>
</div>

<style>
  .capture {
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0.75rem;
    background: var(--panel);
  }
  textarea {
    flex: 1;
    resize: none;
    font-size: 1.05rem;
  }
  .kinds button {
    text-transform: capitalize;
    padding: 0.15em 0.7em;
  }
  .kinds button:focus-visible,
  .kinds button:focus {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .kinds button.active {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-fg);
  }
  .hint {
    font-size: 0.8em;
  }
  p {
    margin: 0;
  }
</style>
