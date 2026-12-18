// The bookmarks library's view options on this device (decision 0119),
// kept by BookmarkService.LibraryOptions in the client's settings: which
// browser roots it shows, and whether they appear as folders. lib/bookmarks
// reads them to lift the roots out of sight; the screen loads them.

/** The browser roots, in the order browsers show them (core/bookmarks.Roots). */
export const roots = ['Toolbar', 'Menu', 'Other', 'Mobile'] as const

export const libraryView = $state({
  /** the roots show as folders; false lifts their subfolders to the top */
  root_folders: false,
  /** the roots left out of the library */
  hidden: ['Mobile'] as string[],
})

/** setLibraryView takes the options the service returned. */
export function setLibraryView(o: { root_folders: boolean; hidden: string[] | null } | null) {
  if (!o) return
  libraryView.root_folders = o.root_folders
  libraryView.hidden = [...(o.hidden ?? [])]
}
