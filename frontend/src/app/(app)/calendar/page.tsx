"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { EventEditor } from "@/components/calendar/event-editor";
import { NextUp, TIMELINE_DAYS, Timeline } from "@/components/calendar/timeline";
import { useExperience } from "@/lib/experience";
import { useAuth } from "@/lib/auth";
import { type CalEvent, type CalendarView, type Occurrence, addDays, calendarApi, localParts, monthGrid, occurrenceDays } from "@/lib/calendar";
import { type Task, colorVar, onColor, taskApi, todayIn } from "@/lib/tasks";

const weekHeader = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

export default function CalendarPage() {
  const { user } = useAuth();
  const tz = user?.profile?.timezone || "UTC";
  const today = todayIn(tz);
  const [anchor, setAnchor] = useState(today); // any date in the shown month
  const [selected, setSelected] = useState(today);
  const [view, setView] = useState<CalendarView | null>(null);
  const [editing, setEditing] = useState<{ event: CalEvent | null; date: string } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [mode, setMode] = useState<"month" | "timeline">("month");
  const [upcoming, setUpcoming] = useState<CalendarView | null>(null);
  const { sfx } = useExperience();

  const grid = useMemo(() => monthGrid(anchor), [anchor]);
  const load = useCallback(() => {
    calendarApi
      .view(grid[0], grid[41])
      .then(setView)
      .catch((e: Error) => setError(e.message));
    calendarApi
      .view(today, addDays(today, TIMELINE_DAYS))
      .then(setUpcoming)
      .catch(() => setUpcoming(null));
  }, [grid, today]);

  async function toggleTask(t: Task) {
    if (t.status === "done") await taskApi.update(t.id, { status: "todo" }, t.updated_at);
    else {
      sfx("complete");
      await taskApi.complete(t.id);
    }
    load();
  }
  useEffect(load, [load]);

  // Bucket occurrences and tasks by local date.
  const byDay = useMemo(() => {
    const map = new Map<string, { events: Occurrence[]; tasks: Task[] }>();
    const slot = (d: string) => {
      if (!map.has(d)) map.set(d, { events: [], tasks: [] });
      return map.get(d)!;
    };
    for (const o of view?.events ?? []) for (const d of occurrenceDays(o, tz)) slot(d).events.push(o);
    for (const t of view?.tasks ?? []) if (t.due_date) slot(t.due_date).tasks.push(t);
    return map;
  }, [view, tz]);

  const month = new Date(anchor.slice(0, 8) + "01T00:00:00Z");
  const monthLabel = month.toLocaleDateString(undefined, { month: "long", year: "numeric", timeZone: "UTC" });
  const shift = (months: number) => {
    const d = new Date(month);
    d.setUTCMonth(d.getUTCMonth() + months);
    setAnchor(d.toISOString().slice(0, 10));
  };
  const day = byDay.get(selected) ?? { events: [], tasks: [] };

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{mode === "month" ? monthLabel : "Next three weeks"}</h1>
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <div className="flex rounded-lg border border-zinc-300 p-0.5 dark:border-zinc-700" role="tablist" aria-label="View">
            {(["month", "timeline"] as const).map((m) => (
              <button
                key={m}
                role="tab"
                aria-selected={mode === m}
                onClick={() => setMode(m)}
                className={`rounded-md px-3 py-1 capitalize ${mode === m ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : ""}`}
              >
                {m}
              </button>
            ))}
          </div>
          {mode === "month" && (
            <>
          <button onClick={() => shift(-1)} className={navBtn} aria-label="Previous month">
            ←
          </button>
          <button
            onClick={() => {
              setAnchor(today);
              setSelected(today);
            }}
            className={navBtn}
          >
            Today
          </button>
          <button onClick={() => shift(1)} className={navBtn} aria-label="Next month">
            →
          </button>
            </>
          )}
          <button onClick={() => setEditing({ event: null, date: selected })} className="rounded-lg bg-zinc-900 px-3 py-1.5 font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
            New event
          </button>
        </div>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}

      <NextUp events={upcoming?.events ?? []} tz={tz} onOpen={(e) => setEditing({ event: e, date: today })} />

      {mode === "timeline" ? (
        <Timeline view={upcoming} today={today} tz={tz} onOpen={(e) => setEditing({ event: e, date: today })} onToggleTask={toggleTask} />
      ) : (
      <div className="grid gap-6 lg:grid-cols-[1fr_20rem]">
        <div key={anchor.slice(0, 7)} className="month-swap overflow-hidden rounded-xl border border-zinc-200 dark:border-zinc-800">
          <div className="grid grid-cols-7 border-b border-zinc-200 text-center text-xs text-zinc-500 dark:border-zinc-800">
            {weekHeader.map((d) => (
              <div key={d} className="py-2">
                {d}
              </div>
            ))}
          </div>
          <div className="grid grid-cols-7">
            {grid.map((d, i) => {
              const items = byDay.get(d);
              const inMonth = d.slice(0, 7) === anchor.slice(0, 7);
              const open = items?.tasks.filter((t) => t.status !== "done").length ?? 0;
              return (
                <button
                  key={d}
                  onClick={() => setSelected(d)}
                  onDoubleClick={() => setEditing({ event: null, date: d })}
                  aria-pressed={selected === d}
                  aria-label={`${d}: ${items?.events.length ?? 0} events, ${open} open tasks`}
                  className={`flex min-h-16 flex-col items-stretch gap-0.5 border-zinc-100 p-1 text-left sm:min-h-24 dark:border-zinc-900 ${i % 7 ? "border-l" : ""} ${i >= 7 ? "border-t" : ""} ${
                    selected === d ? "bg-zinc-100 dark:bg-zinc-900" : "hover:bg-zinc-50 dark:hover:bg-zinc-900/50"
                  }`}
                >
                  <span
                    className={`self-start rounded-full px-1.5 text-xs ${d === today ? "bg-zinc-900 font-semibold text-white shadow-[0_0_12px_rgb(var(--accent-rgb))] dark:bg-zinc-100 dark:text-zinc-900" : inMonth ? "" : "text-zinc-400 dark:text-zinc-600"}`}
                  >
                    {Number(d.slice(8))}
                  </span>
                  {items?.events.slice(0, 3).map((o) => (
                    <span
                      key={o.occurrence_key + d}
                      className="hidden truncate rounded px-1 text-[11px] leading-4 sm:block"
                      style={o.all_day ? { background: colorVar(o.color), color: onColor(o.color) } : { color: "inherit" }}
                    >
                      {!o.all_day && <span className="mr-1 inline-block h-1.5 w-1.5 rounded-full align-middle" style={{ background: colorVar(o.color) }} />}
                      {!o.all_day && <span className="text-zinc-500">{localParts(o.occurrence_start, tz).time} </span>}
                      {o.title}
                    </span>
                  ))}
                  {(items?.events.length ?? 0) > 3 && <span className="hidden text-[11px] text-zinc-500 sm:block">+{items!.events.length - 3} more</span>}
                  {/* Compact dots on phones */}
                  <span className="flex gap-0.5 sm:hidden">
                    {items?.events.slice(0, 4).map((o) => (
                      <span key={o.occurrence_key + d} className="h-1.5 w-1.5 rounded-full" style={{ background: colorVar(o.color) }} />
                    ))}
                  </span>
                  {open > 0 && <span className="mt-auto text-[11px] text-zinc-500">☐ {open}</span>}
                </button>
              );
            })}
          </div>
        </div>

        <DayPanel
          date={selected}
          today={today}
          tz={tz}
          events={day.events}
          tasks={day.tasks}
          onNewEvent={() => setEditing({ event: null, date: selected })}
          onOpen={(e) => setEditing({ event: e, date: selected })}
          onTaskToggled={load}
          onPrev={() => setSelected(addDays(selected, -1))}
          onNext={() => setSelected(addDays(selected, 1))}
        />
      </div>
      )}

      {editing && (
        <EventEditor
          event={editing.event}
          date={editing.date}
          timezone={tz}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            load();
          }}
        />
      )}
    </div>
  );
}

