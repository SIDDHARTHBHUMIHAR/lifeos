"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { useExperience } from "@/lib/experience";
import { type Goal, goalApi, metricLabels } from "@/lib/goals";
import { type Color, colorVar, colors } from "@/lib/tasks";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export default function GoalsPage() {
  const [goals, setGoals] = useState<Goal[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    goalApi.list().then(setGoals).catch((e: Error) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  // Every mutation returns the updated goal (with recomputed progress).
  const replace = (g: Goal) => setGoals((all) => all?.map((x) => (x.id === g.id ? g : x)) ?? null);

  const active = goals?.filter((g) => g.status === "active") ?? [];
  const closed = goals?.filter((g) => g.status !== "active") ?? [];

  return (
    <div className="flex flex-col gap-8">
      <h1 className="text-2xl font-semibold tracking-tight">Goals</h1>
      <NewGoalForm onCreated={load} />
      {error && <p className="text-sm text-red-600">{error}</p>}
      {goals?.length === 0 && <p className="text-sm text-zinc-500">No goals yet.</p>}

      <div className="grid gap-4 lg:grid-cols-2">
        {active.map((g) => (
          <GoalCard key={g.id} goal={g} onChange={replace} onRemoved={load} />
        ))}
      </div>

      {closed.length > 0 && (
        <section>
          <h2 className="text-sm font-medium text-zinc-500">Achieved & abandoned</h2>
          <div className="mt-3 grid gap-4 opacity-70 lg:grid-cols-2">
            {closed.map((g) => (
              <GoalCard key={g.id} goal={g} onChange={replace} onRemoved={load} />
            ))}
          </div>
        </section>
      )}
    </div>
  );
}

function GoalCard({ goal: g, onChange, onRemoved }: { goal: Goal; onChange: (g: Goal) => void; onRemoved: () => void }) {
  const { celebrateAt, sfx } = useExperience();
  const [milestone, setMilestone] = useState("");
  const p = g.progress;
  const pct = Math.round(p.ratio * 100);
  const valueText =
    g.kind === "milestone"
      ? `${p.value} of ${p.target} milestones`
      : g.kind === "numeric"
        ? `${fmt(p.value)} / ${fmt(p.target)} ${g.unit ?? ""}`
        : `${fmt(p.value)} / ${fmt(p.target)} ${g.metric ? metricLabels[g.metric] : ""}`;
  const window =
    g.kind === "coding"
      ? g.period === "week"
        ? "this week"
        : g.period === "month"
          ? "this month"
          : `${p.from} → ${p.to}`
      : g.target_date
        ? `by ${g.target_date}`
        : "";

  return (
    <article className="flex flex-col gap-3 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="flex items-center gap-2 font-medium">
            <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: colorVar(g.color) }} />
            <span className="truncate">{g.title}</span>
          </h3>
          <p className="mt-0.5 text-xs text-zinc-500">
            {g.kind === "coding" ? "Coding goal" : g.kind === "numeric" ? "Numeric goal" : "Milestones"}
            {window && ` · ${window}`}
            {g.status === "active" && p.days_left !== undefined && p.days_left >= 0 && ` · ${p.days_left} days left`}
            {g.status !== "active" && ` · ${g.status}`}
          </p>
        </div>
        <span className="text-2xl font-semibold tabular-nums">{pct}%</span>
      </div>

      <div
        className="h-2 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800"
        role="progressbar"
        aria-valuenow={pct}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-label={`${g.title} progress`}
      >
        <div className="h-full rounded-full" style={{ width: `${pct}%`, background: colorVar(g.color) }} />
      </div>
      <p className="text-sm text-zinc-500">{valueText}</p>

      {g.kind === "numeric" && g.status === "active" && (
        <form
          className="flex gap-2"
          onSubmit={async (e) => {
            e.preventDefault();
            const v = Number(new FormData(e.currentTarget).get("value"));
            onChange(await goalApi.update(g.id, { current_value: v }));
          }}
        >
          <input name="value" type="number" step="any" min={0} defaultValue={g.current_value} className={`${input} w-28`} aria-label="Current value" />
          <button className="rounded-lg border border-zinc-300 px-3 py-2 text-sm dark:border-zinc-700">Update</button>
        </form>
      )}

      {g.kind === "milestone" && (
        <div className="flex flex-col gap-1">
          {g.milestones.map((m) => (
            <label key={m.id} className="group flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={!!m.completed_at}
                onChange={async (e) => {
                  if (!m.completed_at) {
                    celebrateAt(e.currentTarget, "big");
                    sfx("unlock");
                  }
                  onChange(await goalApi.updateMilestone(m.id, { completed: !m.completed_at }));
                }}
                className="accent-zinc-900 dark:accent-zinc-100"
              />
              <span className={m.completed_at ? "text-zinc-500 line-through" : ""}>{m.title}</span>
              <button
                type="button"
                aria-label={`Remove ${m.title}`}
                onClick={async () => onChange(await goalApi.removeMilestone(m.id))}
                className="ml-auto text-xs text-zinc-400 opacity-0 hover:text-red-600 group-hover:opacity-100 focus:opacity-100"
              >
                ✕
              </button>
            </label>
          ))}
          {g.status === "active" && (
            <form
              onSubmit={async (e) => {
                e.preventDefault();
                if (!milestone.trim()) return;
                onChange(await goalApi.addMilestone(g.id, milestone));
                setMilestone("");
              }}
            >
              <input value={milestone} onChange={(e) => setMilestone(e.target.value)} placeholder="+ Add milestone" className={`${input} mt-1 w-full`} />
            </form>
          )}
        </div>
      )}

      <div className="mt-auto flex gap-3 pt-1 text-xs text-zinc-500">
        {g.status === "active" ? (
          <>
            <button onClick={async () => onChange(await goalApi.update(g.id, { status: "achieved" }))} className="hover:text-zinc-900 dark:hover:text-zinc-100">
              Mark achieved
            </button>
            <button onClick={async () => onChange(await goalApi.update(g.id, { status: "abandoned" }))} className="hover:text-zinc-900 dark:hover:text-zinc-100">
              Abandon
            </button>
          </>
        ) : (
          <button onClick={async () => onChange(await goalApi.update(g.id, { status: "active" }))} className="hover:text-zinc-900 dark:hover:text-zinc-100">
            Reopen
          </button>
        )}
        <button onClick={() => confirm(`Delete "${g.title}"?`) && goalApi.remove(g.id).then(onRemoved)} className="ml-auto hover:text-red-600">
          Delete
        </button>
      </div>
    </article>
  );
}

