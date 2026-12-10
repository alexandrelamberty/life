<script lang="ts">
  // The command palette window (decision 0048): `life-desktop --palette` or
  // the tray's Search…, without the main window. A command runs, then the
  // window closes; it also closes when it loses the focus (Go).
  import Palette from '../components/Palette.svelte'
  import { UI } from '../lib/api'
</script>

<div class="quick">
  <Palette quick onclose={() => UI.CloseQuick('palette')} />
</div>

<style>
  .quick {
    height: 100%;
    display: flex;
    flex-direction: column;
    background: var(--panel);
  }
</style>
