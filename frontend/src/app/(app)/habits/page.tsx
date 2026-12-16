"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { Flame, ProgressRing } from "@/components/experience/viz";
import { useExperience } from "@/lib/experience";
import { type Habit, habitApi } from "@/lib/habits";
import { type Color, colorVar, colors, onColor, todayIn, weekdayNames } from "@/lib/tasks";

// Apple Health numbers a habit can complete itself from (see Fitness), with a sensible default.
const healthMetrics = [
  { key: "steps", label: "Steps", unit: "steps", target: 8000 },
  { key: "exercise_min", label: "Exercise", unit: "min", target: 30 },
  { key: "active_kcal", label: "Active energy", unit: "kcal", target: 500 },
  { key: "distance_km", label: "Distance", unit: "km", target: 5 },
  { key: "flights", label: "Flights climbed", unit: "floors", target: 10 },
  { key: "stand_hours", label: "Stand", unit: "hours", target: 12 },
  { key: "sleep_hours", label: "Sleep", unit: "hours", target: 7 },
];

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

// Streak milestones: each one is a badge on the habit once its best streak reaches it.
const MILESTONES = [3, 7, 14, 30, 100];

export default function HabitsPage() {
  const { user } = useAuth();
  const { celebrate, sfx } = useExperience();
  const today = todayIn(user?.profile?.timezone);
  const [habits, setHabits] = useState<Habit[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    habitApi.list().then(setHabits).catch((e: Error) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  // Optimistic toggle: update the strip immediately, then take the server's recomputed stats.
  async function toggle(h: Habit, day: string) {
    const done = !h.recent_logs.includes(day);
    setHabits((all) =>
      all?.map((x) => (x.id === h.id ? { ...x, recent_logs: done ? [...x.recent_logs, day] : x.recent_logs.filter((d) => d !== day) } : x)) ?? null,
    );
    try {
      const updated = await habitApi.setDone(h.id, day, done);
      setHabits((all) => all?.map((x) => (x.id === h.id ? updated : x)) ?? null);
      // Clearing the last open challenge of the day earns the big celebration.
      const dueNow = (habits ?? []).map((x) => (x.id === h.id ? updated : x)).filter((x) => x.stats.scheduled_today);
      if (done && day === today && dueNow.length > 0 && dueNow.every((x) => x.stats.done_today)) {
        setTimeout(() => {
          celebrate(innerWidth / 2, innerHeight / 3, "big");
          sfx("unlock");
        }, 250);
      }
    } catch {
      load();
    }
  }

  const due = habits?.filter((h) => h.stats.scheduled_today) ?? [];
  const doneCount = due.filter((h) => h.stats.done_today).length;

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Habits</h1>
          {habits && habits.length > 0 && (
            <p className="mt-1 text-sm text-zinc-500">
              {due.length > 0 && doneCount === due.length ? "Every challenge cleared today. The flame lives on." : `${doneCount} of ${due.length} done today`}
            </p>
          )}
        </div>
        {due.length > 0 && (
          <div className="flex items-center gap-3">
            <div className="text-right">
              <p className="hud-label text-zinc-500">Today&apos;s challenges</p>
              <p className="font-display text-2xl font-semibold tabular-nums">
                {doneCount}
                <span className="text-zinc-600">/{due.length}</span>
              </p>
            </div>
            <ProgressRing ratio={doneCount / due.length} size={64} stroke={6} label={`${doneCount} of ${due.length} challenges done today`}>
              {doneCount === due.length ? <Flame heat={1} size={26} /> : <span className="font-display text-sm font-semibold">{Math.round((doneCount / due.length) * 100)}%</span>}
            </ProgressRing>
          </div>
        )}
      </div>

      <NewHabitForm onCreated={load} />
      {error && <p className="text-sm text-red-600">{error}</p>}
      {habits?.length === 0 && <p className="text-sm text-zinc-500">No habits yet. Add your first one above.</p>}

      <ul className="flex flex-col divide-y divide-zinc-100 dark:divide-zinc-900">
        {habits?.map((h) => (
          <HabitRow key={h.id} habit={h} today={today} onToggle={toggle} onChanged={load} />
        ))}
      </ul>
    </div>
  );
}

function HabitRow({ habit: h, today, onToggle, onChanged }: { habit: Habit; today: string; onToggle: (h: Habit, day: string) => void; onChanged: () => void }) {
  const { celebrateAt, sfx } = useExperience();
  const days = lastDays(today, 7);
  const scheduleText =
    h.schedule === "daily"
      ? "Every day"
      : h.schedule === "weekdays"
        ? h.weekdays.map((d) => weekdayNames[d]).join(", ")
        : `${h.target_per_week}× per week · ${h.stats.this_week}/${h.target_per_week} this week`;
  const streak = h.stats.current_streak;
  const auto = h.health_metric ? healthMetrics.find((m) => m.key === h.health_metric) : null;

  return (
    <li className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center">
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 font-medium">
          <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: colorVar(h.color) }} />
          <span className="truncate">{h.name}</span>
          {streak > 0 && (
            <span className="flex items-center gap-0.5 text-sm" title={`${streak}-${h.stats.streak_unit} streak`}>
              <Flame heat={Math.min(1, streak / 30)} size={18} />
              <span className="font-display font-semibold tabular-nums text-[rgb(var(--accent-hi-rgb))]">{streak}</span>
            </span>
          )}
        </div>
        <div className="mt-1.5 flex gap-1" aria-label={`Streak badges: best ${h.stats.longest_streak}`}>
          {MILESTONES.map((m) => {
            const got = h.stats.longest_streak >= m;
            return (
              <span
                key={m}
                title={got ? `Unlocked: a ${m}-${h.stats.streak_unit} streak` : `Locked: reach a ${m}-${h.stats.streak_unit} streak`}
                className={`hud-label border px-1.5 py-0.5 text-[9px] ${got ? "border-[rgb(var(--accent-rgb)/0.5)] bg-[rgb(var(--accent-rgb)/0.12)] text-[rgb(var(--accent-hi-rgb))]" : "border-white/[0.06] text-zinc-700"}`}
              >
                {m}
              </span>
            );
          })}
        </div>
        <div className="mt-0.5 text-xs text-zinc-500">
          {auto && (
            <span className="mr-1 text-emerald-400" title="Ticked off automatically from Apple Health">
              ⚡ {auto.label} ≥ {h.health_target?.toLocaleString()} {auto.unit} ·
            </span>
          )}
          {scheduleText} · {streak > 0 ? `${streak}-${h.stats.streak_unit} streak` : "no streak yet"} · best {h.stats.longest_streak} · {Math.round(h.stats.completion_30d * 100)}% last 30 days
        </div>
      </div>

      <div className="flex items-center gap-1" role="group" aria-label={`${h.name}, last 7 days`}>
        {days.map((d) => {
          const done = h.recent_logs.includes(d.iso);
          const scheduled = h.schedule !== "weekdays" || h.weekdays.includes(d.weekday);
          return (
            <button
              key={d.iso}
              onClick={(e) => {
                if (!done) {
                  celebrateAt(e.currentTarget, "flame");
                  sfx("complete");
                }
                onToggle(h, d.iso);
              }}
              aria-pressed={done}
              aria-label={`${d.label}${done ? ", done" : ""}`}
              title={d.label}
              className={`flex h-9 w-9 flex-col items-center justify-center rounded-lg border text-[10px] leading-tight ${
                done ? "check-pop border-transparent" : "border-zinc-200 dark:border-zinc-800"
              } ${!scheduled && !done ? "opacity-40" : ""} ${d.iso === today ? "ring-2 ring-zinc-900 ring-offset-1 dark:ring-zinc-100 dark:ring-offset-zinc-950" : ""}`}
              style={done ? { background: colorVar(h.color), color: onColor(h.color) } : undefined}
            >
              <span>{weekdayNames[d.weekday][0]}</span>
              <span className="font-medium">{d.day}</span>
            </button>
          );
        })}
      </div>

      <div className="flex gap-3 text-xs text-zinc-500 sm:w-28 sm:justify-end">
        <button onClick={() => habitApi.update(h.id, { archived: true }).then(onChanged)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
          Archive
        </button>
        <button
          onClick={() => confirm(`Delete "${h.name}" and its history?`) && habitApi.remove(h.id).then(onChanged)}
          className="hover:text-red-600"
        >
          Delete
        </button>
      </div>
    </li>
  );
}

