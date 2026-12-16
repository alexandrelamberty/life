<script lang="ts">
  // {{< image <id> width=60% alt="…" >}}: the picture, with its dimensions
  // in the header. ![…](attachment:…) images stay plain pictures in the text.
  import { t } from '../../lib/i18n.svelte'
  import EmbedFrame from './EmbedFrame.svelte'
  import { cssLength, type Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
  let failed = $state(false)
  let info = $state('')

  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement
    info = `${img.naturalWidth} × ${img.naturalHeight}`
  }
</script>

<EmbedFrame {embed} {info} note={failed ? t('embed.image_failed') : ''} flush>
  <div class="pic">
    <img src={embed.src} alt={embed.args.alt ?? embed.name} style:width={cssLength(embed.args.width)} onload={loaded} onerror={() => (failed = true)} />
  </div>
</EmbedFrame>

<style>
  .pic {
    display: flex;
    justify-content: center;
    background: var(--bg-alt);
  }
  img {
    max-width: 100%;
    display: block;
  }
</style>
