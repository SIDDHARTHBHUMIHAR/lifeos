import { api, versioned } from "@/lib/api";
import type { Color, Recurrence, Task } from "@/lib/tasks";

export type CalEvent = {
  id: string;
  updated_at: string; // version for If-Match
  title: string;
  description: string | null;
  location: string | null;
  color: Color;
  all_day: boolean;
  starts_at: string;
  ends_at: string;
  timezone: string;
  recurrence: Recurrence | null;
  reminder_minutes: number[];
};

export type Occurrence = CalEvent & { occurrence_start: string; occurrence_end: string; occurrence_key: string };

export type CalendarView = { from: string; to: string; timezone: string; events: Occurrence[]; tasks: Task[] };

export const calendarApi = {
  view: (from: string, to: string) => api<CalendarView>(`/calendar?from=${from}&to=${to}`),
  create: (body: Record<string, unknown>) => api<CalEvent>("/events", { method: "POST", body: JSON.stringify(body) }),
  update: (id: string, body: Record<string, unknown>, version?: string) =>
    api<CalEvent>(`/events/${id}`, { method: "PATCH", body: JSON.stringify(body), headers: versioned(version) }),
  remove: (id: string) => api<void>(`/events/${id}`, { method: "DELETE" }),
};

// --- dates in an explicit IANA timezone (the user's profile zone, not the browser's) ---

const partsCache = new Map<string, Intl.DateTimeFormat>();
function fmt(tz: string) {
  let f = partsCache.get(tz);
  if (!f) {
    f = new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
    partsCache.set(tz, f);
  }
  return f;
}

/** Local date ("YYYY-MM-DD") and time ("HH:MM") of an instant in tz. */
export function localParts(iso: string | Date, tz: string): { date: string; time: string } {
  const p = Object.fromEntries(fmt(tz).formatToParts(new Date(iso)).map((x) => [x.type, x.value]));
  return { date: `${p.year}-${p.month}-${p.day}`, time: `${p.hour}:${p.minute}` };
}

/** The UTC instant for a wall-clock date + time in tz (handles DST by re-checking the offset). */
export function zonedToUtc(date: string, time: string, tz: string): string {
  const [y, m, d] = date.split("-").map(Number);
  const [hh, mm] = time.split(":").map(Number);
  const wall = Date.UTC(y, m - 1, d, hh, mm);
  let guess = wall;
  for (let i = 0; i < 2; i++) {
    const lp = localParts(new Date(guess), tz);
    const [ly, lm, ld] = lp.date.split("-").map(Number);
    const [lh, lmin] = lp.time.split(":").map(Number);
    guess += wall - Date.UTC(ly, lm - 1, ld, lh, lmin);
  }
  return new Date(guess).toISOString();
}

export function addDays(date: string, n: number): string {
  const d = new Date(date + "T00:00:00Z");
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** Monday-first 6-week grid covering the month of `anchor`. */
export function monthGrid(anchor: string): string[] {
  const first = anchor.slice(0, 8) + "01";
  const dow = (new Date(first + "T00:00:00Z").getUTCDay() + 6) % 7;
  const start = addDays(first, -dow);
  return Array.from({ length: 42 }, (_, i) => addDays(start, i));
}

/** The local dates an occurrence covers (all-day ends are exclusive midnights). */
export function occurrenceDays(o: Occurrence, tz: string): string[] {
  const start = localParts(o.occurrence_start, tz).date;
  const endInstant = new Date(new Date(o.occurrence_end).getTime() - (o.all_day || o.occurrence_end !== o.occurrence_start ? 1 : 0));
  const end = localParts(endInstant, tz).date;
  const days = [start];
  for (let d = start; d < end && days.length < 62; ) {
    d = addDays(d, 1);
    days.push(d);
  }
  return days;
}

export const reminderOptions: { minutes: number | null; label: string }[] = [
  { minutes: null, label: "No reminder" },
  { minutes: 0, label: "At start" },
  { minutes: 10, label: "10 minutes before" },
  { minutes: 30, label: "30 minutes before" },
  { minutes: 60, label: "1 hour before" },
  { minutes: 1440, label: "1 day before" },
];
