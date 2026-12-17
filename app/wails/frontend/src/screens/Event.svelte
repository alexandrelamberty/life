<script lang="ts">
  import { t } from '../lib/i18n.svelte'
  import Links from '../components/Links.svelte'
  import Markdown from '../components/Markdown.svelte'
  import { CalendarService, message, type Collection, type Event } from '../lib/api'
  import { endAfter, repeats } from '../lib/calendar'
  import { isoDate } from '../lib/dates'
  import { href } from '../lib/route'
  import { app, attempt, confirmDialog, go, openDraft, withCollection } from '../lib/state.svelte'

  let {
    id,
    dialog = false,
    onclose,
  }: {
    id: string
    /** A new event in a dialog over another screen (the desktop): no back link; saving closes it. */
    dialog?: boolean
    onclose?: () => void
  } = $props()

  let isNew = $derived(id === 'new')
  let ev: Event | null = $state(null)
  let calendars: Collection[] = $state([])
  let error = $state('')
  let form = $state(blank())

  function blank() {
    const q = app.route.query
    const date = q.date || isoDate(new Date())
    const time = q.time || ''
    const end = endAfter(date, time)
    // A drag on empty time gives the end too (decision 0103).
    if (time && /^\d{2}:\d{2}$/.test(q.end ?? '') && q.end > time) end.time = q.end
    return {
      calendar: '',
      summary: '',
      location: '',
      allDay: !time,
      startDate: date,
      startTime: time || '09:00',
      endDate: end.date,
      endTime: end.time || '10:00',
      rrule: '',
      body: '',
    }
  }

  $effect(() => {
    CalendarService.Calendars().then((v) => (calendars = v ?? []))
  })

  $effect(() => {
    void app.version
    const want = id
    if (want === 'new') {
      ev = null
      form = blank()
      return
    }
    CalendarService.GetEvent(want)
      .then((e) => {
        if (want !== id || !e) return
        ev = e
        error = ''
        form = {
          calendar: e.calendar,
          summary: e.summary,
          location: e.location,
          allDay: e.all_day,
          startDate: e.start.date,
          startTime: e.start.time || '09:00',
          endDate: e.end.date,
          endTime: e.end.time || '10:00',
          rrule: e.rrule,
          body: e.body,
        }
      })
      .catch((e) => (error = message(e)))
  })

  async function save(e: SubmitEvent) {
    e.preventDefault()
    const f = form
    const saved = await attempt(
      withCollection(
        (calendar) =>
          CalendarService.SaveEvent({
            id: ev?.id ?? '',
            calendar,
            summary: f.summary,
            location: f.location,
            all_day: f.allDay,
            start: { date: f.startDate, time: f.allDay ? '' : f.startTime, zone: f.allDay ? '' : ev?.start.zone },
            end: { date: f.endDate || f.startDate, time: f.allDay ? '' : f.endTime, zone: f.allDay ? '' : ev?.end.zone },
            rrule: f.rrule,
            body: f.body,
          }),
        f.calendar,
      ),
      t('item.saved'),
    )
    if (!saved) return
    if (dialog) onclose?.()
    else go(href('calendar', 'week', saved.start.date))
  }

  async function remove() {
    if (!ev) return
    const title = ev.rrule ? t('event.delete.series', { title: ev.summary }) : t('item.delete.title', { title: ev.summary })
    if (!(await confirmDialog({ title, message: t('item.delete.message'), confirm: t('common.delete'), danger: true }))) return
    if ((await attempt(CalendarService.DeleteEvent(ev.id), t('item.deleted'))) !== undefined) go(href('calendar', 'week', ev.start.date))
  }

  function startChanged() {
    if (form.endDate < form.startDate) form.endDate = form.startDate
  }
</script>

<div class:screen={!dialog} class:in-dialog={dialog}>
  {#if dialog}
    <h2 id="event-dialog-title">{t('event.new')}</h2>
  {:else}
  <div class="toolbar">
    <a href={href('calendar', 'week', form.startDate)}>{t('event.back')}</a>
    <span class="spacer"></span>
    {#if ev}
      <button onclick={() => openDraft(CalendarService.EditEvent(ev!.id))} title={t('event.edit_text.title')}>{t('event.edit_text')}</button>
      <button class="danger" onclick={remove}>{t('common.delete')}</button>
    {/if}
  </div>
  {/if}
  {#if error}
    <p class="error">{error}</p>
  {:else}
    <form class="form" onsubmit={save}>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="big" bind:value={form.summary} placeholder={t('event.title')} aria-label={t('event.title')} required autofocus={isNew} />
      <label>{t('event.location')} <input bind:value={form.location} /></label>
      <label class="check"><input type="checkbox" bind:checked={form.allDay} /> {t('event.all_day')}</label>
      <div class="row">
        <label>{t('event.starts')} <input type="date" bind:value={form.startDate} onchange={startChanged} required /></label>
        {#if !form.allDay}<label>&nbsp;<input type="time" bind:value={form.startTime} required /></label>{/if}
        <label>{t('event.ends')} <input type="date" bind:value={form.endDate} min={form.startDate} /></label>
        {#if !form.allDay}<label>&nbsp;<input type="time" bind:value={form.endTime} required /></label>{/if}
      </div>
      <div class="row">
        <label>
          {t('event.repeats')}
          <select bind:value={form.rrule}>
            {#each repeats as [v, l] (v)}<option value={v}>{t(l)}</option>{/each}
            {#if !repeats.some(([v]) => v === form.rrule)}<option value={form.rrule}>{form.rrule}</option>{/if}
          </select>
        </label>
        <label>
          {t('event.calendar')}
          <select bind:value={form.calendar}>
            {#if isNew}<option value="">{t('event.default', { name: calendars.find((c) => c.default)?.name ?? t('event.ask') })}</option>{/if}
            {#each calendars as c (c.slug)}<option value={c.slug}>{c.name || c.slug}</option>{/each}
          </select>
        </label>
      </div>
      <label>{t('event.notes')} <textarea rows="6" bind:value={form.body}></textarea></label>
      <div class="row">
        <button class="primary" type="submit">{isNew ? t('common.create') : t('common.save')}</button>
        {#if dialog}<button type="button" onclick={() => onclose?.()}>{t('common.cancel')}</button>{/if}
        {#if ev && (ev.overrides || ev.alarms)}
          <span class="muted">
            {t('event.kept', { what: [ev.overrides ? t('event.overrides', { n: ev.overrides }) : '', ev.alarms ? t('event.alarms', { n: ev.alarms }) : ''].filter(Boolean).join(' · ') })}
          </span>
        {/if}
      </div>
    </form>
    {#if ev?.html.trim()}
      <hr />
      <Markdown html={ev.html} />
    {/if}
    {#if ev}
      <hr />
      <Links refId={ev.id} />
    {/if}
  {/if}
</div>

<style>
  .in-dialog h2 {
    margin: 0 0 1rem;
    font-size: var(--text-lg);
  }
  .in-dialog .form {
    max-width: none;
  }
  .big {
    font-size: 1.3rem;
  }
  label.check {
    display: flex;
    flex-direction: row;
    gap: 0.4em;
    align-items: center;
    color: var(--fg);
  }
  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 1.5rem 0;
    max-width: 40rem;
  }

  /* Wide screens (1920×1080): the content takes the full width. */
  @media (min-width: 1600px) {
    hr {
      max-width: none;
    }
  }
</style>
