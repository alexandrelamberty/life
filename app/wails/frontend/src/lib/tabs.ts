import { t } from './i18n.svelte'
// The phone's bottom tabs (section 12, "Screens", mobile column).

export type Tab = 'today' | 'items' | 'calendar' | 'tasks' | 'search' | 'more'

// i18n: nav.*
export const tabs: { tab: Tab; label: () => string }[] = (['today', 'items', 'calendar', 'tasks', 'search', 'more'] as const).map((tab) => ({
  tab,
  label: () => t(`nav.${tab}`),
}))

/**
 * tabFor is the tab a route belongs to. Search is a palette over the
 * current screen, not a route; journal, contacts, conflicts and settings are
 * under More. An edit belongs to Items unless it edits an event, task,
 * journal entry or contact (from says where the edit was opened).
 */
export function tabFor(name: string, from = ''): Tab {
  switch (name) {
    case 'today':
    case 'capture':
    case 'shopping': // reached from Today
      return 'today'
    case 'items':
    case 'item':
      return 'items'
    case 'calendar':
    case 'event':
      return 'calendar'
    case 'tasks':
    case 'task':
      return 'tasks'
    case 'edit': {
      const f = from.replace(/^#\/?/, '').split(/[/?]/)[0]
      return f && f !== 'edit' ? tabFor(f) : 'items'
    }
  }
  return 'more'
}
