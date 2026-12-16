"use client";

import { useEffect, useState } from "react";
import { Reveal, Scramble } from "@/components/experience/viz";
import { MiniBars } from "@/components/insights/mini-bars";
import { type GoalForecast, type Insights, type MetricKey, insightsApi, metricColor } from "@/lib/insights";

const ranges = [30, 90, 180, 365];
const weekdays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

const labels: Record<MetricKey, string> = {
  tasks_done: "Tasks completed",
  habit_rate: "Habit completion",
  coding: "Coding activity",
  spending: "Spending",
  notes: "Notes written",
  steps: "Steps",
};

const statusStyle: Record<GoalForecast["status"], { label: string; icon: string; tone: string }> = {
  done: { label: "Done", icon: "✓", tone: "text-emerald-700 dark:text-emerald-400" },
  on_track: { label: "On track", icon: "●", tone: "text-emerald-700 dark:text-emerald-400" },
  at_risk: { label: "At risk", icon: "▲", tone: "text-amber-700 dark:text-amber-400" },
  behind: { label: "Behind", icon: "■", tone: "text-red-700 dark:text-red-400" },
  not_started: { label: "Not started", icon: "○", tone: "text-zinc-500" },
  no_deadline: { label: "No deadline", icon: "–", tone: "text-zinc-500" },
};

const fullWeekdays = ["Mondays", "Tuesdays", "Wednesdays", "Thursdays", "Fridays", "Saturdays", "Sundays"];

type Intel = { tag: string; tone: string; text: string; signal?: number };

// The briefing: the most telling things in the data, one sentence each.
function briefing(data: Insights, fmt: Record<MetricKey, (v: number) => string>): Intel[] {
  const out: Intel[] = [];
  const strongest = [...data.correlations].sort((a, b) => Math.abs(b.r) - Math.abs(a.r))[0];
  if (strongest) out.push({ tag: "Strongest signal", tone: "#ff4d4d", text: strongest.summary, signal: Math.abs(strongest.r) });
  const threat = data.goals.find((g) => g.status === "behind") ?? data.goals.find((g) => g.status === "at_risk");
  if (threat) out.push({ tag: "Objective at risk", tone: "#fbbf24", text: `${threat.title}: ${threat.summary}` });
  for (const s of data.series) {
    if (out.length >= 5) break;
    if (s.key === "spending" || !s.mean) continue;
    const w = data.weekdays[s.key];
    const best = w.reduce<number>((bi, v, i) => ((v ?? -1) > (w[bi] ?? -1) ? i : bi), 0);
    if (!w[best]) continue;
    out.push({ tag: "Pattern", tone: "#ff8a5c", text: `${labels[s.key]} peak on ${fullWeekdays[best]}: ${fmt[s.key](w[best]!)} on average.` });
  }
  const spend = data.weekdays.spending;
  const heavy = spend.reduce<number>((bi, v, i) => ((v ?? -1) > (spend[bi] ?? -1) ? i : bi), 0);
  if (spend[heavy]) out.push({ tag: "Treasury", tone: "#eab308", text: `You spend the most on ${fullWeekdays[heavy]}: ${fmt.spending(spend[heavy]!)} a day on average.` });
  const onTrack = data.goals.filter((g) => g.status === "on_track" || g.status === "done").length;
  if (data.goals.length) out.push({ tag: "Objectives", tone: "#4ade80", text: `${onTrack} of ${data.goals.length} goals are on track or done.` });
  out.push({ tag: "Activity", tone: "rgb(var(--accent-hi-rgb))", text: `Active on ${data.active_days} of the last ${data.days.length} days.` });
  return out.slice(0, 6);
}

/** Five bars, like a phone's signal meter: how strong a correlation is. */
function Signal({ r }: { r: number }) {
  const lit = Math.round(Math.min(1, Math.abs(r)) * 5);
  return (
    <span className="flex items-end gap-[2px]" aria-label={`Signal strength ${lit} of 5`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <span key={i} className="w-[3px]" style={{ height: 3 + i * 2.5, background: i <= lit ? "rgb(var(--accent-hi-rgb))" : "rgb(255 255 255 / 0.1)", boxShadow: i <= lit ? "0 0 6px rgb(var(--accent-rgb))" : "none" }} />
      ))}
    </span>
  );
}

