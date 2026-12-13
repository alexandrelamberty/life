// The viewers of attachment shortcodes, by kind (decision 0037). Each is
// loaded the first time a body shows one. A new kind of media (3D models,
// diagrams…) is a component taking { embed: Embed } here and its name in
// core/render's Kinds; nothing else changes.

import type { Component } from 'svelte'
import type { Embed } from './embed'

type Viewer = () => Promise<{ default: Component<{ embed: Embed }> }>

export const viewers: Record<string, Viewer> = {
  image: () => import('../../components/embeds/ImageEmbed.svelte'),
  audio: () => import('../../components/embeds/AudioEmbed.svelte'),
  video: () => import('../../components/embeds/VideoEmbed.svelte'),
  text: () => import('../../components/embeds/TextEmbed.svelte'),
  sheet: () => import('../../components/embeds/SheetEmbed.svelte'),
  pdf: () => import('../../components/embeds/PdfEmbed.svelte'),
  model: () => import('../../components/embeds/ModelEmbed.svelte'),
  doc: () => import('../../components/embeds/DocEmbed.svelte'),
  render: () => import('../../components/embeds/RenderEmbed.svelte'),
}
