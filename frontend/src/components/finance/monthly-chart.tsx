"use client";

import { useState } from "react";
import { type FinanceSummary, formatMoney } from "@/lib/finance";

const HEIGHT = 140;

// Income vs expense per month: two series, so a legend plus direct labels on the latest month.
export function MonthlyChart({ months, currency }: { months: FinanceSummary["last_12_months"]; currency: string }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(1, ...months.flatMap((m) => [m.income_minor, m.expense_minor]));
  const label = (m: string) => new Date(m + "-01T00:00:00Z").toLocaleDateString(undefined, { month: "short", timeZone: "UTC" });
  const latest = months[months.length - 1];

  return (
    <figure>
      <div className="mb-2 flex flex-wrap items-center gap-4 text-xs text-zinc-500" aria-hidden>
        <span className="flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-sm" style={{ background: "var(--viz-series-1)" }} /> Income
        </span>
        <span className="flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-sm" style={{ background: "var(--viz-series-2)" }} /> Expenses
        </span>
        {latest && (
          <span className="ml-auto">
            This month: <span className="text-zinc-900 dark:text-zinc-100">{formatMoney(latest.income_minor, currency, { compact: true })}</span> in ·{" "}
            <span className="text-zinc-900 dark:text-zinc-100">{formatMoney(latest.expense_minor, currency, { compact: true })}</span> out
          </span>
        )}
      </div>
      <div
        role="img"
        aria-label="Income and expenses for the last 12 months. A table version follows."
        className="relative flex items-end gap-2 border-b border-zinc-200 dark:border-zinc-800"
        style={{ height: HEIGHT }}
        onMouseLeave={() => setHover(null)}
      >
        {months.map((m, i) => (
          <div key={m.month} className="relative flex h-full flex-1 items-end justify-center gap-[2px]" onMouseEnter={() => setHover(i)}>
            {(["income_minor", "expense_minor"] as const).map((k, j) => (
              <div
                key={k}
                className="w-1/2 max-w-4 rounded-t-[4px]"
                style={{
                  height: m[k] ? `${Math.max(2, (m[k] / max) * 100)}%` : 0,
                  background: `var(--viz-series-${j + 1})`,
                  opacity: hover === null || hover === i ? 1 : 0.45,
                }}
              />
            ))}
            {hover === i && (
              <div role="tooltip" className="pointer-events-none absolute bottom-full z-10 mb-1 whitespace-nowrap rounded-lg border border-zinc-200 bg-white px-3 py-2 text-xs shadow-sm dark:border-zinc-700 dark:bg-zinc-900">
                <div className="font-medium">{new Date(m.month + "-01T00:00:00Z").toLocaleDateString(undefined, { month: "long", year: "numeric", timeZone: "UTC" })}</div>
                <div className="flex justify-between gap-4 text-zinc-500">
                  Income <span className="tabular-nums text-zinc-900 dark:text-zinc-100">{formatMoney(m.income_minor, currency)}</span>
                </div>
                <div className="flex justify-between gap-4 text-zinc-500">
                  Expenses <span className="tabular-nums text-zinc-900 dark:text-zinc-100">{formatMoney(m.expense_minor, currency)}</span>
                </div>
                <div className="flex justify-between gap-4 text-zinc-500">
                  Net <span className="tabular-nums text-zinc-900 dark:text-zinc-100">{formatMoney(m.income_minor - m.expense_minor, currency, { sign: true })}</span>
                </div>
              </div>
            )}
          </div>
        ))}
      </div>
      <div className="mt-1 flex gap-2 text-[10px] text-zinc-500" aria-hidden>
        {months.map((m) => (
          <span key={m.month} className="flex-1 text-center">
            {label(m.month)}
          </span>
        ))}
      </div>
      <details className="mt-2 text-xs">
        <summary className="cursor-pointer text-zinc-500">Show as table</summary>
        <table className="mt-2 w-full text-left tabular-nums">
          <thead className="text-zinc-500">
            <tr>
              <th className="py-1 font-normal">Month</th>
              <th className="font-normal">Income</th>
              <th className="font-normal">Expenses</th>
              <th className="font-normal">Net</th>
            </tr>
          </thead>
          <tbody>
            {months.map((m) => (
              <tr key={m.month} className="border-t border-zinc-100 dark:border-zinc-900">
                <td className="py-1">{m.month}</td>
                <td>{formatMoney(m.income_minor, currency)}</td>
                <td>{formatMoney(m.expense_minor, currency)}</td>
                <td>{formatMoney(m.income_minor - m.expense_minor, currency, { sign: true })}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </figure>
  );
}
