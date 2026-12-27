<script lang="ts">
  // The files attached to an item (section 13, decision 0032): open, save,
  // remove, and attach more (a reference is added at the end of the body).
  // While the item is edited, Attach, Insert and dragging a file onto the
  // text put references in the text being edited instead.
  import { t } from '../lib/i18n.svelte'
  import Download from '@lucide/svelte/icons/download'
  import ListPlus from '@lucide/svelte/icons/list-plus'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import TextCursorInput from '@lucide/svelte/icons/text-cursor-input'
  import Trash from '@lucide/svelte/icons/trash'
  import FileIcon from './FileIcon.svelte'
  import Section from './ui/Section.svelte'
  import IconButton from './IconButton.svelte'
  import { ItemService, UI, events, message, on, type Attachment } from '../lib/api'
  import { humanSize, MAX_ATTACHMENT, refMime, fileBase64, tooLarge } from '../lib/attach'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'

  let { itemId }: { itemId: string } = $props()

  let list: Attachment[] = $state([])
  let busy = $state('')
  let picker: HTMLInputElement | undefined = $state()
  let zone: HTMLElement | undefined = $state()
  // The phone opens no other program and has no file dialog (decision 0034):
  // it picks files with the web view's chooser and shows no Open or Save.
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  /** The editor of this item, when it is being edited beside this panel. */
  let ed = $derived(app.editor?.id === itemId ? app.editor : null)
  const notEditing = $derived(t('attachments.not_editing'))

  function drag(e: DragEvent, a: Attachment) {
    if (!e.dataTransfer) return
    e.dataTransfer.setData(refMime, a.reference)
    e.dataTransfer.setData('text/plain', a.reference)
    e.dataTransfer.effectAllowed = 'copy'
  }

  $effect(() => {
    void app.version
    const want = itemId
    ItemService.Attachments(want)
      .then((v) => want === itemId && (list = v ?? []))
      .catch((e) => app.notify(message(e), true))
  })

  async function run(id: string, p: () => Promise<unknown>) {
    busy = id
    try {
      await p()
    } catch (e) {
      app.notify(message(e), true)
    } finally {
      busy = ''
    }
  }

  const open = (a: Attachment) => run(a.id, () => ItemService.OpenAttachment(a.id))

  const save = (a: Attachment) =>
    run(a.id, async () => {
      if (await UI.SaveAttachment(a.id, a.filename)) app.notify(t('attachments.saved', { name: a.filename }))
    })

  async function remove(a: Attachment) {
    const ok = await confirmDialog({
      title: t('attachments.delete.title', { name: a.filename }),
      message: t('attachments.delete.message'),
      confirm: t('common.delete'),
      danger: true,
    })
    if (!ok) return
    const target = ed
    // The saved text loses its references with the file; the text being edited, here.
    if ((await attempt(ItemService.RemoveAttachment(a.id), t('attachments.deleted'))) !== undefined)
      await target?.unref(a.id).catch((e) => app.notify(message(e), true))
    app.changed()
  }

  /** pick attaches files from the web view's chooser (the phone). */
  const pick = (files: FileList | null) =>
    run('add', async () => {
      const fs = Array.from(files ?? [])
      if (picker) picker.value = ''
      const big = tooLarge(fs)
      if (big.length) throw new Error(t('edit.attach.too_big', { size: humanSize(MAX_ATTACHMENT), files: big.join(', ') }))
      const target = ed
      const refs: string[] = []
      for (const f of fs) {
        const a = await ItemService.AttachData(itemId, f.name, await fileBase64(f), !target)
        if (a) refs.push(a.reference)
      }
      target?.insert(refs)
      if (fs.length) {
        app.notify(t('attachments.attached', { n: fs.length, name: fs[0].name }))
        app.changed()
      }
    })

  /** browse attaches files picked in a dialog: the system's, or the web view's chooser on the phone. */
  const browse = () => (app.mobile ? picker?.click() : add())

  // Files dropped from the file manager on the panel (desktop) arrive from
  // the backend as paths: attached, and referenced at the editor's cursor
  // while the item is edited, else at the end of the text.
  $effect(() => {
    if (app.mobile) return
    return on(events.filesDropped, (d: { paths: string[]; target?: string }) => {
      if (d.target !== 'attachments' || !d.paths?.length || !zone?.isConnected) return
      const target = ed
      run('add', async () => {
        const refs: string[] = []
        for (const p of d.paths) {
          const a = await ItemService.Attach(itemId, p, !target)
          if (a) refs.push(a.reference)
        }
        target?.insert(refs)
        if (refs.length) {
          app.notify(t('attachments.attached', { n: refs.length, name: d.paths[0].split(/[\\/]/).pop() ?? '' }))
          app.changed()
        }
      })
    })
  })

  const add = () =>
    run('add', async () => {
      // While the item is edited, the references go to the editor's cursor,
      // not to the end of the saved body (which the edit would then merge).
      const target = ed
      const added = await UI.AttachFiles(itemId, !target)
      if (added?.length) {
        target?.insert(added.map((a) => a.reference))
        app.notify(t('attachments.attached', { n: added.length, name: added[0]?.filename ?? '' }))
        app.changed()
      }
    })
