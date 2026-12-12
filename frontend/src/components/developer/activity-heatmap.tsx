"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { activityScore, type DevDay } from "@/lib/analytics";

const levelColor = ["var(--viz-empty)", "var(--viz-seq-1)", "var(--viz-seq-2)", "var(--viz-seq-3)", "var(--viz-seq-4)"];
const weekdayLabels = ["Mon", "", "Wed", "", "Fri", "", ""];

type Cell = { day: DevDay; score: number; level: number } | null;

// Bucket non-zero scores into 4 levels by quartile of the user's own active days, so the scale
// adapts to how much they code (a fixed scale would be all-dark or all-light).
function levelsFor(scores: number[]): (s: number) => number {
  const sorted = scores.filter((s) => s > 0).sort((a, b) => a - b);
  if (sorted.length === 0) return () => 0;
  const q = (p: number) => sorted[Math.min(sorted.length - 1, Math.floor(p * sorted.length))];
  const [q1, q2, q3] = [q(0.25), q(0.5), q(0.75)];
  return (s) => (s <= 0 ? 0 : s <= q1 ? 1 : s <= q2 ? 2 : s <= q3 ? 3 : 4);
}

export function ActivityHeatmap({ days }: { days: DevDay[] }) {
  const [hover, setHover] = useState<{ cell: NonNullable<Cell>; x: number; y: number } | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  // On narrow screens the grid scrolls; start at the most recent weeks.
  useEffect(() => {
    if (scroller.current) scroller.current.scrollLeft = scroller.current.scrollWidth;
  }, [days]);

  const { weeks, monthLabels, activeCount } = useMemo(() => {
    const level = levelsFor(days.map(activityScore));
    // Pad the start so columns are Monday-first weeks.
    const first = new Date(days[0]?.day + "T00:00:00Z");
    const pad = (first.getUTCDay() + 6) % 7;
    const cells: Cell[] = Array(pad).fill(null);
    for (const d of days) {
      const score = activityScore(d);
      cells.push({ day: d, score, level: level(score) });
    }
    const weeks: Cell[][] = [];
    for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7));

    const monthLabels = weeks.map((w, i) => {
      const firstReal = w.find(Boolean);
      if (!firstReal) return "";
      const date = new Date(firstReal.day.day + "T00:00:00Z");
      const prev = weeks[i - 1]?.find(Boolean);
      const isNewMonth = !prev || new Date(prev.day.day + "T00:00:00Z").getUTCMonth() !== date.getUTCMonth();
      return isNewMonth && date.getUTCDate() <= 7 ? date.toLocaleString(undefined, { month: "short", timeZone: "UTC" }) : "";
    });
    return { weeks, monthLabels, activeCount: cells.filter((c) => c && c.score > 0).length };
  }, [days]);

  return (
    <figure className="relative">
      <div ref={scroller} className="overflow-x-auto pb-1">
        <div className="inline-flex flex-col gap-1">
          <div className="ml-8 flex gap-[2px] text-[10px] text-zinc-500" aria-hidden>
            {monthLabels.map((m, i) => (
              <span key={i} className="w-[11px] overflow-visible whitespace-nowrap">
                {m}
              </span>
            ))}
          </div>
          <div className="flex gap-[2px]">
            <div className="mr-1 flex w-7 flex-col gap-[2px] text-[10px] leading-[11px] text-zinc-500" aria-hidden>
              {weekdayLabels.map((l, i) => (
                <span key={i} className="h-[11px]">
                  {l}
                </span>
              ))}
            </div>
            <div
              role="img"
              aria-label={`Coding activity heatmap: ${activeCount} active days out of ${days.length}. A table version follows.`}
              className="flex gap-[2px]"
              onMouseLeave={() => setHover(null)}
            >
              {weeks.map((week, wi) => (
                <div key={wi} className="flex flex-col gap-[2px]">
                  {week.map((cell, di) =>
                    cell ? (
                      <div
                        key={di}
                        className="h-[11px] w-[11px] rounded-[2px]"
                        style={{ background: levelColor[cell.level] }}
                        onMouseEnter={(e) => {
                          const host = e.currentTarget.closest("figure")!.getBoundingClientRect();
                          const r = e.currentTarget.getBoundingClientRect();
                          setHover({ cell, x: r.left - host.left + r.width / 2, y: r.top - host.top });
                        }}
                      />
                    ) : (
                      <div key={di} className="h-[11px] w-[11px]" />
                    ),
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>

      {hover && <Tooltip cell={hover.cell} x={hover.x} y={hover.y} />}

      <figcaption className="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs text-zinc-500">
        <span>GitHub contributions + LeetCode submissions per day (UTC)</span>
        <span className="flex items-center gap-1" aria-hidden>
          Less
          {levelColor.map((c) => (
            <span key={c} className="h-[11px] w-[11px] rounded-[2px]" style={{ background: c }} />
          ))}
          More
        </span>
      </figcaption>

      <details className="mt-2 text-xs">
        <summary className="cursor-pointer text-zinc-500">Show as table</summary>
        <div className="mt-2 max-h-64 overflow-y-auto">
          <table className="w-full text-left tabular-nums">
            <thead className="text-zinc-500">
              <tr>
                <th className="py-1 font-normal">Date</th>
                <th className="font-normal">Commits</th>
                <th className="font-normal">GitHub contributions</th>
                <th className="font-normal">LeetCode submissions</th>
                <th className="font-normal">Problems solved</th>
              </tr>
            </thead>
            <tbody>
              {days
                .filter((d) => activityScore(d) > 0)
                .reverse()
                .map((d) => (
                  <tr key={d.day} className="border-t border-zinc-100 dark:border-zinc-900">
                    <td className="py-1">{d.day}</td>
                    <td>{d.commits}</td>
                    <td>{d.github_contributions}</td>
                    <td>{d.leetcode_submissions}</td>
                    <td>{d.problems_solved}</td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      </details>
    </figure>
  );
}

function Tooltip({ cell, x, y }: { cell: NonNullable<Cell>; x: number; y: number }) {
  const d = cell.day;
  const date = new Date(d.day + "T00:00:00Z").toLocaleDateString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  });
  const rows: [string, number][] = [
    ["GitHub contributions", d.github_contributions],
    ["Commits", d.commits],
    ["PRs opened", d.pull_requests_opened],
    ["LeetCode submissions", d.leetcode_submissions],
    ["Problems solved", d.problems_solved],
  ];
  const shown = rows.filter(([, v]) => v > 0);
  return (
    <div
      role="tooltip"
      className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-full whitespace-nowrap rounded-lg border border-zinc-200 bg-white px-3 py-2 text-xs shadow-sm dark:border-zinc-700 dark:bg-zinc-900"
      style={{ left: x, top: y - 6 }}
    >
      <div className="font-medium">{date}</div>
      {shown.length === 0 ? (
        <div className="text-zinc-500">No activity</div>
      ) : (
        shown.map(([label, v]) => (
          <div key={label} className="flex justify-between gap-4 text-zinc-500">
            <span>{label}</span>
            <span className="tabular-nums text-zinc-900 dark:text-zinc-100">{v}</span>
          </div>
        ))
      )}
    </div>
  );
}
