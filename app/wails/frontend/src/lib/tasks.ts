// The Tasks screen (decision 0100): its tabs and their counts, the filters,
// the due chip of a card, the "done this week" fold, the view kept on the
// device. Pure: the screen gives it today's date.

import { ageOf, daysBetween, upcomingDays, type Age } from './today'

/** The tabs, in order. */
export const taskViews = ['open', 'today', 'overdue', 'upcoming', 'nodate', 'done'] as const
export type TaskView = (typeof taskViews)[number]

interface Row {
  done: boolean
  overdue: boolean
  due: { date: string }
  completed?: string
}

/** inView says whether a task is one a tab lists, seen from today (YYYY-MM-DD). */
export function inView(t: Row, view: TaskView, today: string): boolean {
  switch (view) {
    case 'open':
      return !t.done
    case 'today':
      return !t.done && !t.overdue && t.due.date === today
    case 'overdue':
      return !t.done && t.overdue
    case 'upcoming': {
      if (t.done || !t.due.date) return false
      const d = daysBetween(today, t.due.date)
      return d > 0 && d <= upcomingDays
    }
    case 'nodate':
      return !t.done && !t.due.date
    case 'done':
      return t.done
  }
}

/** viewCounts counts the tasks of each tab. */
export function viewCounts(tasks: Row[], today: string): Record<TaskView, number> {
  const out = Object.fromEntries(taskViews.map((v) => [v, 0])) as Record<TaskView, number>
  for (const t of tasks) for (const v of taskViews) if (inView(t, v, today)) out[v]++
  return out
}

/** asView reads a tab from the address: open for anything else. */
export const asView = (s: string | undefined): TaskView => (taskViews as readonly string[]).includes(s ?? '') ? (s as TaskView) : 'open'

/** A card's due chip: late by an age, due today, tomorrow, or in n days. */
export type DueRel = { kind: 'late'; age: Age } | { kind: 'today' } | { kind: 'tomorrow' } | { kind: 'in'; days: number } | { kind: 'none' }

/** dueRel is how a due date stands from today. A task late today (a time
 *  past) is late by 0 days: "late", not an age. */
export function dueRel(t: { done: boolean; overdue: boolean; due: { date: string } }, today: string): DueRel {
  if (!t.due.date) return { kind: 'none' }
  const d = daysBetween(today, t.due.date)
  if (!t.done && t.overdue) return { kind: 'late', age: ageOf(t.due.date, today) ?? { n: 0, unit: 'd' } }
  if (d === 0) return { kind: 'today' }
  if (d === 1) return { kind: 'tomorrow' }
  if (d > 1) return { kind: 'in', days: d }
  return { kind: 'none' } // done, in the past
}

interface Filtered {
  summary: string
  priority: number
  tags?: string[] | null
}

/** A tab's filters: words of the summary, a priority, a tag. */
export interface TaskFilters {
  text: string
  priority: number // 0 any
  tag: string
}

/** matches says whether a task passes the filters: every word in its
 *  summary (case aside), its priority, the tag among its tags. */
export function matches(t: Filtered, f: TaskFilters): boolean {
  if (f.priority && t.priority !== f.priority) return false
  if (f.tag && !(t.tags ?? []).some((x) => x.toLocaleLowerCase() === f.tag.toLocaleLowerCase())) return false
  const s = t.summary.toLocaleLowerCase()
  return f.text
    .toLocaleLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .every((w) => s.includes(w))
}

/** tagsOf lists the tags of the tasks, each once (case aside), by name. */
export function tagsOf(tasks: { tags?: string[] | null }[], locale?: string): string[] {
  const seen = new Map<string, string>()
  for (const t of tasks) for (const x of t.tags ?? []) if (!seen.has(x.toLocaleLowerCase())) seen.set(x.toLocaleLowerCase(), x)
  return [...seen.values()].sort((a, b) => a.localeCompare(b, locale))
}

/** doneSince keeps the done tasks completed at or after since: a column's
 *  "done this week" fold. */
export function doneSince<T extends { done: boolean; completed?: string }>(tasks: T[], since: Date): T[] {
  return tasks.filter((t) => t.done && !!t.completed && new Date(t.completed) >= since)
}

/** firstOverdue is the task Today's overdue chip opens: the one due the
 *  longest ago, the first listed of a day; undefined when none is late. */
export function firstOverdue<T extends { overdue: boolean; due: { date: string } }>(tasks: T[]): T | undefined {
  let first: T | undefined
  for (const t of tasks) if (t.overdue && (!first || t.due.date < first.due.date)) first = t
  return first
}

/** The priorities the drawer offers (iCalendar 1 highest); a task may hold 6–9 from another app. */
export const priorities = [1, 2, 3, 4, 5] as const

/** priorityTone is the colour of a priority: P1 danger, P2 warn, P3 accent, lower muted. */
export function priorityTone(p: number): 'p1' | 'p2' | 'p3' | 'low' | '' {
  if (!p) return ''
  if (p === 1) return 'p1'
  if (p === 2) return 'p2'
  if (p === 3) return 'p3'
  return 'low'
}

/** The board or a plain list, kept on the device. */
export type BoardView = 'board' | 'list'
export const viewKey = 'life.tasks.view'
export const asBoardView = (s: string | null): BoardView => (s === 'list' ? 'list' : 'board')

/** repeatRule names a rule's frequency for the drawer ("" when there is none). */
export function repeatFreq(rrule: string): 'daily' | 'weekly' | 'monthly' | 'yearly' | 'custom' | '' {
  if (!rrule.trim()) return ''
  const parts = Object.fromEntries(
    rrule
      .toUpperCase()
      .split(';')
      .map((p) => p.split('=') as [string, string]),
  )
  const plain = Object.keys(parts).every((k) => k === 'FREQ' || (k === 'INTERVAL' && parts[k] === '1'))
  const f = (parts.FREQ ?? '').toLowerCase()
  return plain && ['daily', 'weekly', 'monthly', 'yearly'].includes(f) ? (f as 'daily') : 'custom'
}