</script>

<Section title={t('attachments.title')} count={list.length}>
  {#snippet actions()}
    {#if !app.mobile && list.length > 1}
      <IconButton
        flat
        icon={ListPlus}
        size={15}
        label={ed ? t('attachments.insert_all') : notEditing}
        onclick={() => ed?.insert(list.map((a) => a.reference))}
        disabled={!ed}
      />
    {/if}
    <IconButton
      flat
      icon={busy === 'add' ? LoaderCircle : Paperclip}
      size={15}
      label={busy === 'add' ? t('edit.attaching') : ed ? t('attachments.attach_insert') : t('attachments.attach_add')}
      onclick={browse}
      disabled={busy === 'add'}
      busy={busy === 'add'}
    />
  {/snippet}
  {#if app.mobile}<input bind:this={picker} type="file" multiple hidden onchange={(e) => pick(e.currentTarget.files)} />{/if}
  <div class="files" bind:this={zone} data-file-drop-target={app.mobile ? undefined : 'attachments'}>
    {#if list.length === 0}
      <!-- Files dropped from the file manager on the panel are attached (desktop). -->
      <div class="drop">
        {#if app.mobile}
          <button class="link" onclick={browse}>{t('attachments.browse')}</button>
        {:else}
          {t('attachments.drop')} <button class="link" onclick={browse}>{t('attachments.browse')}</button>
        {/if}
      </div>
    {:else}
      <!-- A long list scrolls in place, under its heading, so Links stay in view. -->
      <ul class:long={list.length > 8}>
        {#each list as a (a.id)}
          <li draggable={!!ed} ondragstart={(e) => drag(e, a)} title={ed ? t('attachments.drag') : undefined}>
            <span class="icon"><FileIcon mime={a.mime} name={a.filename} size={15} /></span>
            {#if canOpen}
              <button class="link name" onclick={() => open(a)} disabled={busy === a.id} title={t('attachments.open')}>
                {a.filename}
              </button>
            {:else}
              <span class="name">{a.filename}</span>
            {/if}
            <span class="muted size">
              {humanSize(a.size)}{#if !a.local}<span title={t('attachments.remote')}>{t('attachments.not_here')}</span>{/if}
            </span>
            <span class="actions">
              {#if canOpen}<IconButton flat icon={Download} size={15} label={t('attachments.save_copy')} onclick={() => save(a)} disabled={busy === a.id} />{/if}
              <IconButton flat kind="danger" icon={Trash} size={15} label={t('common.delete')} onclick={() => remove(a)} disabled={busy === a.id} />
              {#if !app.mobile}
                <IconButton
                  flat
                  icon={TextCursorInput}
                  size={15}
                  label={ed ? t('attachments.insert') : notEditing}
                  onclick={() => ed?.insert([a.reference])}
                  disabled={!ed}
                />
              {/if}
            </span>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</Section>

<style>
  li[draggable='true'] {
    cursor: grab;
  }
  .drop {
    padding: 1rem 0.75rem;
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius);
    color: var(--fg-muted);
    font-size: var(--text-sm);
    text-align: center;
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
    max-height: 14rem;
    overflow-y: auto;
    overscroll-behavior: contain;
  }
  ul.long {
    border-block: 1px solid var(--border);
    padding-inline-end: 0.25rem;
  }
  /* The same two lines for every file: icon and name, then size and actions. */
  li {
    padding: 0.25rem 0;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas:
      'icon name name'
      '. size actions';
    gap: 0 0.5rem;
    align-items: center;
  }
  .icon {
    grid-area: icon;
    display: flex;
    align-self: start;
    padding-top: 0.15rem;
  }
  .name {
    grid-area: name;
    min-width: 0;
    overflow-wrap: anywhere;
    text-align: left;
  }
  .size {
    grid-area: size;
    font-size: 0.85em;
  }
  .actions {
    grid-area: actions;
    display: flex;
    gap: 0.15rem;
  }
</style>
