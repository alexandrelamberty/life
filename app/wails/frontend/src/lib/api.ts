// The services, as the generated bindings expose them, and small helpers.

export {
  AppsService,
  BackupService,
  BookmarkService,
  CalendarService,
  CollectionService,
  ConflictService,
  ContactService,
  DeviceService,
  FeedService,
  FileService,
  ImportService,
  ItemService,
  JournalService,
  LogService,
  NotifyService,
  RunService,
  SearchService,
  ServerService,
  SettingsService,
  ShareService,
  SiteService,
  SpellService,
  SyncService,
  TaskService,
} from '../../bindings/life/app/services'
export * as UI from '../../bindings/lifedesktop/shell'
export type { Insets } from '../../bindings/lifedesktop/models'
export type * from '../../bindings/life/app/services/models'
export type { Draft, Pending } from '../../bindings/life/core/editflow/models'
export type { Report as BookmarkReport } from '../../bindings/life/core/bookmarks/models'
export type { Candidate as FeedCandidate, Report as FeedReport, Subscription as FeedSubscription } from '../../bindings/life/core/feeds/models'
export type { HostState, Target as SyncedBrowser } from '../../bindings/life/core/browsersync/models'
export type { Conflict, PinnedFolder, RestoreResult } from '../../bindings/life/core/client/models'
export type {
  BackupInfo,
  BackupSettings,
  Device,
  RestoreStatus,
} from '../../bindings/life/core/syncapi/models'
export type { Share } from '../../bindings/life/core/shares/models'
export type { Book } from '../../bindings/life/core/sheet/models'
export type { Document as OfficeDocument } from '../../bindings/life/core/office/models'
export type { Report as ImportReport, Note as ImportNote } from '../../bindings/life/core/mdimport/models'
export type { ItemType } from '../../bindings/life/core/model/models'

import { Events } from '@wailsio/runtime'

/** Events the backend emits (app/services). */
export const events = {
  syncStarted: 'sync:started',
  syncFinished: 'sync:finished',
  syncConflict: 'sync:conflict',
  dataChanged: 'data:changed',
  navigate: 'ui:navigate',
  runOutput: 'run:output',
  runDone: 'run:done',
  importProgress: 'import:progress',
  siteServer: 'site:server',
  /** LinkChecks: bookmark link checks started, moved on or ended (decision 0119) */
  linkChecks: 'bookmarks:checks',
  /** files dropped from the file manager on the editor (desktop): { paths, x, y, target } */
  filesDropped: 'files:dropped',
} as const

/** on subscribes to a backend event; it returns the unsubscribe function. */
export function on(name: string, fn: (data: any) => void): () => void {
  return Events.On(name, (e: { data: any }) => fn(e.data))
}

/** message is the text of an error from a service call. */
export function message(e: unknown): string {
  if (e instanceof Error) return e.message
  if (typeof e === 'string') return e
  if (e && typeof e === 'object' && 'message' in e) return String((e as { message: unknown }).message)
  return String(e)
}
