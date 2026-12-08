<script lang="ts">
  // {{< model <id> color=#e0a040 view=top wireframe height=24rem >}} (or
  // {{< stl … >}}): an STL file in 3D; drag to turn it, click then wheel or
  // pinch to zoom, right-drag or two fingers to pan. Loaded, with three.js,
  // when it first comes into view.
  import { onMount } from 'svelte'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import Caption from './Caption.svelte'
  import IconButton from '../IconButton.svelte'
  import { cssLength, flag, type Embed } from '../../lib/embeds/embed'
  import { whenVisible } from '../../lib/embeds/media'
  import { cameraOf, modelColor, modelSize, triangleCount } from '../../lib/embeds/model'
  import { message } from '../../lib/api'

  let { embed }: { embed: Embed } = $props()
  let box: HTMLElement
  let canvas: HTMLCanvasElement
  let note = $state('')
  let info = $state('')
  let loading = $state(true)
  let reset = $state<(() => void) | null>(null)

  onMount(() => {
    let gone = false
    let dispose = () => {}
    const stop = whenVisible(box, async () => {
      try {
        const [res, scene] = await Promise.all([fetch(embed.src), import('../../lib/embeds/scene')])
        if (!res.ok) throw new Error((await res.text()) || res.statusText)
        const data = await res.arrayBuffer()
        if (gone) return
        const view = scene.showModel(canvas, scene.readSTL(data), {
          color: modelColor(embed.args.color),
          wireframe: flag(embed.args, 'wireframe'),
          camera: cameraOf(embed.args.view),
        })
        if (gone) return view.dispose()
        dispose = view.dispose
        reset = view.reset
        info = modelSize(...view.size) + ' · ' + triangleCount(view.triangles)
      } catch (e) {
        note = 'cannot show it: ' + message(e)
      } finally {
        loading = false
      }
    })
    return () => {
      gone = true
      stop()
      dispose()
    }
  })
</script>

<figure>
  <div class="stage" bind:this={box} style:height={cssLength(embed.args.height) ?? '20rem'} class:failed={!!note}>
    <canvas bind:this={canvas}></canvas>
    {#if loading}<span class="status">Loading…</span>{/if}
    {#if reset}
      <div class="tools"><IconButton icon={RotateCcw} size={15} label="Reset the view" onclick={() => reset?.()} /></div>
    {/if}
  </div>
  <Caption {embed} caption={embed.args.caption} {info} {note} />
</figure>

<style>
  figure {
    margin: 0;
  }
  .stage {
    position: relative;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    overflow: hidden;
    background: radial-gradient(circle at 50% 40%, var(--bg), var(--bg-alt));
  }
  .stage.failed {
    height: 3rem !important;
  }
  canvas {
    display: block;
    width: 100%;
    height: 100%;
    cursor: grab;
  }
  canvas:active {
    cursor: grabbing;
  }
  .status {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    color: var(--fg-muted);
    font-size: 0.85em;
  }
  .tools {
    position: absolute;
    top: 0.4rem;
    right: 0.4rem;
  }
</style>
