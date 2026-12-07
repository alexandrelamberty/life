<script lang="ts">
  // The files attached to an item (section 13, decision 0032): open, save,
  // remove, and attach more (a reference is added at the end of the body).
  import { ItemService, UI, message, type Attachment } from '../lib/api'
  import { humanSize, MAX_ATTACHMENT, toBase64, tooLarge } from '../lib/attach'
  import { app, attempt } from '../lib/state.svelte'

  let { itemId }: { itemId: string } = $props()

  let list: Attachment[] = $state([])
  let busy = $state('')
  let picker: HTMLInputElement | undefined = $state()
  // The phone opens no other program and has no file dialog (decision 0034):
  // it picks files with the web view's chooser and shows no Open or Save.
  let canOpen = $derived(app.settings?.platform?.open_files ?? true)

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
    if (!confirm(`Delete the attachment “${a.filename}”? References to it in the text will show it as missing.`)) return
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
      for (const f of fs) await ItemService.AttachData(itemId, f.name, toBase64(new Uint8Array(await f.arrayBuffer())), true)
      if (fs.length) {
        app.notify(fs.length === 1 ? `Attached ${fs[0].name}` : `Attached ${fs.length} files`)
        app.changed()
      }
    })

  const add = () =>
    run('add', async () => {
      const added = await UI.AttachFiles(itemId, true)
      if (added?.length) {
        app.notify(added.length === 1 ? `Attached ${added[0].filename}` : `Attached ${added.length} files`)
        app.changed()
      }
    })
</script>

<section>
  <div class="head">
    <h3>Attachments</h3>
    <button class="small" onclick={() => (app.mobile ? picker?.click() : add())} disabled={busy === 'add'} title="Attach files and add them to the text">
      {busy === 'add' ? 'Attaching…' : 'Attach…'}
    </button>
  </div>
  {#if app.mobile}<input bind:this={picker} type="file" multiple hidden onchange={(e) => pick(e.currentTarget.files)} />{/if}
  {#if list.length === 0}
    <p class="muted">None</p>
  {:else}
    <ul>
      {#each list as a (a.id)}
        <li>
          {#if canOpen}
            <button class="link name" onclick={() => open(a)} disabled={busy === a.id} title="Open in its default program">
              {a.filename}
            </button>
          {:else}
            <span class="name">{a.filename}</span>
          {/if}
          <span class="muted">
            {humanSize(a.size)}{#if !a.local}<span title="Downloaded from the server when opened"> · not here</span>{/if}
          </span>
          <span class="actions">
            {#if canOpen}<button class="link" onclick={() => save(a)} disabled={busy === a.id}>Save…</button>{/if}
            <button class="link danger" onclick={() => remove(a)} disabled={busy === a.id}>Delete</button>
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
    justify-content: space-between;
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
  }
  li {
    padding: 0.25rem 0;
    display: flex;
    flex-wrap: wrap;
    gap: 0 0.5rem;
    align-items: baseline;
  }
  .name {
    overflow-wrap: anywhere;
    text-align: left;
  }
  .actions {
    margin-left: auto;
    display: flex;
    gap: 0.5rem;
  }
  p {
    margin: 0;
  }
  button.link.danger {
    color: var(--danger);
  }
  button.small {
    font-size: 0.8rem;
    padding: 0.1rem 0.5rem;
  }
</style>
