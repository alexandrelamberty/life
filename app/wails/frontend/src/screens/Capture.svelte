<script lang="ts">
  // The quick-capture window (decision 0030): opened by `life-desktop
  // --capture` (bound to a desktop shortcut) or the tray. Enter saves and
  // closes; Escape closes.
  import { onMount } from 'svelte'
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
  $effect(() => {
    kind = start
    input?.focus()
  })
  let text = $state('')
  let tags = $state('')
  let error = $state('')
  let busy = $state(false)
  let input: HTMLTextAreaElement

  // Shown again (life:shown, quick_desktop.go): an empty form on its kind.
  onMount(() => {
    input.focus()
    return onShown(() => (reset(), input?.focus()))
  })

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
      UI.CloseCapture()
    }
  }

  async function saveAndOpen() {
    const r = await save()
    if (!r) return
    reset()
    await UI.OpenMain(routeFor(r.kind, r.id) ?? href('today'))
    UI.CloseCapture()
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      reset()
      UI.CloseCapture()
    } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      saveAndOpen()
    } else if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      saveAndClose()
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && !app.chooser && key(e)} />

<div class="capture">
  <div class="row kinds" role="radiogroup" aria-label="Kind">
    {#each kinds as k (k)}
      <button class:active={kind === k} role="radio" aria-checked={kind === k} onclick={() => ((kind = k), input.focus())}>{k}</button>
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
    <span>Enter saves · Ctrl+Enter saves and opens · Esc closes</span>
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
