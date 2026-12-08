<script lang="ts">
  // The icon of a file, by its kind (lib/embeds/filekind.ts), tinted so the
  // kinds tell apart at a glance: in the text, in the embed frames and in
  // the Attachments panel.
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FileBox from '@lucide/svelte/icons/file-box'
  import FileCode from '@lucide/svelte/icons/file-code'
  import FileImage from '@lucide/svelte/icons/file-image'
  import FileMusic from '@lucide/svelte/icons/file-music'
  import FilePen from '@lucide/svelte/icons/file-pen'
  import FileSpreadsheet from '@lucide/svelte/icons/file-spreadsheet'
  import FileText from '@lucide/svelte/icons/file-text'
  import FileType from '@lucide/svelte/icons/file-type'
  import FileVideo from '@lucide/svelte/icons/file-video-camera'
  import File from '@lucide/svelte/icons/file'
  import { fileKind, type FileKind } from '../lib/embeds/filekind'

  let { mime = '', name = '', size = 16 }: { mime?: string; name?: string; size?: number } = $props()

  const icons: Record<FileKind, typeof File> = {
    image: FileImage,
    audio: FileMusic,
    video: FileVideo,
    pdf: FileText,
    sheet: FileSpreadsheet,
    code: FileCode,
    text: FileType,
    model: FileBox,
    archive: FileArchive,
    document: FilePen,
    file: File,
  }
  let kind = $derived(fileKind(mime, name))
  let Icon = $derived(icons[kind])
</script>

<span class="file-icon {kind}" aria-hidden="true"><Icon {size} /></span>

<style>
  .file-icon {
    display: inline-flex;
    flex: none;
    color: var(--fg-muted);
  }
  .file-icon :global(svg) {
    display: block;
  }
  .image {
    color: #3a9a6b;
  }
  .audio {
    color: #8a5cc2;
  }
  .video {
    color: #c2457f;
  }
  .pdf {
    color: #c94a4a;
  }
  .sheet {
    color: #2f8a4f;
  }
  .code {
    color: #3b78c4;
  }
  .model {
    color: #d0872e;
  }
  .archive {
    color: #a07a3c;
  }
  .document {
    color: #3b6fc4;
  }
</style>
