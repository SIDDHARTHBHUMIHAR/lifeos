"use client";

import { useCallback, useEffect, useState } from "react";
import { ActivityRings } from "@/components/fitness/activity-rings";
import { TrainingWeek } from "@/components/fitness/training-week";
import { SkillPanel } from "@/components/experience/skill-panel";
import { Flame } from "@/components/experience/viz";
import { IphoneSetup } from "@/components/fitness/iphone-setup";
import { MiniBars } from "@/components/insights/mini-bars";
import { ApiRequestError } from "@/lib/api";
import { type Goals, type MetricKey, type Summary, fitnessApi, formatMetric } from "@/lib/fitness";
import { timeAgo } from "@/lib/format";

const ranges = [7, 30, 90] as const;

// Ring colours: bright, distinct on the dark surface; values are always printed next to them.
const ringColor = { move: "#ff3b5c", exercise: "#4ade80", stand: "#fbbf24" };

const tiles: MetricKey[] = ["distance_km", "flights", "sleep_hours", "resting_hr", "weight_kg"];

const charts: { key: MetricKey; title: string; color: string }[] = [
  { key: "steps", title: "Steps", color: "#4ade80" },
  { key: "active_kcal", title: "Active energy", color: ringColor.move },
  { key: "exercise_min", title: "Exercise", color: "var(--cat-aqua)" },
  { key: "sleep_hours", title: "Sleep", color: "var(--cat-violet)" },
];

export default function FitnessPage() {
  const [days, setDays] = useState<(typeof ranges)[number]>(30);
  const [data, setData] = useState<Summary | null>(null);
  const [setup, setSetup] = useState(false);


  const load = useCallback(() => {
    fitnessApi
      .summary(days)
      .then((s) => {
        setData(s);
        if (!s.last_import) setSetup(true);
      })
      .catch(() => {});
  }, [days]);
  useEffect(load, [load]);

  if (!data) return <p className="shimmer text-sm">Loading your activity…</p>;
  const t = data.today;
  const stepRatio = Math.min(1, (t?.steps ?? 0) / data.goals.steps);
  // Label every day for a week; every 5th / 15th day for longer ranges, so labels never crowd.
  const every = data.days.length <= 7 ? 1 : data.days.length <= 31 ? 5 : 15;
  const labels = data.days.map((d, i) => (i % every === 0 || i === data.days.length - 1 ? d.day.slice(8) : ""));

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Fitness</h1>
          <p className="mt-1 text-sm text-zinc-500">
            From Apple Health on your iPhone. {data.last_import ? `Updated ${timeAgo(data.last_import)}.` : "Not connected yet."}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="flex rounded-lg border border-zinc-300 p-0.5 text-sm dark:border-zinc-700" role="group" aria-label="Period">
            {ranges.map((r) => (
              <button
                key={r}
                onClick={() => setDays(r)}
                aria-pressed={days === r}
                className={`rounded-md px-3 py-1 ${days === r ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : "text-zinc-500"}`}
              >
                {r} days
              </button>
            ))}
          </div>
          <button onClick={() => setSetup((s) => !s)} aria-expanded={setup} className="rounded-lg border border-zinc-300 px-3 py-1.5 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
            iPhone setup
          </button>
        </div>
      </div>

      <div className="grid gap-4 lg:grid-cols-[1.3fr_1fr]">
        <section className="rounded-xl border border-zinc-200 p-5 dark:border-zinc-800" aria-label="Today's rings">
          <p className="mb-4 text-sm text-zinc-500">Today</p>
          <ActivityRings
            rings={[
              { label: "Move", value: t?.active_kcal, goal: data.goals.active_kcal, unit: "kcal", color: ringColor.move },
              { label: "Exercise", value: t?.exercise_min, goal: data.goals.exercise_min, unit: "min", color: ringColor.exercise },
              { label: "Stand", value: t?.stand_hours, goal: data.goals.stand_hours, unit: "h", color: ringColor.stand },
            ]}
          />
        </section>
        <section className="flex flex-col justify-between rounded-xl border border-zinc-200 p-5 dark:border-zinc-800" aria-label="Steps today">
          <div>
            <p className="text-sm text-zinc-500">Steps today</p>
            <p className="mt-1 text-4xl font-semibold tabular-nums">{formatMetric("steps", t?.steps)}</p>
            <p className="mt-1 text-sm text-zinc-500">
              of {data.goals.steps.toLocaleString()} · 7-day average {formatMetric("steps", data.averages.steps)}
            </p>
          </div>
          <div className="mt-5">
            <div className="h-2.5 overflow-hidden rounded-full bg-zinc-800">
              <div
                className="h-full rounded-full transition-[width] duration-[1400ms] ease-out"
                style={{ width: `${stepRatio * 100}%`, background: "linear-gradient(90deg, rgb(var(--accent-deep-rgb)), rgb(var(--accent-rgb)), rgb(var(--accent-hi-rgb)))", boxShadow: "0 0 12px rgb(var(--accent-rgb))" }}
              />
            </div>
            <p className="mt-3 text-sm">
              {data.step_streak > 0 ? (
                <span className="flex items-center gap-2">
                  <Flame heat={Math.min(1, data.step_streak / 14)} size={24} />
                  <span className="font-medium">{data.step_streak}-day streak</span> <span className="text-zinc-500">at your step goal</span>
                </span>
              ) : (
                <span className="text-zinc-500">Reach your step goal to start a streak.</span>
              )}
            </p>
          </div>
        </section>
      </div>

      {data.last_import && <TrainingWeek days={data.days} goals={data.goals} colors={ringColor} />}

      <SkillPanel skill="vitality" />

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        {tiles.map((k) => {
          const m = data.metrics.find((x) => x.key === k);
          return (
            <div key={k} className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
              <p className="text-xs text-zinc-500">{m?.label}</p>
              <p className="mt-1 text-lg font-semibold tabular-nums">{formatMetric(k, t?.[k])}</p>
              <p className="text-xs text-zinc-500">avg {formatMetric(k, data.averages[k])}</p>
            </div>
          );
        })}
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        {charts.map((c) => (
          <MiniBars
            key={c.key}
            title={c.title}
            labels={labels}
            values={data.days.map((d) => d[c.key] ?? null)}
            color={c.color}
            format={(v) => formatMetric(c.key, v)}
            note={`avg ${formatMetric(c.key, data.averages[c.key])} (7 days)`}
          />
        ))}
      </div>

      <GoalsEditor goals={data.goals} onSaved={load} />
      {setup && <IphoneSetup lastImport={data.last_import} />}
    </div>
  );
}

