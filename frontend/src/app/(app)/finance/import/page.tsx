"use client";

import { useCallback, useEffect, useState } from "react";
import { FinanceNav } from "@/components/finance/finance-nav";
import { ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { type FinanceCategory, type ImportBatch, type ImportMapping, type ImportPreview, type ImportResult, financeApi, formatMoney } from "@/lib/finance";
import { timeAgo } from "@/lib/format";

const select =
  "rounded-lg border border-zinc-300 bg-transparent px-2 py-1.5 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";
// Human labels for the Go date layouts the API accepts.
const formatLabels: Record<string, string> = {
  "2006-01-02": "2026-12-31",
  "02/01/2006": "31/12/2026 (day first)",
  "01/02/2006": "12/31/2026 (month first)",
  "02-01-2006": "31-12-2026",
  "02.01.2006": "31.12.2026",
  "02/01/06": "31/12/26",
  "2 Jan 2006": "31 Dec 2026",
  "02 Jan 2006": "31 Dec 2026 (padded)",
  "Jan 2, 2006": "Dec 31, 2026",
  "02-Jan-2006": "31-Dec-2026",
  "02-Jan-06": "31-Dec-26",
};

export default function ImportPage() {
  const { user } = useAuth();
  const cur = user?.profile?.currency ?? "INR";
  const [file, setFile] = useState<{ name: string; text: string } | null>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [mapping, setMapping] = useState<ImportMapping | null>(null);
  const [mode, setMode] = useState<"signed" | "split">("signed");
  const [result, setResult] = useState<ImportResult | null>(null);
  const [done, setDone] = useState<ImportResult | null>(null);
  const [history, setHistory] = useState<ImportBatch[]>([]);
  const [categories, setCategories] = useState<FinanceCategory[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const loadHistory = useCallback(() => {
    financeApi.imports().then(setHistory).catch(() => {});
  }, []);
  useEffect(() => {
    loadHistory();
    financeApi.categories().then(setCategories).catch(() => {});
  }, [loadHistory]);

  const describe = (e: unknown) =>
    e instanceof ApiRequestError ? Object.values((e.error.details as Record<string, string>) ?? {}).join("; ") || e.error.message : "Something went wrong";

  async function onFile(f: File | undefined) {
    setPreview(null);
    setResult(null);
    setDone(null);
    setError(null);
    if (!f) return;
    if (f.size > 2 * 1024 * 1024) {
      setError("File is larger than 2 MB.");
      return;
    }
    const text = await f.text();
    setFile({ name: f.name, text });
    try {
      const p = await financeApi.previewImport(text);
      setPreview(p);
      setMapping(p.suggested_mapping);
      setMode(p.suggested_mapping.amount_column === null ? "split" : "signed");
    } catch (e) {
      setError(describe(e));
    }
  }

  async function run(dryRun: boolean) {
    if (!file || !mapping) return;
    setBusy(true);
    setError(null);
    const m: ImportMapping =
      mode === "signed"
        ? { ...mapping, debit_column: null, credit_column: null, amount_column: mapping.amount_column ?? 0 }
        : { ...mapping, amount_column: null, debit_column: mapping.debit_column ?? 0, credit_column: mapping.credit_column ?? 0 };
    try {
      const r = await financeApi.runImport({ filename: file.name, csv: file.text, mapping: m, dry_run: dryRun });
      if (dryRun) setResult(r);
      else {
        setDone(r);
        setResult(null);
        setPreview(null);
        setFile(null);
        loadHistory();
      }
    } catch (e) {
      setError(describe(e));
    } finally {
      setBusy(false);
    }
  }

  const columns = preview ? Math.max(...preview.rows.map((r) => r.length)) : 0;
  const header = preview && mapping?.has_header ? preview.rows[0] : null;
  const colName = (i: number) => `${String.fromCharCode(65 + (i % 26))}${header?.[i] ? ` · ${header[i]}` : ""}`;
  const columnSelect = (key: keyof ImportMapping, label: string) => (
    <label className="flex flex-col gap-1 text-xs text-zinc-500">
      {label}
      <select
        value={(mapping?.[key] as number | null) ?? ""}
        onChange={(e) => {
          setMapping((m) => m && { ...m, [key]: Number(e.target.value) });
          setResult(null);
        }}
        className={select}
      >
        <option value="" disabled>
          Choose…
        </option>
        {Array.from({ length: columns }, (_, i) => (
          <option key={i} value={i}>
            {colName(i)}
          </option>
        ))}
      </select>
    </label>
  );
  const catName = (id: string | null) => categories.find((c) => c.id === id)?.name ?? "—";

  return (
    <div className="flex flex-col gap-8">
      <FinanceNav />
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Import a bank statement</h1>
        <p className="mt-1 text-sm text-zinc-500">
          Export your statement as CSV from your bank&apos;s website. Nothing is saved until you confirm, duplicates are skipped, and every import can be undone.
        </p>
      </div>

      <label className="flex cursor-pointer flex-col items-center gap-2 rounded-xl border-2 border-dashed border-zinc-300 p-8 text-center text-sm hover:border-zinc-500 dark:border-zinc-700">
        <span className="font-medium">{file ? file.name : "Choose a CSV file"}</span>
        <span className="text-zinc-500">Up to 2 MB · UTF-8 · comma, semicolon or tab separated</span>
        <input type="file" accept=".csv,text/csv" className="sr-only" onChange={(e) => onFile(e.target.files?.[0])} />
      </label>

      {error && <p className="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">{error}</p>}
      {done?.batch && (
        <p className="rounded-lg bg-emerald-50 px-4 py-3 text-sm text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
          Imported {done.batch.rows_imported} transactions{done.batch.rows_skipped > 0 && `, skipped ${done.batch.rows_skipped}`}.
        </p>
      )}

      {preview && mapping && (
        <section className="flex flex-col gap-4">
          <h2 className="text-sm font-medium">1. Check the columns</h2>
          <div className="overflow-x-auto rounded-lg border border-zinc-200 dark:border-zinc-800">
            <table className="w-full text-xs">
              <thead className="bg-zinc-50 text-zinc-500 dark:bg-zinc-900">
                <tr>
                  {Array.from({ length: columns }, (_, i) => (
                    <th key={i} className="px-2 py-1 text-left font-normal">
                      {String.fromCharCode(65 + (i % 26))}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {preview.rows.slice(0, 6).map((r, ri) => (
                  <tr key={ri} className={`border-t border-zinc-100 dark:border-zinc-900 ${ri === 0 && mapping.has_header ? "font-medium" : ""}`}>
                    {Array.from({ length: columns }, (_, i) => (
                      <td key={i} className="whitespace-nowrap px-2 py-1">
                        {r[i]}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-zinc-500">
            {preview.total_rows} rows · delimiter “{preview.delimiter === "\t" ? "tab" : preview.delimiter}”
          </p>

          <div className="flex flex-wrap items-end gap-3">
            {columnSelect("date_column", "Date")}
            <label className="flex flex-col gap-1 text-xs text-zinc-500">
              Date format
              <select value={mapping.date_format} onChange={(e) => setMapping({ ...mapping, date_format: e.target.value })} className={select}>
                {preview.date_formats.map((f) => (
                  <option key={f} value={f}>
                    {formatLabels[f] ?? f}
                  </option>
                ))}
              </select>
            </label>
            {columnSelect("description_column", "Description")}
            <label className="flex flex-col gap-1 text-xs text-zinc-500">
              Amounts are in
              <select value={mode} onChange={(e) => setMode(e.target.value as typeof mode)} className={select}>
                <option value="signed">One column (+/−)</option>
                <option value="split">Separate debit / credit columns</option>
              </select>
            </label>
            {mode === "signed" ? (
              <>
                {columnSelect("amount_column", "Amount")}
                <label className="flex flex-col gap-1 text-xs text-zinc-500">
                  Negative amounts are
                  <select value={mapping.negative_is_expense ? "expense" : "income"} onChange={(e) => setMapping({ ...mapping, negative_is_expense: e.target.value === "expense" })} className={select}>
                    <option value="expense">Expenses</option>
                    <option value="income">Income</option>
                  </select>
                </label>
              </>
            ) : (
              <>
                {columnSelect("debit_column", "Debit (money out)")}
                {columnSelect("credit_column", "Credit (money in)")}
              </>
            )}
            <label className="flex items-center gap-1.5 pb-2 text-xs text-zinc-500">
              <input type="checkbox" checked={mapping.has_header} onChange={(e) => setMapping({ ...mapping, has_header: e.target.checked })} /> First row is a header
            </label>
          </div>
          <div>
            <button disabled={busy} onClick={() => run(true)} className="rounded-lg border border-zinc-300 px-3.5 py-2 text-sm hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
              Preview import
            </button>
          </div>
        </section>
      )}

      {result && (
        <section className="flex flex-col gap-3">
          <h2 className="text-sm font-medium">2. Review</h2>
          <p className="text-sm">
            <span className="font-medium">{result.valid}</span> new transactions
            {result.duplicates > 0 && <span className="text-zinc-500"> · {result.duplicates} already imported (skipped)</span>}
            {result.errors.length > 0 && <span className="text-red-600 dark:text-red-400"> · {result.errors.length} {result.errors.length === 1 ? "row" : "rows"} with problems (skipped)</span>}
          </p>
          {result.errors.length > 0 && (
            <ul className="text-xs text-red-600 dark:text-red-400">
              {result.errors.slice(0, 8).map((e) => (
                <li key={e.line}>
                  Line {e.line}: {e.message}
                </li>
              ))}
            </ul>
          )}
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="text-left text-xs text-zinc-500">
                <tr>
                  <th className="py-1 font-normal">Date</th>
                  <th className="font-normal">Description</th>
                  <th className="font-normal">Category</th>
                  <th className="text-right font-normal">Amount</th>
                </tr>
              </thead>
              <tbody>
                {result.sample.map((r) => (
                  <tr key={r.line} className={`border-t border-zinc-100 dark:border-zinc-900 ${r.duplicate ? "text-zinc-400 line-through" : ""}`}>
                    <td className="py-1.5 tabular-nums">{r.occurred_on}</td>
                    <td className="max-w-64 truncate">{r.description}</td>
                    <td className="text-zinc-500">{catName(r.category_id)}</td>
                    <td className={`text-right tabular-nums ${r.kind === "income" ? "text-emerald-700 dark:text-emerald-400" : ""}`}>
                      {r.kind === "income" ? "+" : "−"}
                      {formatMoney(r.amount_minor, cur)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div>
            <button
              disabled={busy || result.valid === 0}
              onClick={() => run(false)}
              className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-700 disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900"
            >
              Import {result.valid} transactions
            </button>
          </div>
        </section>
      )}

      {history.length > 0 && (
        <section>
          <h2 className="text-sm font-medium">Past imports</h2>
          <ul className="mt-2 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
            {history.map((b) => (
              <li key={b.id} className="flex items-center justify-between gap-3 py-2">
                <span className="min-w-0 truncate">
                  {b.filename} <span className="text-xs text-zinc-500">· {b.rows_imported} imported · {timeAgo(b.created_at)}</span>
                </span>
                <button
                  onClick={() => confirm(`Undo "${b.filename}"? Its ${b.rows_imported} transactions will be deleted.`) && financeApi.undoImport(b.id).then(loadHistory)}
                  className="shrink-0 text-xs text-zinc-500 hover:text-red-600"
                >
                  Undo
                </button>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
