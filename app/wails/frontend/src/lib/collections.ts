// Collections and their defaults (decision 0033): helpers for the
// Collections page and the "which calendar?" chooser.

import type { Collection, Holding } from './api'

/** What a default collection is for, as the services name it. */
export const purposes = ['notebook', 'event', 'task', 'journal', 'contact'] as const
export type Purpose = (typeof purposes)[number]

/** What a calendar can hold. */
export const calendarPurposes = ['event', 'task', 'journal'] as const

const plural: Record<string, string> = {
  notebook: 'items',
  event: 'events',
  task: 'tasks',
  journal: 'journal entries',
  contact: 'contacts',
}

/** purposeLabel names what a purpose is about: "tasks", "journal entries"… */
export function purposeLabel(p: string): string {
  return plural[p] ?? p
}

/** kindOf is the kind of collection that serves a purpose. */
export function kindOf(p: string): string {
  if (p === 'notebook') return 'notebook'
  if (p === 'contact') return 'addressbook'
  return 'calendar'
}

const kindNames: Record<string, string> = { notebook: 'notebook', calendar: 'calendar', addressbook: 'address book' }

/** kindLabel names a collection kind for people. */
export function kindLabel(kind: string): string {
  return kindNames[kind] ?? kind
}

/** ChooseCollection is the cause of a "choose a collection" error. */
export interface ChooseCollection {
  code: 'choose_collection'
  purpose: string
  message: string
  candidates: Collection[]
}

/** chooseOf returns the request to choose a collection carried by a service error, or null. */
export function chooseOf(e: unknown): ChooseCollection | null {
  const cause = (e as { cause?: unknown } | null)?.cause
  if (cause && typeof cause === 'object' && (cause as { code?: unknown }).code === 'choose_collection') {
    const c = cause as ChooseCollection
    return { ...c, candidates: c.candidates ?? [] }
  }
  return null
}

/**
 * holdingText describes what a calendar holds: "3 events, 1 task", with
 * kinds it no longer takes marked.
 */
export function holdingText(h: Holding[]): string {
  const parts = h.map((x) => {
    const n = x.count === 1 ? purposeLabel(x.purpose).replace(/s$/, '').replace(/ie$/, 'y') : purposeLabel(x.purpose)
    return `${x.count} ${n}${x.takes ? '' : ' (no new ones)'}`
  })
  return parts.join(', ')
}

/**
 * lockedHolds lists the kinds a calendar cannot stop taking: those it holds
 * live objects of.
 */
export function lockedHolds(h: Holding[]): string[] {
  return h.filter((x) => x.takes && x.count > 0).map((x) => x.purpose)
}
