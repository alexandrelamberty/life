// The menu's saved filters (decision 0099): kept in this device's
// preferences, which come with the settings (app.settings.prefs). Every
// change replaces the whole list through SettingsService.SetSavedFilters,
// which answers with the list as kept.

import { SettingsService, message, type SavedFilter } from './api'
import { app } from './state.svelte'

/** savedFilters is the list, in the menu's order. */
export function savedFilters(): SavedFilter[] {
  return app.settings?.prefs.saved_filters ?? []
}

/** setSavedFilters keeps list as the saved filters; false when refused (the
 * reason is shown). */
export async function setSavedFilters(list: SavedFilter[]): Promise<boolean> {
  try {
    const kept = (await SettingsService.SetSavedFilters(list)) ?? []
    if (app.settings) app.settings.prefs.saved_filters = kept
    return true
  } catch (e) {
    app.notify(message(e), true)
    return false
  }
}

/** saveFilter adds a filter at the end of the list. */
export function saveFilter(name: string, type: string, query: string): Promise<boolean> {
  return setSavedFilters([...savedFilters(), { id: '', name, type, query }])
}
