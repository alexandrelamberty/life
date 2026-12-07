<script lang="ts">
  // {{< video <id> width=60% start=10 loop muted poster=<image id> >}}
  import MediaPlayer from './MediaPlayer.svelte'
  import type { Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
</script>

<MediaPlayer {embed} video />
