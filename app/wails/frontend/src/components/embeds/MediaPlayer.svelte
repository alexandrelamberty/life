<script lang="ts">
  // The player of the audio and video viewers: the file as a blob: URL
  // (lib/embeds/media.ts), fetched when the player comes into view.
  import { t } from '../../lib/i18n.svelte'
  import { onMount } from 'svelte'
  import EmbedFrame from './EmbedFrame.svelte'
  import { attachmentSrc, cssLength, flag, seconds, type Embed } from '../../lib/embeds/embed'
  import { blobURL, duration, mediaProblem, stallAfter, stalled, whenVisible } from '../../lib/embeds/media'
  import { message } from '../../lib/api'

  let { embed, video = false }: { embed: Embed; video?: boolean } = $props()
  let box: HTMLElement
  let src = $state('')
  let note = $state('')
  let info = $state('')
  let start = $derived(seconds(embed.args.start))
  let poster = $derived(video && /^[0-9A-Z]{26}$/.test(embed.args.poster ?? '') ? attachmentSrc(embed.args.poster) : undefined)

  let timer: ReturnType<typeof setTimeout> | undefined

  onMount(() => {
    let url = ''
    let gone = false
    const stop = whenVisible(box, () => {
      blobURL(embed.src)
        .then((u) => {
          if (gone) return URL.revokeObjectURL(u)
          url = u
          src = u
          timer = setTimeout(() => (note ||= stalled()), stallAfter)
        })
        .catch((e) => (note = t('embed.cannot_load', { error: message(e) })))
    })
    return () => {
      gone = true
      stop()
      clearTimeout(timer)
      if (url) URL.revokeObjectURL(url)
    }
  })

  function ready(e: Event) {
    clearTimeout(timer)
    if (note === stalled()) note = ''
    const m = e.currentTarget as HTMLMediaElement
    info = duration(m.duration)
    if (start && m.currentTime < start) m.currentTime = start
  }

  function failed(e: Event) {
    clearTimeout(timer)
    if (src) note = mediaProblem((e.currentTarget as HTMLMediaElement).error?.code)
  }
</script>

<EmbedFrame {embed} {info} {note} flush={video}>
  <div bind:this={box}>
  {#if video}
    <!-- svelte-ignore a11y_media_has_caption -->
    <video
      controls
      preload="metadata"
      src={src || undefined}
      {poster}
      loop={flag(embed.args, 'loop')}
      muted={flag(embed.args, 'muted')}
      style:width={cssLength(embed.args.width)}
      onloadedmetadata={ready}
      onerror={failed}
    ></video>
  {:else}
    <audio controls preload="metadata" src={src || undefined} loop={flag(embed.args, 'loop')} onloadedmetadata={ready} onerror={failed}></audio>
  {/if}
  </div>
</EmbedFrame>

<style>
  audio {
    width: 100%;
    display: block;
  }
  video {
    width: 100%;
    max-width: 100%;
    display: block;
    margin: 0 auto;
    background: #000;
  }
</style>
