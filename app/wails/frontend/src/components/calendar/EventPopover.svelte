<script lang="ts">
  // An event clicked in the calendar (decision 0103): when, where, its
  // calendar, its reminders and the task it blocks time for, with Edit,
  // Duplicate and Delete right there. A repeating event shows the
  // occurrence clicked; Edit and Delete act on the series.
  import { locale, t } from '../../lib/i18n.svelte'
  import Bell from '@lucide/svelte/icons/bell'
  import CalendarDays from '@lucide/svelte/icons/calendar-days'
  import Clock from '@lucide/svelte/icons/clock'
  import Link2 from '@lucide/svelte/icons/link-2'
  import MapPin from '@lucide/svelte/icons/map-pin'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Repeat from '@lucide/svelte/icons/repeat'
  import X from '@lucide/svelte/icons/x'
  import IconButton from '../IconButton.svelte'
  import Popover from '../ui/Popover.svelte'
  import { CalendarService, message, type Collection, type Event, type Occurrence } from '../../lib/api'
  import { timeOf } from '../../lib/dates'
  import { href } from '../../lib/route'
  import { app, attempt, confirmDialog, go, openDraft } from '../../lib/state.svelte'

  let {
    occ,
    anchor,
    calendars,
    onclose,
  }: { occ: Occurrence; anchor: HTMLElement; calendars: Collection[]; onclose: () => void } = $props()

  let ev: Event | null = $state(null)
  $effect(() => {
    const id = occ.id
    CalendarService.GetEvent(id)
      .then((e) => id === occ.id && (ev = e))
      .catch((e) => app.notify(message(e), true))
  })

  let cal = $derived(calendars.find((c) => c.slug === occ.calendar))

  function when(): string {
    const s = new Date(occ.start)
    const day = s.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'long' })
    if (occ.all_day) {
      const last = new Date(new Date(occ.end).getTime() - 86400000)
      if (last.toDateString() === s.toDateString()) return `${day} · ${t('common.all_day')}`
      return `${day} – ${last.toLocaleDateString(locale(), { weekday: 'short', day: 'numeric', month: 'long' })}`
    }
    return `${day} · ${timeOf(occ.start)} – ${timeOf(occ.end)}`
  }

  async function duplicate() {
    if (!ev) return
    const e = ev
    const copy = await attempt(
      CalendarService.SaveEvent({
        id: '',
        calendar: e.calendar,
        summary: e.summary,
        location: e.location,
        all_day: e.all_day,
        start: e.start,
        end: e.end,
        rrule: e.rrule,
        body: e.body,
        task: e.task?.id,
      }),
      t('calendar.duplicated'),
    )
    if (copy) onclose()
  }

  async function remove() {
    if (!ev) return
    const title = ev.rrule ? t('event.delete.series', { title: ev.summary }) : t('item.delete.title', { title: ev.summary })
    if (!(await confirmDialog({ title, message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(CalendarService.DeleteEvent(occ.id), t('item.deleted'))) !== undefined) onclose()
  }
</script>

<Popover {anchor} side="right" align="start" label={occ.summary} width="22rem" {onclose}>
  <div class="pop">
    <header>
      <span class="sq" style:background={occ.color || null}></span>
      <h3>{occ.summary}</h3>
      <IconButton flat size={15} icon={Pencil} label={t('common.edit')} onclick={() => go(href('event', occ.id))} />
      <IconButton flat size={15} icon={X} label={t('common.close')} onclick={onclose} />
    </header>
    <ul>
      <li><Clock size={15} /><span>{when()}</span></li>
      {#if occ.recurring || ev?.rrule}<li><Repeat size={15} /><span>{t('calendar.pop.repeats')}</span></li>{/if}
      {#if occ.location}<li><MapPin size={15} /><span>{occ.location}</span></li>{/if}
      <li><CalendarDays size={15} /><span>{cal?.name || occ.calendar}</span></li>
      {#if ev?.alarms}<li><Bell size={15} /><span>{t('event.alarms', { n: ev.alarms })}</span></li>{/if}
      {#if occ.task}
        <li><Link2 size={15} /><a href={href('task', occ.task.id)} class:done={occ.task.done}>{t('calendar.pop.task', { title: occ.task.summary })}</a></li>
      {/if}
    </ul>
    <footer>
      <button class="primary" onclick={() => go(href('event', occ.id))}>{t('common.edit')}</button>
      <button onclick={duplicate} disabled={!ev}>{t('calendar.duplicate')}</button>
      <button class="danger" onclick={remove} disabled={!ev}>{t('common.delete')}</button>
      <button class="link as-text" onclick={() => openDraft(CalendarService.EditEvent(occ.id))} title={t('event.edit_text.title')}>{t('event.edit_text')}</button>
    </footer>
  </div>
</Popover>

<style>
  .pop {
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
    padding: 0.9rem 1rem;
  }
  header {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  .sq {
    flex: none;
    width: 0.75rem;
    height: 0.75rem;
    border-radius: 3px;
    background: var(--accent);
  }
  h3 {
    flex: 1;
    margin: 0;
    font-size: var(--text-lg, 1.1rem);
    overflow-wrap: anywhere;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.45rem;
  }
  li {
    display: flex;
    align-items: flex-start;
    gap: 0.6rem;
    color: var(--fg);
  }
  li > :global(svg) {
    flex: none;
    margin-top: 0.15rem;
    color: var(--fg-muted);
  }
  li a {
    font-weight: 600;
  }
  li a.done {
    text-decoration: line-through;
  }
  footer {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
    padding-top: 0.75rem;
    border-top: 1px solid var(--border);
  }
  /* On the buttons' line when it fits, else on its own, to the right. */
  .as-text {
    margin-left: auto;
    white-space: nowrap;
  }
</style>
