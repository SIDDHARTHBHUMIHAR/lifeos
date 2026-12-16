"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { FinanceNav } from "@/components/finance/finance-nav";
import { MonthlyChart } from "@/components/finance/monthly-chart";
import { CountUp } from "@/components/experience/count-up";
import { Donut, Reveal } from "@/components/experience/viz";
import { ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import {
  type FinanceCategory,
  type FinanceSummary,
  type Kind,
  type SavingsGoal,
  type Transaction,
  financeApi,
  formatMoney,
  parseMoney,
} from "@/lib/finance";
import { colorVar, todayIn } from "@/lib/tasks";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export default function FinancePage() {
  const { user } = useAuth();
  const today = todayIn(user?.profile?.timezone);
  const [month, setMonth] = useState(today.slice(0, 7));
  const [summary, setSummary] = useState<FinanceSummary | null>(null);
  const [categories, setCategories] = useState<FinanceCategory[]>([]);
  const [txs, setTxs] = useState<Transaction[]>([]);
  const [goals, setGoals] = useState<SavingsGoal[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    const [y, m] = month.split("-").map(Number);
    const last = new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10);
    Promise.all([
      financeApi.summary(month),
      financeApi.transactions(`from=${month}-01&to=${last}&page_size=200`),
      financeApi.categories(),
      financeApi.savingsGoals(),
    ])
      .then(([s, t, c, g]) => {
        setSummary(s);
        setTxs(t);
        setCategories(c);
        setGoals(g);
      })
      .catch((e: Error) => setError(e.message));
  }, [month]);
  useEffect(load, [load]);

  const cur = summary?.currency ?? user?.profile?.currency ?? "INR";
  const catMap = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);
  const shift = (n: number) => {
    const [y, m] = month.split("-").map(Number);
    setMonth(new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7));
  };
  const monthLabel = new Date(month + "-01T00:00:00Z").toLocaleDateString(undefined, { month: "long", year: "numeric", timeZone: "UTC" });

  return (
    <div className="flex flex-col gap-8">
      <FinanceNav />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">Finance · {monthLabel}</h1>
        <div className="flex gap-2 text-sm">
          <button onClick={() => shift(-1)} className={navBtn} aria-label="Previous month">
            ←
          </button>
          <button onClick={() => setMonth(today.slice(0, 7))} className={navBtn}>
            This month
          </button>
          <button onClick={() => shift(1)} className={navBtn} aria-label="Next month">
            →
          </button>
        </div>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}

      {summary && (
        <>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <Tile label="Income" value={<CountUp value={summary.income_minor} format={(n) => formatMoney(Math.round(n), cur)} />} />
            <Tile label="Expenses" value={<CountUp value={summary.expense_minor} format={(n) => formatMoney(Math.round(n), cur)} />} />
            <Tile
              label="Net"
              value={<CountUp value={summary.net_minor} format={(n) => formatMoney(Math.round(n), cur, { sign: true })} />}
              tone={summary.net_minor < 0 ? "bad" : undefined}
            />
            <Tile label="Savings rate" value={summary.savings_rate === null ? "—" : <CountUp value={summary.savings_rate * 100} format={(n) => `${Math.round(n)}%`} />} />
          </div>

          <div className="grid gap-8 lg:grid-cols-2">
            <section>
              <h2 className="text-sm font-medium">Income vs expenses</h2>
              <div className="mt-3">
                <MonthlyChart months={summary.last_12_months} currency={cur} />
              </div>
            </section>
            <section>
              <h2 className="text-sm font-medium">Spending by category</h2>
              {summary.expense_by_category.length === 0 && <p className="mt-2 text-sm text-zinc-500">No expenses this month.</p>}
              {summary.expense_by_category.length > 0 && (
                <div className="mt-3">
                  <Donut
                    key={month}
                    total="Spent"
                    format={(n) => formatMoney(n, cur)}
                    segments={summary.expense_by_category.map((c) => ({ key: c.category_id ?? "none", label: c.name, value: c.total_minor, color: colorVar(c.color) }))}
                  />
                </div>
              )}
            </section>
          </div>

          {summary.daily_expenses.length > 0 && (
            <Reveal>
              <section>
                <h2 className="text-sm font-medium">Daily spending</h2>
                <DailySpend days={summary.daily_expenses} currency={cur} />
              </section>
            </Reveal>
          )}

          <Budgets summary={summary} categories={categories} currency={cur} onChange={load} />
        </>
      )}

      <section className="flex flex-col gap-3">
        <h2 className="text-sm font-medium">Transactions</h2>
        <TransactionForm categories={categories} currency={cur} today={today} onAdded={load} />
        {txs.length === 0 && <p className="text-sm text-zinc-500">No transactions in {monthLabel}.</p>}
        <ul className="divide-y divide-zinc-100 dark:divide-zinc-900">
          {txs.map((t) => {
            const cat = t.category_id ? catMap.get(t.category_id) : undefined;
            return (
              <li key={t.id} className="group flex items-center gap-3 py-2 text-sm">
                <span className="w-12 shrink-0 text-xs tabular-nums text-zinc-500">
                  {new Date(t.occurred_on + "T00:00:00Z").toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" })}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate">{t.description}</span>
                  <span className="flex items-center gap-1 text-xs text-zinc-500">
                    {cat && <span className="h-1.5 w-1.5 rounded-full" style={{ background: colorVar(cat.color) }} />}
                    {cat?.name ?? "Uncategorised"}
                    {t.tags.map((tag) => ` #${tag}`)}
                  </span>
                </span>
                <span className={`shrink-0 tabular-nums ${t.kind === "income" ? "text-emerald-700 dark:text-emerald-400" : ""}`}>
                  {t.kind === "income" ? "+" : "−"}
                  {formatMoney(t.amount_minor, cur)}
                </span>
                <button
                  aria-label={`Delete ${t.description}`}
                  onClick={() => confirm(`Delete "${t.description}"?`) && financeApi.deleteTransaction(t.id).then(load)}
                  className="text-xs text-zinc-400 opacity-0 hover:text-red-600 focus:opacity-100 group-hover:opacity-100"
                >
                  ✕
                </button>
              </li>
            );
          })}
        </ul>
      </section>

      <SavingsGoals goals={goals} currency={cur} onChange={load} />
    </div>
  );
}