function NewHabitForm({ onCreated }: { onCreated: () => void }) {
  const [name, setName] = useState("");
  const [schedule, setSchedule] = useState<Habit["schedule"]>("daily");
  const [weekdays, setWeekdays] = useState<number[]>([1, 3, 5]);
  const [target, setTarget] = useState(3);
  const [color, setColor] = useState<Color>("aqua");
  const [healthMetric, setHealthMetric] = useState("");
  const [healthTarget, setHealthTarget] = useState(8000);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await habitApi.create({
        name,
        color,
        schedule,
        ...(schedule === "weekdays" ? { weekdays } : {}),
        ...(schedule === "weekly" ? { target_per_week: target } : {}),
        ...(healthMetric ? { health_metric: healthMetric, health_target: healthTarget } : {}),
      });
      setName("");
      onCreated();
    } catch (err) {
      setError(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not create");
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex flex-wrap gap-2">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="New habit, e.g. Read 20 pages" required className={`${input} min-w-0 flex-1`} />
        <select value={schedule} onChange={(e) => setSchedule(e.target.value as Habit["schedule"])} className={input} aria-label="Schedule">
          <option value="daily">Every day</option>
          <option value="weekdays">On specific days</option>
          <option value="weekly">Times per week</option>
        </select>
        {schedule === "weekly" && (
          <label className="flex items-center gap-1 text-sm text-zinc-500">
            <input type="number" min={1} max={7} value={target} onChange={(e) => setTarget(Number(e.target.value))} className={`${input} w-16`} />× / week
          </label>
        )}
        <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        {schedule === "weekdays" && (
          <div className="flex gap-1" role="group" aria-label="Days">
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
        <label className="flex items-center gap-2 text-sm text-zinc-500">
          Done automatically when
          <select
            value={healthMetric}
            onChange={(e) => {
              setHealthMetric(e.target.value);
              setHealthTarget(healthMetrics.find((m) => m.key === e.target.value)?.target ?? 1);
            }}
            className={input}
            aria-label="Complete from Apple Health"
          >
            <option value="">— (I tick it myself)</option>
            {healthMetrics.map((m) => (
              <option key={m.key} value={m.key}>
                {m.label}
              </option>
            ))}
          </select>
          {healthMetric && (
            <>
              ≥
              <input type="number" min={0} step="any" value={healthTarget} onChange={(e) => setHealthTarget(Number(e.target.value))} className={`${input} w-24`} aria-label="Target" />
              {healthMetrics.find((m) => m.key === healthMetric)?.unit}
            </>
          )}
        </label>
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
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}

function lastDays(today: string, n: number) {
  const end = new Date(today + "T00:00:00Z");
  return Array.from({ length: n }, (_, i) => {
    const d = new Date(end);
    d.setUTCDate(end.getUTCDate() - (n - 1 - i));
    return {
      iso: d.toISOString().slice(0, 10),
      day: d.getUTCDate(),
      weekday: d.getUTCDay(),
      label: d.toLocaleDateString(undefined, { weekday: "long", month: "short", day: "numeric", timeZone: "UTC" }),
    };
  });
}