export default function InsightsPage() {
  const [days, setDays] = useState(90);
  const [data, setData] = useState<Insights | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    insightsApi
      .get(days)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e: Error) => setError(e.message));
  }, [days]);

  const money = (v: number) =>
    new Intl.NumberFormat(undefined, { style: "currency", currency: data?.currency ?? "INR", maximumFractionDigits: 0 }).format(v);
  const fmt: Record<MetricKey, (v: number) => string> = {
    tasks_done: (v) => (Number.isInteger(v) ? String(v) : v.toFixed(1)),
    habit_rate: (v) => `${Math.round(v * 100)}%`,
    coding: (v) => (Number.isInteger(v) ? String(v) : v.toFixed(1)),
    spending: money,
    notes: (v) => (Number.isInteger(v) ? String(v) : v.toFixed(1)),
    steps: (v) => Math.round(v).toLocaleString(),
  };

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Insights</h1>
          <p className="mt-1 text-sm text-zinc-500">How the parts of your life move together. Computed from your own data on this server.</p>
        </div>
        <div className="flex rounded-lg border border-zinc-300 p-0.5 text-sm dark:border-zinc-700" role="group" aria-label="Period">
          {ranges.map((r) => (
            <button
              key={r}
              onClick={() => setDays(r)}
              aria-pressed={days === r}
              className={`rounded-md px-3 py-1 ${days === r ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : "text-zinc-600 dark:text-zinc-400"}`}
            >
              {r === 365 ? "1 year" : `${r} days`}
            </button>
          ))}
        </div>
      </div>

      {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
      {!data && !error && <p className="text-sm text-zinc-500">Loading…</p>}

      {data && (
        <>
          {!data.enough_data && (
            <p className="rounded-lg bg-zinc-100 px-4 py-3 text-sm text-zinc-600 dark:bg-zinc-900 dark:text-zinc-400">
              Connections appear once there are about two weeks of activity in this period ({data.active_days} of 14 days so far). Keep using
              LifeOS, or pick a longer period.
            </p>
          )}

          <section aria-labelledby="briefing">
            <h2 id="briefing" className="hud-label text-zinc-400">
              Intel briefing · last {data.days.length} days
            </h2>
            <ul className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {briefing(data, fmt).map((b, i) => (
                <Reveal as="li" key={b.tag + i} delay={i * 90} className="border border-white/[0.07] bg-black/25 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="hud-label flex items-center gap-1.5" style={{ color: b.tone }}>
                      <span className="lamp" style={{ width: 6, height: 6 }} />
                      {b.tag}
                    </span>
                    {b.signal !== undefined && <Signal r={b.signal} />}
                  </div>
                  <p className="mt-2 text-sm leading-relaxed text-zinc-200">
                    <Scramble text={b.text} ms={700 + b.text.length * 6} />
                  </p>
                </Reveal>
              ))}
            </ul>
          </section>

          <section aria-labelledby="connections">
            <h2 id="connections" className="text-lg font-semibold tracking-tight">
              Connections
            </h2>
            <p className="mt-1 text-sm text-zinc-500">Things that tend to happen on the same days. Correlation, not proof of cause.</p>
            {data.enough_data && data.correlations.length === 0 && (
              <p className="mt-3 text-sm text-zinc-500">No clear connections in this period: your areas vary independently.</p>
            )}
            <div className="mt-3 grid gap-3 md:grid-cols-2">
              {data.correlations.map((c) => {
                const [a, b] = c.pair;
                const top = Math.max(c.with_a, c.without_a, 0.0001);
                return (
                  <div key={a + b} className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
                    <div className="flex items-center gap-2 text-xs text-zinc-500">
                      <Signal r={c.r} />
                      <span className="shrink-0 whitespace-nowrap rounded-full border border-zinc-200 px-2 py-0.5 dark:border-zinc-700">
                        {c.strength} · r = {c.r.toFixed(2)}
                      </span>
                      <span>
                        {labels[a]} ↔ {labels[b]}
                      </span>
                    </div>
                    <p className="mt-2 text-sm">{c.summary}</p>
                    <div className="mt-3 flex flex-col gap-1.5 text-xs" aria-hidden>
                      {[
                        { label: a === "habit_rate" ? "Most habits kept" : `With ${labels[a].toLowerCase()}`, v: c.with_a, on: true },
                        { label: "Other days", v: c.without_a, on: false },
                      ].map((row) => (
                        <div key={row.label} className="flex items-center gap-2">
                          <span className="w-32 shrink-0 truncate text-zinc-500">{row.label}</span>
                          <div className="h-2.5 flex-1 rounded-r-[4px] bg-[var(--viz-empty)]">
                            <div
                              className="xp-fill h-full rounded-r-[4px]"
                              style={{ width: `${Math.max(2, (row.v / top) * 100)}%`, background: metricColor[b], opacity: row.on ? 1 : 0.4 }}
                            />
                          </div>
                          <span className="w-20 shrink-0 text-right tabular-nums">{fmt[b](row.v)}</span>
                        </div>
                      ))}
                    </div>
                  </div>
                );
              })}
            </div>
          </section>

          <section aria-labelledby="rhythm">
            <h2 id="rhythm" className="text-lg font-semibold tracking-tight">
              Your week
            </h2>
            <p className="mt-1 text-sm text-zinc-500">Average per weekday over the last {data.days.length} days.</p>
            <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {data.series.map((s) => {
                const w = data.weekdays[s.key];
                const best = w.reduce<number>((bi, v, i) => ((v ?? -1) > (w[bi] ?? -1) ? i : bi), 0);
                const any = w.some((v) => v);
                return (
                  <MiniBars
                    key={s.key}
                    title={labels[s.key]}
                    labels={weekdays}
                    values={w}
                    color={metricColor[s.key]}
                    format={fmt[s.key]}
                    highlight={any ? best : undefined}
                    note={any ? `${s.key === "spending" ? "Heaviest" : "Best"}: ${weekdays[best]}` : "No data yet"}
                  />
                );
              })}
            </div>
          </section>

          <section aria-labelledby="months">
            <h2 id="months" className="text-lg font-semibold tracking-tight">
              Last 12 months
            </h2>
            <div className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {(
                [
                  ["tasks_done", "Tasks completed", (m) => m.tasks_done],
                  ["habit_rate", "Habit completion", (m) => m.habit_rate],
                  ["coding", "Days with coding", (m) => m.coding_days],
                  ["spending", "Spending", (m) => m.spent],
                  ["notes", "Notes written", (m) => m.notes],
                ] as [MetricKey, string, (m: Insights["months"][number]) => number | null][]
              ).map(([key, title, pick]) => {
                const values = data.months.map(pick);
                return (
                  <MiniBars
                    key={key}
                    title={title}
                    labels={data.months.map((m) => new Date(m.month + "-01T00:00:00Z").toLocaleDateString(undefined, { month: "short", timeZone: "UTC" }))}
                    values={values}
                    color={metricColor[key]}
                    format={key === "coding" ? (v) => `${v} days` : fmt[key]}
                    note="last bar: this month so far"
                  />
                );
              })}
            </div>
          </section>

          <section aria-labelledby="goals">
            <h2 id="goals" className="text-lg font-semibold tracking-tight">
              Goal forecasts
            </h2>
            <p className="mt-1 text-sm text-zinc-500">Your progress against a steady pace to each deadline.</p>
            {data.goals.length === 0 && <p className="mt-3 text-sm text-zinc-500">No active goals.</p>}
            <ul className="mt-3 flex flex-col gap-3">
              {data.goals.map((g) => {
                const st = statusStyle[g.status];
                return (
                  <li key={g.id} className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
                    <div className="flex flex-wrap items-baseline justify-between gap-2">
                      <span className="font-medium">{g.title}</span>
                      <span className={`text-sm ${st.tone}`}>
                        <span aria-hidden>{st.icon}</span> {st.label}
                      </span>
                    </div>
                    <div className="relative mt-3 h-2.5 rounded-full bg-[var(--viz-empty)]" role="img" aria-label={`${Math.round(g.ratio * 100)}% done`}>
                      <div className="h-full rounded-full" style={{ width: `${Math.min(100, g.ratio * 100)}%`, background: "var(--viz-series-1)" }} />
                      {g.expected_ratio !== undefined && (
                        <div
                          className="absolute -top-1 h-[18px] w-0.5 rounded bg-zinc-900 dark:bg-zinc-100"
                          style={{ left: `${g.expected_ratio * 100}%` }}
                          title={`Where a steady pace would be: ${Math.round(g.expected_ratio * 100)}%`}
                        />
                      )}
                    </div>
                    <div className="mt-1 flex justify-between text-xs text-zinc-500">
                      <span>{Math.round(g.ratio * 100)}% done</span>
                      {g.target_date && <span>Due {new Date(g.target_date + "T00:00:00").toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" })}</span>}
                    </div>
                    <p className="mt-2 text-sm text-zinc-600 dark:text-zinc-400">{g.summary}</p>
                  </li>
                );
              })}
            </ul>
            {data.goals.some((g) => g.expected_ratio !== undefined) && (
              <p className="mt-2 text-xs text-zinc-500">The dark tick marks where a steady pace would be today.</p>
            )}
          </section>
        </>
      )}
    </div>
  );
}
