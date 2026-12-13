"use client";

import { useEffect, useState } from "react";

export type Ring = { label: string; value: number | null | undefined; goal: number; unit: string; color: string };

// ActivityRings draws one ring per goal, filling to today's progress with a short animation.
// A ring past 100% keeps going around (capped at two laps). Values are also listed beside it,
// so the rings are never the only way to read them.
export function ActivityRings({ rings, size = 180 }: { rings: Ring[]; size?: number }) {
  const [shown, setShown] = useState(false);
  useEffect(() => {
    const t = requestAnimationFrame(() => setShown(true));
    return () => cancelAnimationFrame(t);
  }, []);
  const stroke = size / 11;
  const gap = stroke * 0.35;
  return (
    <div className="flex flex-wrap items-center gap-6">
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} role="img" aria-label="Today's activity rings" className="shrink-0 -rotate-90">
        {rings.map((r, i) => {
          const radius = size / 2 - stroke / 2 - i * (stroke + gap);
          const c = 2 * Math.PI * radius;
          const ratio = Math.min(2, Math.max(0, (r.value ?? 0) / r.goal));
          return (
            <g key={r.label}>
              <circle cx={size / 2} cy={size / 2} r={radius} fill="none" stroke={r.color} strokeOpacity={0.09} strokeWidth={stroke} />
              <circle
                cx={size / 2}
                cy={size / 2}
                r={radius}
                fill="none"
                stroke={r.color}
                strokeWidth={stroke}
                strokeLinecap="round"
                strokeDasharray={`${c} ${c}`}
                strokeDashoffset={shown ? c * (1 - Math.min(ratio, 1)) : c}
                style={{ transition: `stroke-dashoffset 1.4s cubic-bezier(0.22, 1, 0.36, 1) ${i * 0.15}s`, filter: `drop-shadow(0 0 3px ${r.color})` }}
              />
              {ratio > 1 && (
                <circle
                  cx={size / 2}
                  cy={size / 2}
                  r={radius}
                  fill="none"
                  stroke={r.color}
                  strokeWidth={stroke}
                  strokeLinecap="round"
                  strokeDasharray={`${c} ${c}`}
                  strokeDashoffset={shown ? c * (2 - ratio) : c}
                  style={{ transition: `stroke-dashoffset 1.2s cubic-bezier(0.22, 1, 0.36, 1) ${1.2 + i * 0.15}s`, filter: "brightness(1.25)" }}
                />
              )}
            </g>
          );
        })}
      </svg>
      <ul className="flex flex-col gap-3">
        {rings.map((r) => (
          <li key={r.label}>
            <p className="flex items-center gap-2 text-xs uppercase tracking-wide text-zinc-500">
              <span className="h-2 w-2 rounded-full" style={{ background: r.color, boxShadow: `0 0 8px ${r.color}` }} aria-hidden />
              {r.label}
            </p>
            <p className="mt-0.5 text-lg font-semibold tabular-nums">
              {r.value == null ? "—" : Math.round(r.value).toLocaleString()}
              <span className="text-sm font-normal text-zinc-500">
                {" "}
                / {r.goal.toLocaleString()} {r.unit}
              </span>
            </p>
          </li>
        ))}
      </ul>
    </div>
  );
}