function NewGoalForm({ onCreated }: { onCreated: () => void }) {
  const [kind, setKind] = useState<Goal["kind"]>("milestone");
  const [period, setPeriod] = useState<NonNullable<Goal["period"]>>("week");
  const [color, setColor] = useState<Color>("violet");
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const f = new FormData(form);
    const body: Record<string, unknown> = { title: f.get("title"), kind, color };
    if (f.get("target_date")) body.target_date = f.get("target_date");
    if (kind !== "milestone") body.target_value = Number(f.get("target_value"));
    if (kind === "numeric") body.unit = f.get("unit");
    if (kind === "coding") {
      body.metric = f.get("metric");
      body.period = period;
      if (period === "custom") body.start_date = f.get("start_date");
    }
    setError(null);
    try {
      await goalApi.create(body);
      form.reset();
      onCreated();
    } catch (err) {
      setError(
        err instanceof ApiRequestError
          ? Object.entries((err.error.details as Record<string, string>) ?? {})
              .map(([k, v]) => `${k.replace("_", " ")} ${v}`)
              .join("; ") || err.error.message
          : "Could not create",
      );
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex flex-wrap gap-2">
        <input name="title" required placeholder="New goal, e.g. Land a backend role" className={`${input} min-w-0 flex-1`} />
        <select value={kind} onChange={(e) => setKind(e.target.value as Goal["kind"])} className={input} aria-label="Goal type">
          <option value="milestone">Milestones</option>
          <option value="numeric">Number target</option>
          <option value="coding">Coding goal</option>
        </select>
        <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      <div className="flex flex-wrap items-center gap-2 text-sm">
        {kind === "numeric" && (
          <>
            <input name="target_value" type="number" step="any" min={0} required placeholder="Target" className={`${input} w-28`} />
            <input name="unit" placeholder="Unit, e.g. books" className={`${input} w-36`} />
          </>
        )}
        {kind === "coding" && (
          <>
            <input name="target_value" type="number" min={1} required placeholder="Target" className={`${input} w-24`} />
            <select name="metric" className={input} aria-label="Metric" defaultValue="problems_solved">
              {Object.entries(metricLabels).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
            <select value={period} onChange={(e) => setPeriod(e.target.value as typeof period)} className={input} aria-label="Period">
              <option value="week">per week</option>
              <option value="month">per month</option>
              <option value="custom">between dates</option>
            </select>
            {period === "custom" && <input name="start_date" type="date" required className={input} aria-label="Start date" />}
          </>
        )}
        {(kind !== "coding" || period === "custom") && (
          <label className="flex items-center gap-1 text-zinc-500">
            {kind === "coding" ? "to" : "by"}
            <input name="target_date" type="date" required={kind === "coding"} className={input} aria-label="Target date" />
          </label>
        )}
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
      {kind === "coding" && <p className="text-xs text-zinc-500">Measured automatically from your GitHub and LeetCode activity.</p>}
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}

const fmt = (n: number) => (Number.isInteger(n) ? String(n) : n.toFixed(1));
