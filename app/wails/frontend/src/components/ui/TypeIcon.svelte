<script lang="ts" module>
  import BookOpen from '@lucide/svelte/icons/book-open'
  import Bookmark from '@lucide/svelte/icons/bookmark'
  import Rss from '@lucide/svelte/icons/rss'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import Contact from '@lucide/svelte/icons/contact'
  import File from '@lucide/svelte/icons/file'
  import BriefcaseBusiness from '@lucide/svelte/icons/briefcase-business'
  import FileText from '@lucide/svelte/icons/file-text'
  import Images from '@lucide/svelte/icons/images'
  import FolderKanban from '@lucide/svelte/icons/folder-kanban'
  import Lightbulb from '@lucide/svelte/icons/lightbulb'
  import Megaphone from '@lucide/svelte/icons/megaphone'
  import Newspaper from '@lucide/svelte/icons/newspaper'
  import PanelsTopLeft from '@lucide/svelte/icons/panels-top-left'
  import Presentation from '@lucide/svelte/icons/presentation'
  import SquareCheck from '@lucide/svelte/icons/square-check'
  import StickyNote from '@lucide/svelte/icons/sticky-note'

  /** The icon of each item type and DAV kind; the sidebar uses the same ones. */
  export const typeIcons: Record<string, typeof File> = {
    memo: StickyNote,
    note: FileText,
    project: FolderKanban,
    idea: Lightbulb,
    article: Newspaper,
    page: PanelsTopLeft,
    news: Megaphone,
    work: BriefcaseBusiness,
    gallery: Images,
    bookmark: Bookmark,
    feed: Rss,
    board: Presentation,
    task: SquareCheck,
    event: CalendarDays,
    journal: BookOpen,
    contact: Contact,
  }
</script>

<script lang="ts">
  // An item type's icon in its colour (decision 0098, lib/colors.ts);
  // boxed: on a tinted square, as in Today's Pinned list.
  import { typeName } from '../../lib/i18n.svelte'
  import { typeColor } from '../../lib/colors'

  let { type, size = 16, boxed = false, label = false }: { type: string; size?: number; boxed?: boolean; label?: boolean } = $props()
  let Icon = $derived(typeIcons[type] ?? File)
</script>

<span class="type-icon" class:boxed style:--tc={typeColor(type)} role={label ? 'img' : undefined} aria-label={label ? typeName(type) : undefined} aria-hidden={label ? undefined : 'true'}>
  <Icon {size} />
</span>

<style>
  .type-icon {
    display: inline-flex;
    flex: none;
    align-items: center;
    justify-content: center;
    color: var(--tc);
  }
  .type-icon :global(svg) {
    display: block;
  }
  .boxed {
    padding: 0.3rem;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--tc) 12%, transparent);
  }
</style>
