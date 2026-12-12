"use client";

import { useEffect, useState } from "react";
import { ActivityHeatmap } from "@/components/developer/activity-heatmap";
import { Stat } from "@/components/developer/github-section";
import { WeeklyBars } from "@/components/developer/weekly-bars";
import { api } from "@/lib/api";
import type { DevReport } from "@/lib/analytics";

export function AnalyticsSection() {
  const [report, setReport] = useState<DevReport | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<DevReport>("/analytics/developer?days=365")
      .then(setReport)
      .catch((e: Error) => setError(e.message));
  }, []);

  if (error) return <p className="text-sm text-red-600">Analytics: {error}</p>;
  if (!report) return <p className="text-sm text-zinc-500">Loading activity…</p>;

  const s = report.summary;
  const delta = (now: number, before: number) => (now === before ? "same as last week" : `${now > before ? "+" : ""}${now - before} vs last week`);

  return (
    <section className="flex flex-col gap-6">
      <h2 className="text-lg font-semibold tracking-tight">Coding activity</h2>
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <Stat label="Current streak" value={`${s.current_streak}d`} />
        <Stat label="Longest streak (1y)" value={`${s.longest_streak}d`} />
        <Stat label="Active days (1y)" value={s.active_days} />
        <Stat label="Avg active days / week (12w)" value={s.avg_active_days_per_week.toFixed(1)} />
      </div>
      <ActivityHeatmap days={report.days} />
      <div className="grid gap-8 lg:grid-cols-[2fr_1fr]">
        <div>
          <h3 className="text-sm font-medium">Active days per week</h3>
          <div className="mt-3">
            <WeeklyBars weeks={report.weeks} />
          </div>
        </div>
        <div>
          <h3 className="text-sm font-medium">This week</h3>
          <dl className="mt-3 flex flex-col gap-3 text-sm">
            {(
              [
                ["Active days", s.this_week.active_days, s.last_week.active_days],
                ["Commits", s.this_week.commits, s.last_week.commits],
                ["Problems solved", s.this_week.problems_solved, s.last_week.problems_solved],
              ] as const
            ).map(([label, now, before]) => (
              <div key={label} className="flex items-baseline justify-between gap-3">
                <dt className="text-zinc-500">{label}</dt>
                <dd>
                  <span className="text-lg font-semibold tabular-nums">{now}</span>{" "}
                  <span className="text-xs text-zinc-500">{delta(now, before)}</span>
                </dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </section>
  );
}
