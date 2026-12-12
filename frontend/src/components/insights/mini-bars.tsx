"use client";

import { useState } from "react";

const HEIGHT = 96;

// A single-series bar chart for small multiples: the title names the series, so no legend.
// Bars get a hover tooltip; the values are also available as a table.
export function MiniBars({
  title,
  labels,
  values,
  color,
  format,
  highlight,
  note,
}: {
  title: string;
  labels: string[];
  values: (number | null)[];
  color: string;
  format: (v: number) => string;
  highlight?: number; // index to label directly (e.g. the best day)
  note?: string;
}) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(...values.map((v) => v ?? 0), 0);
  return (
    <figure className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <figcaption className="flex items-baseline justify-between gap-2">
        <span className="text-sm font-medium">{title}</span>
        {note && <span className="text-xs text-zinc-500">{note}</span>}
      </figcaption>
      <div
        role="img"
        aria-label={`${title}. A table version follows.`}
        className="relative mt-6 flex items-end gap-[2px] border-b border-zinc-200 dark:border-zinc-800"
        style={{ height: HEIGHT }}
        onMouseLeave={() => setHover(null)}
      >
        {values.map((v, i) => (
          <div key={labels[i]} className="relative flex h-full flex-1 items-end justify-center" onMouseEnter={() => setHover(i)}>
            <div
              className="w-full max-w-5 rounded-t-[4px]"
              style={{
                height: v && max > 0 ? `${Math.max(3, (v / max) * 100)}%` : 0,
                background: v === null ? "transparent" : color,
                opacity: hover === null || hover === i ? 1 : 0.45,
              }}
            />
            {highlight === i && v !== null && hover === null && (
              <span className="pointer-events-none absolute bottom-full mb-0.5 text-[10px] tabular-nums text-zinc-600 dark:text-zinc-400">{format(v)}</span>
            )}
            {hover === i && (
              <div role="tooltip" className="pointer-events-none absolute bottom-full z-10 mb-1 whitespace-nowrap rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 text-xs shadow-sm dark:border-zinc-700 dark:bg-zinc-900">
                <span className="text-zinc-500">{labels[i]}: </span>
                <span className="tabular-nums">{v === null ? "no data" : format(v)}</span>
              </div>
            )}
          </div>
        ))}
      </div>
      <div className="mt-1 flex gap-[2px] text-[10px] text-zinc-500" aria-hidden>
        {labels.map((l, i) => (
          <span key={l} className="flex-1 truncate text-center">
            {labels.length > 7 && i % 2 === 1 ? "" : l}
          </span>
        ))}
      </div>
      <details className="mt-2 text-xs">
        <summary className="cursor-pointer text-zinc-500">Show as table</summary>
        <table className="mt-1 w-full text-left tabular-nums">
          <tbody>
            {labels.map((l, i) => (
              <tr key={l} className="border-t border-zinc-100 dark:border-zinc-900">
                <td className="py-0.5 text-zinc-500">{l}</td>
                <td className="py-0.5 text-right">{values[i] === null ? "–" : format(values[i]!)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </figure>
  );
}