function GoalsEditor({ goals, onSaved }: { goals: Goals; onSaved: () => void }) {
  const [g, setG] = useState(goals);
  const [msg, setMsg] = useState<string | null>(null);
  const fields: [keyof Goals, string][] = [
    ["steps", "Steps"],
    ["active_kcal", "Move (kcal)"],
    ["exercise_min", "Exercise (min)"],
    ["stand_hours", "Stand (hours)"],
    ["sleep_hours", "Sleep (hours)"],
  ];
  async function save() {
    try {
      await fitnessApi.setGoals(g);
      setMsg("Saved");
      onSaved();
    } catch (e) {
      setMsg(e instanceof ApiRequestError ? Object.values((e.error.details as Record<string, string>) ?? {})[0] ?? e.error.message : "couldn't save");
    }
  }
  return (
    <details className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <summary className="cursor-pointer text-sm font-medium">Daily goals</summary>
      <div className="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-5">
        {fields.map(([k, label]) => (
          <label key={k} className="flex flex-col gap-1 text-xs text-zinc-500">
            {label}
            <input
              type="number"
              inputMode="decimal"
              value={g[k]}
              onChange={(e) => setG({ ...g, [k]: Number(e.target.value) })}
              className="rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm text-zinc-100 outline-none dark:border-zinc-700"
            />
          </label>
        ))}
      </div>
      <div className="mt-3 flex items-center gap-3">
        <button onClick={save} className="rounded-lg bg-zinc-900 px-3 py-1.5 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
          Save goals
        </button>
        {msg && <span className="text-sm text-zinc-500">{msg}</span>}
      </div>
    </details>
  );
}

