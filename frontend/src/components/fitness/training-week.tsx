"use client";

// The training week: the last seven days, each with its own mini activity rings and a steps
// bar. Pick a day to see its numbers.

import { useState } from "react";
import { type Day, type Goals, formatMetric } from "@/lib/fitness";

type Ring = { key: "active_kcal" | "exercise_min" | "stand_hours"; color: string; goal: number };

function MiniRings({ day, rings, size = 44 }: { day: Day; rings: Ring[]; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 44 44" className="-rotate-90" aria-hidden>
      {rings.map((r, i) => {
        const radius = 19 - i * 6;
        const c = 2 * Math.PI * radius;
        const ratio = Math.min(1, (day[r.key] ?? 0) / r.goal);
        return (
          <g key={r.key}>
            <circle cx="22" cy="22" r={radius} fill="none" stroke={r.color} strokeOpacity={0.15} strokeWidth={4.5} />
            <circle
              cx="22"
              cy="22"
              r={radius}
              fill="none"
              stroke={r.color}
              strokeWidth={4.5}
              strokeLinecap="round"
              strokeDasharray={c}
              strokeDashoffset={c * (1 - ratio)}
              style={{ transition: "stroke-dashoffset 1s cubic-bezier(0.22,1,0.36,1)" }}
            />
          </g>
        );
      })}
    </svg>
  );
}

export function TrainingWeek({ days, goals, colors }: { days: Day[]; goals: Goals; colors: { move: string; exercise: string; stand: string } }) {
  const week = days.slice(-7);
  const [sel, setSel] = useState(week.length - 1);
  const rings: Ring[] = [
    { key: "active_kcal", color: colors.move, goal: goals.active_kcal },
    { key: "exercise_min", color: colors.exercise, goal: goals.exercise_min },
    { key: "stand_hours", color: colors.stand, goal: goals.stand_hours },
  ];
  const maxSteps = Math.max(goals.steps, ...week.map((d) => d.steps ?? 0));
  const day = week[sel];
  if (!day) return null;
  const closed = rings.filter((r) => (day[r.key] ?? 0) >= r.goal).length;
  return (
    <section className="rounded-xl border border-zinc-200 p-5 dark:border-zinc-800" aria-labelledby="week-title">
      <div className="flex items-center justify-between gap-2">
        <h2 id="week-title" className="hud-label text-zinc-400">
          Training week
        </h2>
        <span className="hud-label text-zinc-600">Pick a day</span>
      </div>
      <div className="mt-4 grid grid-cols-7 gap-1" role="tablist" aria-label="Last 7 days">
        {week.map((d, i) => {
          const date = new Date(d.day + "T00:00:00Z");
          const hitSteps = (d.steps ?? 0) >= goals.steps;
          return (
            <button
              key={d.day}
              role="tab"
              aria-selected={sel === i}
              onClick={() => setSel(i)}
              aria-label={`${date.toLocaleDateString(undefined, { weekday: "long", timeZone: "UTC" })}: ${formatMetric("steps", d.steps)} steps`}
              className={`flex flex-col items-center gap-2 px-0.5 py-2 transition-colors ${sel === i ? "bg-white/[0.06]" : "hover:bg-white/[0.03]"}`}
            >
              <span className={`hud-label text-[9px] ${i === week.length - 1 ? "text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-500"}`}>
                {i === week.length - 1 ? "Today" : date.toLocaleDateString(undefined, { weekday: "short", timeZone: "UTC" })}
              </span>
              <MiniRings day={d} rings={rings} size={40} />
              <span className="flex h-12 w-2 items-end bg-white/[0.05]" aria-hidden>
                <span
                  className="xp-fill block w-full origin-bottom"
                  style={{
                    height: `${((d.steps ?? 0) / maxSteps) * 100}%`,
                    animationName: "grow-up",
                    animationDelay: `${i * 60}ms`,
                    background: hitSteps ? "rgb(var(--accent-hi-rgb))" : "rgb(var(--accent-rgb) / 0.5)",
                    boxShadow: hitSteps ? "0 0 8px rgb(var(--accent-hi-rgb))" : "none",
                  }}
                />
              </span>
            </button>
          );
        })}
      </div>
      <div key={day.day} className="toast-in mt-4 grid grid-cols-2 gap-3 border-t border-white/[0.06] pt-4 sm:grid-cols-4">
        <Stat label="Steps" value={formatMetric("steps", day.steps)} hit={(day.steps ?? 0) >= goals.steps} />
        <Stat label="Move" value={formatMetric("active_kcal", day.active_kcal)} hit={(day.active_kcal ?? 0) >= goals.active_kcal} color={colors.move} />
        <Stat label="Exercise" value={formatMetric("exercise_min", day.exercise_min)} hit={(day.exercise_min ?? 0) >= goals.exercise_min} color={colors.exercise} />
        <Stat label="Stand" value={formatMetric("stand_hours", day.stand_hours)} hit={(day.stand_hours ?? 0) >= goals.stand_hours} color={colors.stand} />
      </div>
      <p className="mt-3 text-xs text-zinc-500">
        {closed === 3 ? "All three rings closed. A full training day." : closed > 0 ? `${closed} of 3 rings closed.` : "No rings closed on this day."}
      </p>
    </section>
  );
}

function Stat({ label, value, hit, color }: { label: string; value: string; hit: boolean; color?: string }) {
  return (
    <div>
      <p className="hud-label flex items-center gap-1.5 text-zinc-500">
        {color && <span className="h-2 w-2 rounded-full" style={{ background: color }} />}
        {label}
        {hit && <span className="text-[rgb(var(--accent-hi-rgb))]">✓</span>}
      </p>
      <p className="font-display mt-0.5 text-lg font-semibold tabular-nums">{value}</p>
    </div>
  );
}
