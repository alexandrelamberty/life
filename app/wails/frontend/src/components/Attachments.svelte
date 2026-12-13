<script lang="ts">
  // The files attached to an item (section 13, decision 0032): open, save,
  // remove, and attach more (a reference is added at the end of the body).
  // While the item is edited, Attach, Insert and dragging a file onto the
  // text put references in the text being edited instead.
  import Download from '@lucide/svelte/icons/download'
  import ListPlus from '@lucide/svelte/icons/list-plus'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Paperclip from '@lucide/svelte/icons/paperclip'
  import TextCursorInput from '@lucide/svelte/icons/text-cursor-input'
  import Trash from '@lucide/svelte/icons/trash'
  import FileIcon from './FileIcon.svelte'
  import IconButton from './IconButton.svelte'
  import { ItemService, UI, message, type Attachment } from '../lib/api'
  import { humanSize, MAX_ATTACHMENT, refMime, toBase64, tooLarge } from '../lib/attach'
  import { app, attempt, confirmDialog } from '../lib/state.svelte'

  let { itemId }: { itemId: string } = $props()

  let list: Attachment[] = $state([])
  let busy = $state('')
  let picker: HTMLInputElement | undefined = $state()
  // The phone opens no other program and has no file dialog (decision 0034):
  // it picks files with the web view's chooser and shows no Open or Save.
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)
  /** The editor of this item, when it is being edited beside this panel. */
  let ed = $derived(app.editor?.id === itemId ? app.editor : null)
  const notEditing = 'Edit the item to insert its files into the text'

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
      if (await UI.SaveAttachment(a.id, a.filename)) app.notify(`Saved ${a.filename}`)
    })

  async function remove(a: Attachment) {
    const ok = await confirmDialog({
      title: `Delete the attachment “${a.filename}”?`,
      message: 'References to it in the text will show it as missing.',
      confirm: 'Delete',
      danger: true,
    })
    if (!ok) return
    await attempt(ItemService.RemoveAttachment(a.id), 'Attachment deleted')
    app.changed()
  }

  /** pick attaches files from the web view's chooser (the phone). */
  const pick = (files: FileList | null) =>
    run('add', async () => {
      const fs = Array.from(files ?? [])
      if (picker) picker.value = ''
      const big = tooLarge(fs)
      if (big.length) throw new Error(`Larger than ${humanSize(MAX_ATTACHMENT)}, not attached: ${big.join(', ')}`)
      const target = ed
      const refs: string[] = []
      for (const f of fs) {
        const a = await ItemService.AttachData(itemId, f.name, toBase64(new Uint8Array(await f.arrayBuffer())), !target)
        if (a) refs.push(a.reference)
      }
      target?.insert(refs)
      if (fs.length) {
        app.notify(fs.length === 1 ? `Attached ${fs[0].name}` : `Attached ${fs.length} files`)
        app.changed()
      }
    })

  const add = () =>
    run('add', async () => {
      // While the item is edited, the references go to the editor's cursor,
      // not to the end of the saved body (which the edit would then merge).
      const target = ed
      const added = await UI.AttachFiles(itemId, !target)
      if (added?.length) {
        target?.insert(added.map((a) => a.reference))
        app.notify(added.length === 1 ? `Attached ${added[0].filename}` : `Attached ${added.length} files`)
        app.changed()
      }
    })
</script>

<section>
  <div class="head">
    <h3>Attachments</h3>
    {#if !app.mobile && list.length > 1}
      <IconButton
        icon={ListPlus}
        size={16}
        label={ed ? 'Insert all: every file into the text at the cursor' : notEditing}
        onclick={() => ed?.insert(list.map((a) => a.reference))}
        disabled={!ed}
      />
    {/if}
    <IconButton
      icon={busy === 'add' ? LoaderCircle : Paperclip}
      size={16}
      label={busy === 'add' ? 'Attaching…' : ed ? 'Attach files and insert them at the cursor' : 'Attach files and add them to the text'}
      onclick={() => (app.mobile ? picker?.click() : add())}
      disabled={busy === 'add'}
      busy={busy === 'add'}
    />
  </div>
  {#if app.mobile}<input bind:this={picker} type="file" multiple hidden onchange={(e) => pick(e.currentTarget.files)} />{/if}
  {#if list.length === 0}
    <p class="muted">None</p>
  {:else}
    <!-- A long list scrolls in place, under its heading, so Links stay in view. -->
    <ul class:long={list.length > 8}>
      {#each list as a (a.id)}
        <li draggable={!!ed} ondragstart={(e) => drag(e, a)} title={ed ? 'Drag onto the text to insert it there' : undefined}>
          <span class="icon"><FileIcon mime={a.mime} name={a.filename} size={15} /></span>
          {#if canOpen}
            <button class="link name" onclick={() => open(a)} disabled={busy === a.id} title="Open in its default program">
              {a.filename}
            </button>
          {:else}
            <span class="name">{a.filename}</span>
          {/if}
          <span class="muted size">
            {humanSize(a.size)}{#if !a.local}<span title="Downloaded from the server when opened"> · not here</span>{/if}
          </span>
          <span class="actions">
            {#if canOpen}<IconButton flat icon={Download} size={15} label="Save a copy…" onclick={() => save(a)} disabled={busy === a.id} />{/if}
            <IconButton flat kind="danger" icon={Trash} size={15} label="Delete" onclick={() => remove(a)} disabled={busy === a.id} />
            {#if !app.mobile}
              <IconButton
                flat
                icon={TextCursorInput}
                size={15}
                label={ed ? 'Insert into the text at the cursor' : notEditing}
                onclick={() => ed?.insert([a.reference])}
                disabled={!ed}
              />
            {/if}
          </span>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .head {
    display: flex;
    align-items: center;
    gap: 0.4rem;
  }
  .head h3 {
    margin-right: auto;
  }
  li[draggable='true'] {
    cursor: grab;
  }
  h3 {
    font-size: 0.8rem;
    text-transform: uppercase;
    color: var(--fg-muted);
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
  p {
    margin: 0;
  }
</style>
