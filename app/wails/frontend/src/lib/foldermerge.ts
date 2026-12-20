// The question before a dropped folder or category merges into one of the same
// name (decision 0130).
import { t } from './i18n.svelte'
import { confirmDialog } from './state.svelte'

/** mayMove asks before a drop merges a folder into one of the same name; paths are those that exist. */
export async function mayMove(path: string, to: string, paths: string[], shown: (p: string) => string = (p) => p): Promise<boolean> {
  if (!paths.some((p) => p.toLowerCase() === to.toLowerCase())) return true
  return confirmDialog({
    title: t('categories.exists', { path: shown(to) }),
    message: t('categories.drop_merge', { from: shown(path), to: shown(to) }),
    confirm: t('categories.merge.action'),
  })
}
