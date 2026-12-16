<script lang="ts">
  // The Run bar and output of a code block marked "<language> run"
  // (decision 0039). The block runs in Go (RunService), from the item's saved
  // text: the panel sends only the item and the block's number. The output
  // shows here as it comes and is not saved.
  import { t } from '../lib/i18n.svelte'
  import { onDestroy } from 'svelte'
  import Copy from '@lucide/svelte/icons/copy'
  import LoaderCircle from '@lucide/svelte/icons/loader-circle'
  import Play from '@lucide/svelte/icons/play'
  import Square from '@lucide/svelte/icons/square'
  import X from '@lucide/svelte/icons/x'
  import IconButton from './IconButton.svelte'
  import { RunService, events, message, on, type RunDone, type RunOutput } from '../lib/api'
  import { appendChunk, runFailed, runSummary, type Chunk, type Stream } from '../lib/run'
  import { app } from '../lib/state.svelte'

  /** item: the saved item the block is in; "" in the editor's preview. */
  let { item, block, lang }: { item: string; block: number; lang: string } = $props()

  let id = $state('')
  let chunks: Chunk[] = $state([])
  let done: RunDone | null = $state(null)
  let failure = $state('')
  let running = $derived(id !== '' && done === null && failure === '')
  let enabled = $derived(app.settings?.run_enabled ?? false)
  let why = $derived(!item ? t('run.save_first') : !enabled ? t('run.off') : '')
  let output: HTMLElement | undefined = $state()
  // The output follows its end while it grows, unless it was scrolled up.
  let follow = true

  $effect.pre(() => {
    void chunks
    if (output) follow = output.scrollHeight - output.scrollTop - output.clientHeight < 8
  })
  $effect(() => {
    void chunks
    if (output && follow) output.scrollTop = output.scrollHeight
  })

  const offs = [
    on(events.runOutput, (o: RunOutput) => {
      if (o.id === id) chunks = appendChunk(chunks, o.stream as Stream, o.text)
    }),
    on(events.runDone, (d: RunDone) => {
      if (d.id === id) done = d
    }),
  ]
  onDestroy(() => offs.forEach((off) => off()))

  async function start() {
    chunks = []
    done = null
    failure = ''
    id = ''
    try {
      id = await RunService.Start(item, block)
    } catch (e) {
      failure = message(e)
    }
  }

  const stop = () => RunService.Stop(id).catch((e) => (failure = message(e)))

  async function copy() {
    await navigator.clipboard.writeText(chunks.map((c) => c.text).join(''))
    app.notify(t('run.copied'))
  }

  function clear() {
    chunks = []
    done = null
    failure = ''
    id = ''
  }
</script>

<div class="bar">
  {#if running}
    <IconButton icon={Square} size={14} label={t('run.stop')} kind="danger" onclick={stop} />
    <span class="status"><LoaderCircle size={14} class="spin" /> {t('run.running')}</span>
  {:else}
    <IconButton icon={Play} size={14} label={why || t('run.run', { lang })} kind="primary" onclick={start} disabled={!!why} />
    <span class="status" class:bad={!!failure || (done && runFailed(done))}>
      {#if failure}{failure}{:else if done}{runSummary(done)}{:else}{lang}{/if}
    </span>
  {/if}
  {#if chunks.length || done || failure}
    <span class="tools">
      {#if chunks.length}<IconButton flat icon={Copy} size={14} label={t('run.copy')} onclick={copy} />{/if}
      {#if !running}<IconButton flat icon={X} size={14} label={t('run.clear')} onclick={clear} />{/if}
    </span>
  {/if}
</div>
{#if chunks.length}
  <pre class="output" bind:this={output}>{#each chunks as c, i (i)}<span class={c.stream}>{c.text}</span>{/each}</pre>
{/if}

<style>
  .bar {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.3rem 0.4rem;
    border-top: 1px solid var(--border);
    background: var(--bg-alt);
    font-size: 0.82em;
  }
  .status {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    min-width: 0;
    color: var(--fg-muted);
  }
  .status.bad {
    color: var(--danger);
  }
  .status :global(.spin) {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  .tools {
    margin-left: auto;
    display: flex;
    gap: 0.15rem;
  }
  .output {
    margin: 0;
    max-height: 24rem;
    overflow: auto;
    padding: 0.5rem 0.75rem;
    border-top: 1px solid var(--border);
    border-radius: 0;
    background: var(--panel);
    font-size: 0.85em;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .stderr {
    color: var(--danger);
  }
</style>
