<script lang="ts">
  // {{< audio <id> start=1:30 loop >}}
  import MediaPlayer from './MediaPlayer.svelte'
  import type { Embed } from '../../lib/embeds/embed'

  let { embed }: { embed: Embed } = $props()
</script>

<MediaPlayer {embed} />
