"use client";

import { useCallback, useEffect, useState } from "react";
import { FinanceNav } from "@/components/finance/finance-nav";
import { ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { type FinanceCategory, type Subscription, type SubscriptionList, financeApi, formatMoney, parseMoney } from "@/lib/finance";
import { todayIn } from "@/lib/tasks";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";
const cycleLabel = { weekly: "week", monthly: "month", quarterly: "quarter", yearly: "year" };

export default function SubscriptionsPage() {
  const { user } = useAuth();
  const cur = user?.profile?.currency ?? "INR";
  const today = todayIn(user?.profile?.timezone);
  const [data, setData] = useState<SubscriptionList | null>(null);
  const [categories, setCategories] = useState<FinanceCategory[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    Promise.all([financeApi.subscriptions(), financeApi.categories()])
      .then(([s, c]) => {
        setData(s);
        setCategories(c);
      })
      .catch((e: Error) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  const daysUntil = (d: string) => Math.round((new Date(d + "T00:00:00Z").getTime() - new Date(today + "T00:00:00Z").getTime()) / 86400000);

  return (
    <div className="flex flex-col gap-8">
      <FinanceNav />
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Subscriptions & recurring</h1>
          <p className="mt-1 text-sm text-zinc-500">Payments are logged as expenses automatically on each renewal date.</p>
        </div>
        {data && (
          <div className="text-right">
            <div className="text-2xl font-semibold tabular-nums">{formatMoney(data.monthly_total_minor, cur)}/mo</div>
            <div className="text-xs text-zinc-500">{formatMoney(data.yearly_total_minor, cur)} a year (active)</div>
          </div>
        )}
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}

      <NewSubscriptionForm categories={categories} currency={cur} today={today} onCreated={load} />

      {data?.subscriptions.length === 0 && <p className="text-sm text-zinc-500">Nothing yet. Add Netflix, rent, your phone plan…</p>}
      <ul className="divide-y divide-zinc-100 dark:divide-zinc-900">
        {data?.subscriptions.map((s) => (
          <SubscriptionRow key={s.id} sub={s} currency={cur} days={daysUntil(s.next_renewal)} onChange={load} />
        ))}
      </ul>
    </div>
  );
}

function SubscriptionRow({ sub: s, currency, days, onChange }: { sub: Subscription; currency: string; days: number; onChange: () => void }) {
  const active = s.status === "active";
  const when = days === 0 ? "today" : days === 1 ? "tomorrow" : `in ${days} days`;
  return (
    <li className={`flex flex-wrap items-center gap-3 py-3 ${active ? "" : "opacity-60"}`}>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 font-medium">
          {s.url ? (
            <a href={s.url} target="_blank" rel="noreferrer" className="truncate hover:underline">
              {s.name}
            </a>
          ) : (
            <span className="truncate">{s.name}</span>
          )}
          {!active && <span className="rounded-full border border-zinc-300 px-2 text-xs font-normal text-zinc-500 dark:border-zinc-700">{s.status}</span>}
        </div>
        <div className="mt-0.5 text-xs text-zinc-500">
          {formatMoney(s.amount_minor, currency)} / {cycleLabel[s.cycle]}
          {s.cycle !== "monthly" && ` (≈ ${formatMoney(s.monthly_equivalent_minor, currency)}/mo)`}
          {active && (
            <>
              {" "}
              · renews{" "}
              <span className={days <= 3 ? "font-medium text-amber-700 dark:text-amber-400" : ""}>
                {when} ({new Date(s.next_renewal + "T00:00:00Z").toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" })})
              </span>
            </>
          )}
          {s.auto_log ? " · auto-logged" : ""}
          {s.remind_days_before !== null && ` · reminder ${s.remind_days_before}d before`}
        </div>
      </div>
      <div className="flex gap-3 text-xs text-zinc-500">
        {active ? (
          <>
            <button onClick={() => financeApi.updateSubscription(s.id, { status: "paused" }).then(onChange)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
              Pause
            </button>
            <button onClick={() => financeApi.updateSubscription(s.id, { status: "cancelled" }).then(onChange)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
              Cancel
            </button>
          </>
        ) : (
          <button onClick={() => financeApi.updateSubscription(s.id, { status: "active" }).then(onChange)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
            Resume
          </button>
        )}
        <button onClick={() => confirm(`Delete "${s.name}"? Logged payments stay in your transactions.`) && financeApi.deleteSubscription(s.id).then(onChange)} className="hover:text-red-600">
          Delete
        </button>
      </div>
    </li>
  );
}

function NewSubscriptionForm({ categories, currency, today, onCreated }: { categories: FinanceCategory[]; currency: string; today: string; onCreated: () => void }) {
  const [name, setName] = useState("");
  const [amount, setAmount] = useState("");
  const [cycle, setCycle] = useState<Subscription["cycle"]>("monthly");
  const [startedOn, setStartedOn] = useState(today);
  // null = not chosen yet: fall back to the "Subscriptions" category.
  const [chosenCategory, setCategoryId] = useState<string | null>(null);
  const categoryId = chosenCategory ?? categories.find((x) => x.kind === "expense" && x.name === "Subscriptions")?.id ?? "";
  const [remind, setRemind] = useState("3");
  const [autoLog, setAutoLog] = useState(true);
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const minor = parseMoney(amount, currency);
    if (minor === null) {
      setError("Enter a positive amount");
      return;
    }
    setError(null);
    try {
      await financeApi.createSubscription({
        name, amount_minor: minor, cycle, started_on: startedOn, category_id: categoryId || null,
        remind_days_before: remind === "" ? null : Number(remind), auto_log: autoLog,
      });
      setName("");
      setAmount("");
      onCreated();
    } catch (err) {
      setError(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not save");
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex flex-wrap gap-2">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Name, e.g. Netflix or Rent" required className={`${input} min-w-48 flex-1`} aria-label="Name" />
        <input value={amount} onChange={(e) => setAmount(e.target.value)} inputMode="decimal" placeholder={`Amount (${currency})`} required className={`${input} w-32`} aria-label="Amount" />
        <select value={cycle} onChange={(e) => setCycle(e.target.value as Subscription["cycle"])} className={input} aria-label="Billing cycle">
          <option value="weekly">Weekly</option>
          <option value="monthly">Monthly</option>
          <option value="quarterly">Quarterly</option>
          <option value="yearly">Yearly</option>
        </select>
        <label className="flex items-center gap-1 text-xs text-zinc-500">
          first billed
          <input type="date" value={startedOn} onChange={(e) => setStartedOn(e.target.value)} className={input} />
        </label>
      </div>
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <select value={categoryId} onChange={(e) => setCategoryId(e.target.value)} className={input} aria-label="Category">
          <option value="">No category</option>
          {categories
            .filter((c) => c.kind === "expense" && !c.archived_at)
            .map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
        </select>
        <select value={remind} onChange={(e) => setRemind(e.target.value)} className={input} aria-label="Reminder">
          <option value="">No reminder</option>
          <option value="0">Remind on the day</option>
          <option value="1">1 day before</option>
          <option value="3">3 days before</option>
          <option value="7">7 days before</option>
        </select>
        <label className="flex items-center gap-1.5 text-zinc-500">
          <input type="checkbox" checked={autoLog} onChange={(e) => setAutoLog(e.target.checked)} /> Log payments automatically
        </label>
        <button className="ml-auto rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}
