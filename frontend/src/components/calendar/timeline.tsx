"use client";

// Timeline view: the next three weeks as one scrolling agenda, a scrubber strip to jump between
// days (bar height = how busy the day is), a live "now" line in today's list and a countdown
// to whatever is next.

import { useEffect, useMemo, useRef, useState } from "react";
import { type CalEvent, type CalendarView, type Occurrence, addDays, localParts, occurrenceDays } from "@/lib/calendar";
import { type Task, colorVar } from "@/lib/tasks";

export const TIMELINE_DAYS = 21;
const DAYS = TIMELINE_DAYS;

function useNow(ms = 1000) {
  const [now, setNow] = useState<number | null>(null);
  useEffect(() => {
    const tick = () => setNow(Date.now());
    const first = setTimeout(tick, 0);
    const t = setInterval(tick, ms);
    return () => {
      clearTimeout(first);
      clearInterval(t);
    };
  }, [ms]);
  return now;
}

function until(ms: number) {
  if (ms <= 0) return "now";
  const s = Math.floor(ms / 1000);
  const d = Math.floor(s / 86400);
  const h = Math.floor((s % 86400) / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${String(m).padStart(2, "0")}m`;
  return `${m}m ${String(s % 60).padStart(2, "0")}s`;
}

/** The next event that hasn't started yet, with a live countdown. */
export function NextUp({ events, tz, onOpen }: { events: Occurrence[]; tz: string; onOpen: (e: CalEvent) => void }) {
  const now = useNow();
  const next = useMemo(
    () => (now === null ? undefined : events.filter((e) => !e.all_day && new Date(e.occurrence_start).getTime() > now).sort((a, b) => (a.occurrence_start < b.occurrence_start ? -1 : 1))[0]),
    [events, now],
  );
  if (!next || now === null) return null;
  const ms = new Date(next.occurrence_start).getTime() - now;
  const soon = ms < 3600_000;
  const p = localParts(next.occurrence_start, tz);
  return (
    <button
      onClick={() => onOpen(next)}
      className="group flex w-full items-center gap-4 border border-[rgb(var(--zone-rgb)/0.3)] bg-gradient-to-r from-[rgb(var(--zone-rgb)/0.12)] to-transparent px-4 py-3 text-left transition-colors hover:border-[rgb(var(--zone-rgb)/0.6)]"
    >
      <span className={`lamp ${soon ? "blink" : ""}`} style={{ color: soon ? "#ff4d4d" : colorVar(next.color) }} />
      <span className="min-w-0 flex-1">
        <span className="hud-label block text-zinc-500">Next on the timeline</span>
        <span className="block truncate font-medium text-zinc-100">{next.title}</span>
        <span className="block text-xs text-zinc-500">
          {p.date} · {p.time}
          {next.location && ` · ${next.location}`}
        </span>
      </span>
      <span className="text-right">
        <span className="hud-label block text-zinc-500">T-minus</span>
        <span className={`font-display block text-2xl font-semibold tabular-nums ${soon ? "text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-100"}`}>{until(ms)}</span>
      </span>
    </button>
  );
}

export function Timeline({ view, today, tz, onOpen, onToggleTask }: { view: CalendarView | null; today: string; tz: string; onOpen: (e: CalEvent) => void; onToggleTask: (t: Task) => void }) {
  const [focus, setFocus] = useState(today);
  const refs = useRef(new Map<string, HTMLElement>());
  const now = useNow(30_000);

  const days = useMemo(() => Array.from({ length: DAYS }, (_, i) => addDays(today, i)), [today]);
  const byDay = useMemo(() => {
    const m = new Map<string, { events: Occurrence[]; tasks: Task[] }>();
    for (const d of days) m.set(d, { events: [], tasks: [] });
    for (const o of view?.events ?? []) for (const d of occurrenceDays(o, tz)) m.get(d)?.events.push(o);
    for (const t of view?.tasks ?? []) if (t.due_date) m.get(t.due_date)?.tasks.push(t);
    for (const v of m.values()) v.events.sort((a, b) => (a.all_day === b.all_day ? (a.occurrence_start < b.occurrence_start ? -1 : 1) : a.all_day ? -1 : 1));
    return m;
  }, [view, days, tz]);
  const busiest = Math.max(1, ...days.map((d) => (byDay.get(d)?.events.length ?? 0) + (byDay.get(d)?.tasks.length ?? 0)));

  const jump = (d: string) => {
    setFocus(d);
    refs.current.get(d)?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
  };

  return (
    <div className="flex flex-col gap-4">
      {/* Scrubber: one bar per day; height shows how busy it is. */}
      <div className="flex items-end gap-1 overflow-x-auto pb-1" role="tablist" aria-label="Jump to a day">
        {days.map((d) => {
          const n = (byDay.get(d)?.events.length ?? 0) + (byDay.get(d)?.tasks.length ?? 0);
          const date = new Date(d + "T00:00:00Z");
          const weekend = date.getUTCDay() === 0 || date.getUTCDay() === 6;
          return (
            <button
              key={d}
              role="tab"
              aria-selected={focus === d}
              onClick={() => jump(d)}
              aria-label={`${date.toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric", timeZone: "UTC" })}: ${n} items`}
              className={`group flex min-w-9 flex-1 flex-col items-center gap-1 px-0.5 py-1 transition-colors ${focus === d ? "bg-white/[0.06]" : "hover:bg-white/[0.03]"}`}
            >
              <span className="flex h-10 w-full items-end justify-center">
                <span
                  className="w-2 transition-all duration-500"
                  style={{
                    height: `${n ? 15 + (n / busiest) * 85 : 6}%`,
                    background: n ? (d === today ? "rgb(var(--accent-hi-rgb))" : "rgb(var(--zone-rgb) / 0.7)") : "rgb(255 255 255 / 0.08)",
                    boxShadow: d === today ? "0 0 10px rgb(var(--accent-hi-rgb))" : "none",
                  }}
                />
              </span>
              <span className={`hud-label text-[9px] ${d === today ? "text-[rgb(var(--accent-hi-rgb))]" : weekend ? "text-zinc-600" : "text-zinc-400"}`}>
                {date.toLocaleDateString(undefined, { weekday: "narrow", timeZone: "UTC" })}
              </span>
              <span className={`font-display text-xs ${d === today ? "text-white" : "text-zinc-400"}`}>{date.getUTCDate()}</span>
            </button>
          );
        })}
      </div>

      {!view && <p className="shimmer text-sm">Loading the timeline…</p>}
      {view && (
        <ol className="relative flex flex-col border-l border-white/[0.08] pl-5">
          {days.map((d, di) => {
            const items = byDay.get(d)!;
            if (!items.events.length && !items.tasks.length && d !== today) return null;
            const date = new Date(d + "T00:00:00Z");
            const isToday = d === today;
            // Where today's "now" line goes: after the events that have already started.
            const nowIndex = isToday && now !== null ? items.events.filter((e) => e.all_day || new Date(e.occurrence_start).getTime() <= now).length : -1;
            return (
              <li
                key={d}
                ref={(el) => {
                  if (el) refs.current.set(d, el);
                }}
                className="slide-in relative scroll-mt-24 pb-6"
                style={{ animationDelay: `${Math.min(di, 10) * 40}ms` }}
              >
                <span
                  className={`absolute -left-[25px] mt-1.5 h-2.5 w-2.5 rounded-full ${isToday ? "now-dot bg-[rgb(var(--accent-hi-rgb))] text-[rgb(var(--accent-hi-rgb))]" : "bg-zinc-700"}`}
                  aria-hidden
                />
                <h3 className="flex items-baseline gap-2">
                  <span className={`font-display text-base font-semibold ${isToday ? "text-white" : "text-zinc-200"}`}>
                    {isToday ? "Today" : d === addDays(today, 1) ? "Tomorrow" : date.toLocaleDateString(undefined, { weekday: "long", timeZone: "UTC" })}
                  </span>
                  <span className="hud-label text-zinc-600">{date.toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" })}</span>
                </h3>
                <ul className="mt-2 flex flex-col gap-1.5">
                  {items.events.map((o, i) => {
                    const s = localParts(o.occurrence_start, tz);
                    const e = localParts(o.occurrence_end, tz);
                    const past = now !== null && new Date(o.occurrence_end).getTime() < now;
                    return (
                      <li key={o.occurrence_key} className="contents">
                        {i === nowIndex && <NowLine />}
                        <button
                          onClick={() => onOpen(o)}
                          className={`group flex items-stretch gap-3 border border-white/[0.06] bg-black/20 px-3 py-2 text-left transition-all hover:translate-x-1 hover:border-white/20 ${past ? "opacity-45" : ""}`}
                        >
                          <span className="w-0.5 shrink-0" style={{ background: colorVar(o.color), boxShadow: `0 0 8px ${colorVar(o.color)}` }} />
                          <span className="hud-label w-20 shrink-0 pt-0.5 text-zinc-400">{o.all_day ? "All day" : `${s.time}–${e.time}`}</span>
                          <span className="min-w-0 flex-1">
                            <span className="block truncate text-sm text-zinc-100">{o.title}</span>
                            {(o.location || o.recurrence) && (
                              <span className="block truncate text-xs text-zinc-500">
                                {o.location}
                                {o.location && o.recurrence ? " · " : ""}
                                {o.recurrence ? "repeats" : ""}
                              </span>
                            )}
                          </span>
                        </button>
                      </li>
                    );
                  })}
                  {isToday && nowIndex === items.events.length && <NowLine />}
                  {items.tasks.map((t) => (
                    <li key={t.id} className="flex items-center gap-3 px-3 py-1 text-sm">
                      <input type="checkbox" checked={t.status === "done"} onChange={() => onToggleTask(t)} aria-label={`Toggle ${t.title}`} />
                      <span className="hud-label w-[4.25rem] shrink-0 text-zinc-600">{t.due_time?.slice(0, 5) ?? "Task"}</span>
                      <span className={t.status === "done" ? "text-zinc-500 line-through" : "text-zinc-300"}>{t.title}</span>
                    </li>
                  ))}
                  {isToday && !items.events.length && !items.tasks.length && <li className="px-3 text-sm text-zinc-500">Nothing scheduled today.</li>}
                </ul>
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}

function NowLine() {
  return (
    <div className="flex items-center gap-2 py-0.5" aria-label="Now">
      <span className="hud-label text-[9px] text-[rgb(var(--accent-hi-rgb))]">Now</span>
      <span className="now-line h-px flex-1 bg-[rgb(var(--accent-hi-rgb))]" />
    </div>
  );
}
