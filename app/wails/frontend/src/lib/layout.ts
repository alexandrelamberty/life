// Placing timed events in a day column (day and week views).

export interface Timed {
  id: string
  start: string // RFC 3339
  end: string
}

export interface Placed<T extends Timed> {
  event: T
  top: number // fraction of the day, 0–1
  height: number
  column: number
  columns: number // columns in its group of overlapping events
  startsBefore: boolean // began on an earlier day
  endsAfter: boolean // goes on after this day
}

/** Minimum height, as a fraction of the day, so short events stay clickable (15 min). */
export const minHeight = 15 / (24 * 60)

/**
 * layoutDay places the events overlapping the local day `day` (midnight).
 * Positions are fractions of that day's real length, so a 23- or 25-hour
 * DST day is laid out by real time. Overlapping events share the width:
 * each group of events that overlap one another is split into columns,
 * first come first placed, using the first free column.
 */
export function layoutDay<T extends Timed>(day: Date, events: T[]): Placed<T>[] {
  const dayStart = new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime()
  const dayEnd = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime()
  const len = dayEnd - dayStart
  const items = events
    .map((event) => {
      const s = Date.parse(event.start)
      const e = Math.max(Date.parse(event.end), s)
      return { event, s, e }
    })
    .filter(({ s, e }) => s < dayEnd && (e > dayStart || (s === e && s >= dayStart)))
    .sort((a, b) => a.s - b.s || b.e - a.e || a.event.id.localeCompare(b.event.id))

  const out: Placed<T>[] = []
  let group: { placed: Placed<T>; end: number }[] = []
  let groupEnd = -Infinity
  const flush = () => {
    const n = Math.max(0, ...group.map((g) => g.placed.column + 1))
    for (const g of group) g.placed.columns = n
    group = []
  }
  for (const it of items) {
    const s = Math.max(it.s, dayStart)
    const e = Math.min(Math.max(it.e, s), dayEnd)
    const top = (s - dayStart) / len
    const height = Math.max((e - s) / len, minHeight)
    const visualEnd = s + height * len
    if (s >= groupEnd) {
      flush()
      groupEnd = -Infinity
    }
    const busy = new Set(group.filter((g) => g.end > s).map((g) => g.placed.column))
    let column = 0
    while (busy.has(column)) column++
    const placed: Placed<T> = {
      event: it.event, top, height, column, columns: 1,
      startsBefore: it.s < dayStart, endsAfter: it.e > dayEnd,
    }
    group.push({ placed, end: visualEnd })
    groupEnd = Math.max(groupEnd, visualEnd)
    out.push(placed)
  }
  flush()
  return out
}

/** allDayOn reports whether an all-day occurrence covers the local day. */
export function allDayOn(day: Date, start: string, end: string): boolean {
  const d0 = new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime()
  const d1 = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime()
  return Date.parse(start) < d1 && Date.parse(end) > d0
}