const navBtn = "rounded-lg border border-zinc-300 px-3 py-1.5 hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900";

/** One bar per day this month; hover or focus a bar for the amount, the dashed line is the daily average. */
function DailySpend({ days, currency }: { days: { day: string; expense_minor: number }[]; currency: string }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(1, ...days.map((d) => d.expense_minor));
  const spent = days.filter((d) => d.expense_minor > 0);
  const avg = spent.length ? spent.reduce((s, d) => s + d.expense_minor, 0) / days.length : 0;
  const peak = days.reduce((bi, d, i) => (d.expense_minor > days[bi].expense_minor ? i : bi), 0);
  const cur = hover === null ? null : days[hover];
  return (
    <div className="mt-3">
      <p className="min-h-5 text-xs text-zinc-400">
        {cur ? (
          <>
            <span className="text-zinc-100">{new Date(cur.day + "T00:00:00Z").toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", timeZone: "UTC" })}</span> ·{" "}
            {formatMoney(cur.expense_minor, currency)}
          </>
        ) : (
          <>
            Daily average {formatMoney(Math.round(avg), currency)} · biggest day {formatMoney(days[peak].expense_minor, currency)} on the {Number(days[peak].day.slice(8))}
          </>
        )}
      </p>
      <div className="relative mt-2 flex h-32 items-end gap-[2px]" onMouseLeave={() => setHover(null)}>
        <div className="pointer-events-none absolute inset-x-0 border-t border-dashed border-white/25" style={{ bottom: `${(avg / max) * 100}%` }} aria-hidden />
        {days.map((d, i) => (
          <button
            key={d.day}
            type="button"
            onMouseEnter={() => setHover(i)}
            onFocus={() => setHover(i)}
            onBlur={() => setHover(null)}
            aria-label={`${d.day}: ${formatMoney(d.expense_minor, currency)}`}
            className="group relative flex h-full flex-1 items-end"
          >
            <span
              className="xp-fill block w-full origin-bottom rounded-t-[3px] transition-colors"
              style={{
                height: `${d.expense_minor ? Math.max(3, (d.expense_minor / max) * 100) : 1}%`,
                background: hover === i || i === peak ? "rgb(var(--accent-hi-rgb))" : d.expense_minor > avg ? "rgb(var(--accent-rgb) / 0.75)" : "rgb(var(--accent-rgb) / 0.4)",
                animationName: "grow-up",
                animationDelay: `${i * 15}ms`,
              }}
            />
          </button>
        ))}
      </div>
      <div className="mt-1 flex justify-between text-[10px] text-zinc-600" aria-hidden>
        <span>{Number(days[0].day.slice(8))}</span>
        <span>{Number(days[days.length - 1].day.slice(8))}</span>
      </div>
    </div>
  );
}

function Tile({ label, value, tone }: { label: string; value: React.ReactNode; tone?: "bad" }) {
  return (
    <div className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="text-xs text-zinc-500">{label}</div>
      <div className={`mt-1 truncate text-xl font-semibold tabular-nums ${tone === "bad" ? "text-red-600 dark:text-red-400" : ""}`}>{value}</div>
    </div>
  );
}

function TransactionForm({ categories, currency, today, onAdded }: { categories: FinanceCategory[]; currency: string; today: string; onAdded: () => void }) {
  const [kind, setKind] = useState<Kind>("expense");
  const [amount, setAmount] = useState("");
  const [description, setDescription] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [date, setDate] = useState(today);
  const [error, setError] = useState<string | null>(null);
  const options = categories.filter((c) => c.kind === kind && !c.archived_at);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const minor = parseMoney(amount, currency);
    if (minor === null) {
      setError("Enter a positive amount, e.g. 450.50");
      return;
    }
    setError(null);
    try {
      await financeApi.createTransaction({ kind, amount_minor: minor, description, category_id: categoryId || null, occurred_on: date });
      setAmount("");
      setDescription("");
      onAdded();
    } catch (err) {
      setError(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not save");
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex flex-wrap gap-2">
        <div className="flex rounded-lg border border-zinc-300 p-0.5 text-sm dark:border-zinc-700" role="radiogroup" aria-label="Type">
          {(["expense", "income"] as const).map((k) => (
            <button
              key={k}
              type="button"
              role="radio"
              aria-checked={kind === k}
              onClick={() => {
                setKind(k);
                setCategoryId("");
              }}
              className={`rounded-md px-3 py-1 capitalize ${kind === k ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : ""}`}
            >
              {k}
            </button>
          ))}
        </div>
        <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" placeholder={`Amount (${currency})`} required className={`${input} w-32`} aria-label="Amount" />
        <input value={description} onChange={(e) => setDescription(e.target.value)} placeholder="Description, e.g. Swiggy" required className={`${input} min-w-48 flex-1`} aria-label="Description" />
        <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} className={input} aria-label="Category">
          <option value="">Category…</option>
          {options.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>
        <input type="date" value={date} onChange={(e) => setDate(e.target.value)} className={input} aria-label="Date" />
        <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}

function Budgets({ summary, categories, currency, onChange }: { summary: FinanceSummary; categories: FinanceCategory[]; currency: string; onChange: () => void }) {
  const [categoryId, setCategoryId] = useState("");
  const [amount, setAmount] = useState("");
  const name = (id: string | null) => (id ? (categories.find((c) => c.id === id)?.name ?? "Category") : "Overall");

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const minor = parseMoney(amount, currency);
    if (minor === null) return;
    await financeApi.setBudget(categoryId || null, minor);
    setAmount("");
    onChange();
  }

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-sm font-medium">Monthly budgets</h2>
      {summary.budgets.length === 0 && <p className="text-sm text-zinc-500">No budgets yet. Set one below to get alerts at 80% and 100%.</p>}
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {summary.budgets.map((b) => {
          const over = b.ratio >= 1;
          const warn = !over && b.ratio >= 0.8;
          return (
            <li key={b.id} className="rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
              <div className="flex items-center justify-between gap-2 text-sm">
                <span className="font-medium">{name(b.category_id)}</span>
                <button onClick={() => financeApi.deleteBudget(b.id).then(onChange)} aria-label={`Remove ${name(b.category_id)} budget`} className="text-xs text-zinc-400 hover:text-red-600">
                  ✕
                </button>
              </div>
              <div className="mt-2 h-2 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                <div className="h-full rounded-full" style={{ width: `${Math.min(100, b.ratio * 100)}%`, background: over ? "#d03b3b" : warn ? "#fab219" : "#0ca30c" }} />
              </div>
              <div className="mt-1.5 flex justify-between text-xs text-zinc-500">
                <span className="tabular-nums">
                  {formatMoney(b.spent_minor, currency)} of {formatMoney(b.amount_minor, currency)}
                </span>
                <span className={over ? "font-medium text-red-600 dark:text-red-400" : warn ? "font-medium text-amber-700 dark:text-amber-400" : ""}>
                  {over ? `⚠ Over by ${formatMoney(b.spent_minor - b.amount_minor, currency)}` : warn ? `⚠ ${Math.round(b.ratio * 100)}% used` : `${Math.round(b.ratio * 100)}% used`}
                </span>
              </div>
            </li>
          );
        })}
      </ul>
      <form onSubmit={submit} className="flex flex-wrap gap-2">
        <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} className={input} aria-label="Budget category">
          <option value="">Overall (all expenses)</option>
          {categories
            .filter((c) => c.kind === "expense" && !c.archived_at)
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
        </select>
        <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" placeholder={`Monthly limit (${currency})`} required className={`${input} w-44`} aria-label="Monthly limit" />
        <button className="rounded-lg border border-zinc-300 px-3 py-2 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">Set budget</button>
      </form>
    </section>
  );
}

function SavingsGoals({ goals, currency, onChange }: { goals: SavingsGoal[]; currency: string; onChange: () => void }) {
  const [name, setName] = useState("");
  const [target, setTarget] = useState("");

  async function create(e: React.FormEvent) {
    e.preventDefault();
    const minor = parseMoney(target, currency);
    if (minor === null) return;
    await financeApi.createSavingsGoal({ name, target_minor: minor });
    setName("");
    setTarget("");
    onChange();
  }

  async function contribute(g: SavingsGoal, sign: 1 | -1) {
    const raw = prompt(sign > 0 ? `Add to "${g.name}" (${currency})` : `Withdraw from "${g.name}" (${currency})`);
    const minor = raw ? parseMoney(raw, currency) : null;
    if (minor) await financeApi.contribute(g.id, sign * minor).then(onChange);
  }

  return (
    <section className="flex flex-col gap-3">
      <h2 className="text-sm font-medium">Savings goals</h2>
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {goals.map((g) => {
          const ratio = Math.min(1, g.saved_minor / g.target_minor);
          return (
            <li key={g.id} className="rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
              <div className="flex items-center justify-between text-sm">
                <span className="font-medium">{g.name}</span>
                <span className="tabular-nums text-zinc-500">{Math.round(ratio * 100)}%</span>
              </div>
              <div className="mt-2 h-2 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                <div className="h-full rounded-full" style={{ width: `${ratio * 100}%`, background: colorVar(g.color) }} />
              </div>
              <div className="mt-1.5 text-xs tabular-nums text-zinc-500">
                {formatMoney(g.saved_minor, currency)} of {formatMoney(g.target_minor, currency)}
                {g.achieved_at && " · reached 🎉"}
              </div>
              <div className="mt-2 flex gap-3 text-xs text-zinc-500">
                <button onClick={() => contribute(g, 1)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
                  + Add
                </button>
                <button onClick={() => contribute(g, -1)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
                  − Withdraw
                </button>
                <button onClick={() => confirm(`Delete "${g.name}"?`) && financeApi.deleteSavingsGoal(g.id).then(onChange)} className="ml-auto hover:text-red-600">
                  Delete
                </button>
              </div>
            </li>
          );
        })}
      </ul>
      <form onSubmit={create} className="flex flex-wrap gap-2">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="New goal, e.g. Emergency fund" required className={`${input} min-w-0 flex-1`} aria-label="Goal name" />
        <input value={target} onChange={(e) => setTarget(e.target.value)} inputMode="decimal" placeholder={`Target (${currency})`} required className={`${input} w-40`} aria-label="Target" />
        <button className="rounded-lg border border-zinc-300 px-3 py-2 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">Add goal</button>
      </form>
    </section>
  );
}