const navBtn = "rounded-lg border border-zinc-300 px-3 py-1.5 hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900";

type DayPanelProps = {
  date: string;
  today: string;
  tz: string;
  events: Occurrence[];
  tasks: Task[];
  onNewEvent: () => void;
  onOpen: (e: CalEvent) => void;
  onTaskToggled: () => void;
  onPrev: () => void;
  onNext: () => void;
};

function DayPanel({ date, today, tz, events, tasks, onNewEvent, onOpen, onTaskToggled, onPrev, onNext }: DayPanelProps) {
  const label = new Date(date + "T00:00:00Z").toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric", timeZone: "UTC" });
  return (
    <aside className="flex flex-col gap-4 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex items-center justify-between gap-2">
        <button onClick={onPrev} aria-label="Previous day" className="text-zinc-500">
          ←
        </button>
        <h2 className="text-sm font-semibold">
          {date === today ? "Today · " : ""}
          {label}
        </h2>
        <button onClick={onNext} aria-label="Next day" className="text-zinc-500">
          →
        </button>
      </div>

      <section>
        <h3 className="text-xs font-medium text-zinc-500">Events</h3>
        {events.length === 0 && <p className="mt-1 text-sm text-zinc-500">Nothing scheduled.</p>}
        <ul className="mt-1 flex flex-col gap-2">
          {events.map((o) => {
            const s = localParts(o.occurrence_start, tz);
            const e = localParts(o.occurrence_end, tz);
            return (
              <li key={o.occurrence_key}>
                <button onClick={() => onOpen(o)} className="flex w-full gap-2 text-left">
                  <span className="w-1 shrink-0 self-stretch rounded-full" style={{ background: colorVar(o.color), minHeight: "2.25rem" }} />
                  <span className="min-w-0">
                    <span className="block truncate text-sm">{o.title}</span>
                    <span className="block text-xs text-zinc-500">
                      {o.all_day ? "All day" : `${s.time}–${e.time}${e.date !== s.date ? ` (${e.date})` : ""}`}
                      {o.recurrence && " · repeats"}
                      {o.location && ` · ${o.location}`}
                    </span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      </section>

      <section>
        <h3 className="text-xs font-medium text-zinc-500">Tasks due</h3>
        {tasks.length === 0 && <p className="mt-1 text-sm text-zinc-500">No tasks due.</p>}
        <ul className="mt-1 flex flex-col gap-1.5">
          {tasks.map((t) => (
            <li key={t.id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={t.status === "done"}
                aria-label={`Toggle ${t.title}`}
                onChange={async () => {
                  if (t.status === "done") await taskApi.update(t.id, { status: "todo" }, t.updated_at);
                  else await taskApi.complete(t.id);
                  onTaskToggled();
                }}
              />
              <span className={t.status === "done" ? "text-zinc-500 line-through" : ""}>{t.title}</span>
              {t.due_time && <span className="ml-auto text-xs text-zinc-500">{t.due_time}</span>}
            </li>
          ))}
        </ul>
      </section>

      <button onClick={onNewEvent} className="mt-auto rounded-lg border border-zinc-300 px-3 py-2 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
        + Event on this day
      </button>
    </aside>
  );
}
