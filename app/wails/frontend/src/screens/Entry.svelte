<script lang="ts">
  // A journal entry by ID (from a wikilink or search): shown on its day.
  import { JournalService, message } from '../lib/api'
  import { href } from '../lib/route'

  let { id }: { id: string } = $props()
  let error = $state('')

  $effect(() => {
    JournalService.Get(id)
      .then((j) => j && location.replace(href('journal', j.date)))
      .catch((e) => (error = message(e)))
  })
</script>

<div class="screen">{#if error}<p class="error">{error}</p>{/if}</div>
