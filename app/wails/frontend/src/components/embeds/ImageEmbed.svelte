<script lang="ts">
  import Caption from './Caption.svelte'
  import { cssLength, type Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
  let failed = $state(false)
</script>

<figure>
  <img src={embed.src} alt={embed.args.alt ?? embed.name} style:width={cssLength(embed.args.width)} onerror={() => (failed = true)} />
  <Caption {embed} caption={embed.args.caption} note={failed ? 'cannot show this image here' : ''} />
</figure>

<style>
  figure {
    margin: 0;
  }
  img {
    max-width: 100%;
    display: block;
  }
</style>
