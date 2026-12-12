"use client";

import { useState } from "react";
import type { DevWeek } from "@/lib/analytics";

const HEIGHT = 96; // plot height in px; 7 active days fills it

// Active days per week (0–7): a single series, so the title names it and no legend is needed.
export function WeeklyBars({ weeks }: { weeks: DevWeek[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const fmt = (iso: string) => new Date(iso + "T00:00:00Z").toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" });

  return (
    <figure>
      <div className="relative flex items-end gap-[2px] border-b border-zinc-200 dark:border-zinc-800" style={{ height: HEIGHT }}>
        {/* Recessive gridline at 7/7 */}
        <div className="pointer-events-none absolute inset-x-0 top-0 border-t border-dashed border-zinc-200 dark:border-zinc-800" />
        {weeks.map((w, i) => (
          <div
            key={w.week_start}
            className="relative flex h-full flex-1 items-end"
            onMouseEnter={() => setHover(i)}
            onMouseLeave={() => setHover(null)}
          >
            <div
              className="w-full rounded-t-[4px]"
              style={{
                height: w.active_days ? `${(w.active_days / 7) * 100}%` : 0,
                background: "var(--viz-series-1)",
                opacity: hover === null || hover === i ? 1 : 0.5,
              }}
            />
            {hover === i && (
              <div
                role="tooltip"
                className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 whitespace-nowrap rounded-lg border border-zinc-200 bg-white px-3 py-2 text-xs shadow-sm dark:border-zinc-700 dark:bg-zinc-900"
              >
                <div className="font-medium">Week of {fmt(w.week_start)}</div>
                <div className="text-zinc-500">
                  <span className="tabular-nums text-zinc-900 dark:text-zinc-100">{w.active_days}</span> / 7 active days
                </div>
                <div className="text-zinc-500">
                  {w.commits} commits · {w.problems_solved} problems
                </div>
              </div>
            )}
          </div>
        ))}
      </div>
      <div className="mt-1 flex justify-between text-[10px] text-zinc-500">
        <span>{weeks[0] && fmt(weeks[0].week_start)}</span>
        <span>This week</span>
      </div>
      <details className="mt-2 text-xs">
        <summary className="cursor-pointer text-zinc-500">Show as table</summary>
        <table className="mt-2 w-full text-left tabular-nums">
          <thead className="text-zinc-500">
            <tr>
              <th className="py-1 font-normal">Week of</th>
              <th className="font-normal">Active days</th>
              <th className="font-normal">Commits</th>
              <th className="font-normal">Problems</th>
            </tr>
          </thead>
          <tbody>
            {weeks.map((w) => (
              <tr key={w.week_start} className="border-t border-zinc-100 dark:border-zinc-900">
                <td className="py-1">{fmt(w.week_start)}</td>
                <td>{w.active_days}</td>
                <td>{w.commits}</td>
                <td>{w.problems_solved}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </figure>
  );
}
