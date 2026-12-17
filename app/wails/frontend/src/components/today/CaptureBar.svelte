<script lang="ts">
  // Today's quick capture (v0.9 phase C): a memo, a task, an idea or a note
  // from one line. Tab and Shift+Tab switch the type while the line has
  // focus; Enter saves. A task goes to the default task list (or asks).
  import { t, tx, typeName, typesName } from '../../lib/i18n.svelte'
  import Segmented, { type SegOption } from '../ui/Segmented.svelte'
  import { typeIcons } from '../ui/TypeIcon.svelte'
  import { ItemService, TaskService } from '../../lib/api'
  import { href } from '../../lib/route'
  import { attempt, withCollection } from '../../lib/state.svelte'
  import { captureTypes, nextType, type CaptureType } from '../../lib/today'

  // i18n: today.capture.placeholder.*
  let type = $state<CaptureType>('memo')
  let text = $state('')
  let busy = $state(false)
  let input: HTMLInputElement | undefined = $state()

  let options: SegOption[] = $derived(captureTypes.map((id) => ({ id, label: typeName(id), icon: typeIcons[id] })))
  let listHref = $derived(type === 'task' ? href('tasks') : href('items', type))

  function keydown(e: KeyboardEvent) {
    if (e.key !== 'Tab' || e.altKey || e.ctrlKey || e.metaKey) return
    e.preventDefault()
    type = nextType(type, e.shiftKey)
  }

  async function save(e: SubmitEvent) {
    e.preventDefault()
    const title = text.trim()
    if (!title || busy) return
    busy = true
    const kind = type
    const call: Promise<unknown> =
      kind === 'task'
        ? withCollection((list) => TaskService.Save({ id: '', list, summary: title, due: { date: '', time: '' }, priority: 0, body: '' }))
        : ItemService.Create({ type: kind, title, body: '', notebook: '', tags: [] })
    const done = await attempt(call, t('today.captured', { type: typeName(kind) }))
    busy = false
    if (done) text = ''
    input?.focus()
  }
</script>

<form class="capture" onsubmit={save}>
  <Segmented {options} bind:value={type} label={t('today.capture.type')} onchange={() => input?.focus()} />
  <input
    bind:this={input}
    bind:value={text}
    onkeydown={keydown}
    placeholder={tx(`today.capture.placeholder.${type}`)}
    aria-label={t('today.capture.label', { type: typeName(type) })}
    enterkeyhint="done"
  />
  <span class="hint">{t('today.capture.hint')}</span>
  <a class="all" href={listHref}>{t('today.capture.all', { types: typesName(type).toLowerCase() })}</a>
</form>

<style>
  .capture {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    padding: 0.4rem 0.75rem 0.4rem 0.4rem;
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--panel);
  }
  input {
    flex: 1;
    min-width: 0;
    border: none;
    background: transparent;
    font-size: var(--text-lg);
    box-shadow: none;
    outline: none;
  }
  .hint {
    color: var(--fg-faint);
    font-size: var(--text-sm);
    white-space: nowrap;
  }
  .all {
    font-weight: 600;
    white-space: nowrap;
  }
  @media (max-width: 1100px) {
    .hint {
      display: none;
    }
  }
  :global(html.mobile) .capture {
    flex-wrap: wrap;
  }
  :global(html.mobile) .hint,
  :global(html.mobile) .all {
    display: none;
  }
  :global(html.mobile) input {
    flex-basis: 100%;
  }
</style>
