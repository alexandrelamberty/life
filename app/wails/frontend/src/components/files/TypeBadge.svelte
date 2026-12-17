<script lang="ts">
  // A file's type as a coloured badge (Files, decision 0105): PDF, JPG,
  // DOC… on a tint of its family's palette colour; a folder's icon for a
  // folder, a file's for a name without an extension.
  import FileIcon from '@lucide/svelte/icons/file'
  import Folder from '@lucide/svelte/icons/folder'
  import { badgeText, family, familyColor } from '../../lib/files'

  let { name, mime = '', dir = false, size = 'md' }: { name: string; mime?: string; dir?: boolean; size?: 'md' | 'lg' } = $props()
  let fam = $derived(family({ name, mime, dir }))
  let text = $derived(dir ? '' : badgeText(name))
</script>

{#if dir}
  <span class="folder {size}" aria-hidden="true"><Folder size={size === 'lg' ? 24 : 18} /></span>
{:else if text}
  <span class="badge {size}" style:--bc={familyColor(fam)} aria-hidden="true">{text}</span>
{:else}
  <span class="folder {size}" aria-hidden="true"><FileIcon size={size === 'lg' ? 24 : 18} /></span>
{/if}

<style>
  .badge {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 2.1rem;
    height: 1.5rem;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--bc) 14%, transparent);
    color: var(--bc);
    font-size: 0.62rem;
    font-weight: 700;
    letter-spacing: 0.02em;
  }
  .badge.lg {
    width: 2.6rem;
    height: 2.6rem;
    font-size: 0.72rem;
    border-radius: var(--radius);
  }
  .folder {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 2.1rem;
    color: var(--warn);
  }
  .folder.lg {
    width: 2.6rem;
    height: 2.6rem;
  }
</style>
