"use client";

import { useEffect, useRef, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { type CalEvent, calendarApi, localParts, reminderOptions, zonedToUtc } from "@/lib/calendar";
import { type Color, type Recurrence, colorVar, colors, weekdayNames } from "@/lib/tasks";

const input =
  "w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 disabled:opacity-50 dark:border-zinc-700 dark:focus:border-zinc-100";

type Props = { event: CalEvent | null; date: string; timezone: string; onClose: () => void; onSaved: () => void };

export function EventEditor({ event, date, timezone, onClose, onSaved }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const tz = event?.timezone ?? timezone;
  const start = event ? localParts(event.starts_at, tz) : { date, time: "09:00" };
  const end = event
    ? localParts(event.all_day ? new Date(new Date(event.ends_at).getTime() - 1) : event.ends_at, tz)
    : { date, time: "10:00" };

  const [title, setTitle] = useState(event?.title ?? "");
  const [allDay, setAllDay] = useState(event?.all_day ?? false);
  const [startDate, setStartDate] = useState(start.date);
  const [endDate, setEndDate] = useState(end.date);
  const [startTime, setStartTime] = useState(start.time);
  const [endTime, setEndTime] = useState(end.time);
  const [location, setLocation] = useState(event?.location ?? "");
  const [description, setDescription] = useState(event?.description ?? "");
  const [color, setColor] = useState<Color>(event?.color ?? "blue");
  const [freq, setFreq] = useState<"" | Recurrence["freq"]>(event?.recurrence?.freq ?? "");
  const [weekdays, setWeekdays] = useState<number[]>(event?.recurrence?.weekdays ?? []);
  const [until, setUntil] = useState(event?.recurrence?.until ?? "");
  const [reminder, setReminder] = useState<string>(event?.reminder_minutes?.[0]?.toString() ?? "");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    dialog.current?.showModal();
  }, []);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    const body: Record<string, unknown> = {
      title,
      all_day: allDay,
      location: location || null,
      description: description || null,
      color,
      recurrence: freq ? { freq, interval: 1, ...(freq === "weekly" && weekdays.length ? { weekdays } : {}), ...(until ? { until } : {}) } : null,
      reminder_minutes: reminder === "" ? [] : [Number(reminder)],
    };
    if (allDay) Object.assign(body, { start_date: startDate, end_date: endDate < startDate ? startDate : endDate });
    else
      Object.assign(body, {
        starts_at: zonedToUtc(startDate, startTime, tz),
        ends_at: zonedToUtc(endDate < startDate ? startDate : endDate, endTime, tz),
      });

    setBusy(true);
    setErrors({});
    try {
      if (event) await calendarApi.update(event.id, body, event.updated_at);
      else await calendarApi.create(body);
      onSaved();
    } catch (err) {
      if (err instanceof ApiRequestError && err.error.details) setErrors(err.error.details as Record<string, string>);
      else setErrors({ form: err instanceof Error ? err.message : "Could not save" });
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!event) return;
    const what = event.recurrence ? "this repeating event (all occurrences)" : `"${event.title}"`;
    if (!confirm(`Delete ${what}?`)) return;
    await calendarApi.remove(event.id);
    onSaved();
  }

  const err = (k: string) => errors[k] && <span className="text-xs text-red-600 dark:text-red-400">{errors[k]}</span>;

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      className="m-auto w-[min(32rem,calc(100vw-2rem))] rounded-xl border border-zinc-200 bg-white p-0 text-zinc-900 backdrop:bg-black/40 dark:border-zinc-800 dark:bg-zinc-950 dark:text-zinc-100"
    >
      <form onSubmit={save} className="flex flex-col gap-3 p-5">
        <div className="flex items-center justify-between">
          <h2 className="font-semibold">{event ? "Edit event" : "New event"}</h2>
          <button type="button" onClick={() => dialog.current?.close()} aria-label="Close" className="text-zinc-500">
            ✕
          </button>
        </div>
        {event?.recurrence && <p className="text-xs text-zinc-500">Changes apply to every occurrence of this repeating event.</p>}

        <input autoFocus value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Title" className={input} aria-label="Title" />
        {err("title")}

        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={allDay} onChange={(e) => setAllDay(e.target.checked)} /> All day
        </label>

        <div className="grid grid-cols-2 gap-2">
          <label className="flex flex-col gap-1 text-xs text-zinc-500">
            Starts
            <input type="date" value={startDate} onChange={(e) => setStartDate(e.target.value)} className={input} />
          </label>
          <label className="flex flex-col gap-1 text-xs text-zinc-500">
            {allDay ? "Ends (last day)" : "Ends"}
            <input type="date" value={endDate} onChange={(e) => setEndDate(e.target.value)} className={input} />
          </label>
          {!allDay && (
            <>
              <input type="time" value={startTime} onChange={(e) => setStartTime(e.target.value)} className={input} aria-label="Start time" />
              <input type="time" value={endTime} onChange={(e) => setEndTime(e.target.value)} className={input} aria-label="End time" />
            </>
          )}
        </div>
        {err("starts_at")}
        {err("ends_at")}
        {err("end_date")}
        <p className="text-xs text-zinc-500">Times in {tz}</p>

        <input value={location} onChange={(e) => setLocation(e.target.value)} placeholder="Location" className={input} aria-label="Location" />
        <textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Notes" className={input} aria-label="Notes" />

        <div className="flex flex-wrap items-center gap-2">
          <select value={freq} onChange={(e) => setFreq(e.target.value as typeof freq)} className={`${input} w-auto`} aria-label="Repeat">
            <option value="">Doesn&apos;t repeat</option>
            <option value="daily">Daily</option>
            <option value="weekly">Weekly</option>
            <option value="monthly">Monthly</option>
            <option value="yearly">Yearly</option>
          </select>
          {freq && (
            <label className="flex items-center gap-1 text-xs text-zinc-500">
              until
              <input type="date" value={until} onChange={(e) => setUntil(e.target.value)} className={`${input} w-auto`} />
            </label>
          )}
          <select value={reminder} onChange={(e) => setReminder(e.target.value)} className={`${input} w-auto`} aria-label="Reminder">
            {reminderOptions.map((r) => (
              <option key={r.label} value={r.minutes ?? ""}>
                {r.label}
              </option>
            ))}
          </select>
        </div>
        {freq === "weekly" && (
          <div className="flex flex-wrap gap-1" role="group" aria-label="Repeat on">
            {weekdayNames.map((n, i) => (
              <button
                key={n}
                type="button"
                aria-pressed={weekdays.includes(i)}
                onClick={() => setWeekdays((w) => (w.includes(i) ? w.filter((d) => d !== i) : [...w, i]))}
                className={`rounded-md border px-2 py-1 text-xs ${weekdays.includes(i) ? "border-zinc-900 bg-zinc-900 text-white dark:border-zinc-100 dark:bg-zinc-100 dark:text-zinc-900" : "border-zinc-300 dark:border-zinc-700"}`}
              >
                {n}
              </button>
            ))}
          </div>
        )}
        {err("recurrence")}
        {err("reminder_minutes")}

        <div className="flex gap-1" role="radiogroup" aria-label="Color">
          {colors.map((c) => (
            <button
              key={c}
              type="button"
              role="radio"
              aria-checked={color === c}
              aria-label={c}
              onClick={() => setColor(c)}
              className={`h-5 w-5 rounded-full border-2 ${color === c ? "border-zinc-900 dark:border-zinc-100" : "border-transparent"}`}
              style={{ background: colorVar(c) }}
            />
          ))}
        </div>

        {errors.form && <p className="text-sm text-red-600">{errors.form}</p>}
        <div className="flex items-center justify-between">
          {event ? (
            <button type="button" onClick={remove} className="text-sm text-red-600 hover:underline dark:text-red-400">
              Delete
            </button>
          ) : (
            <span />
          )}
          <button disabled={busy} className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900">
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </dialog>
  );
}
