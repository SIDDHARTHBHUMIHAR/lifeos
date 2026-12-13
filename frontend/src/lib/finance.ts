import { api, versioned } from "@/lib/api";
import type { Color } from "@/lib/tasks";

export type Kind = "income" | "expense";
export type FinanceCategory = { id: string; kind: Kind; name: string; color: Color; archived_at: string | null };
export type Transaction = {
  id: string;
  kind: Kind;
  amount_minor: number;
  occurred_on: string;
  category_id: string | null;
  description: string;
  notes: string | null;
  tags: string[];
};
export type Budget = { id: string; category_id: string | null; amount_minor: number; spent_minor: number; ratio: number };
export type SavingsGoal = { id: string; name: string; target_minor: number; saved_minor: number; target_date: string | null; color: Color; achieved_at: string | null };
export type Subscription = {
  id: string;
  name: string;
  amount_minor: number;
  cycle: "weekly" | "monthly" | "quarterly" | "yearly";
  started_on: string;
  next_renewal: string;
  category_id: string | null;
  auto_log: boolean;
  remind_days_before: number | null;
  status: "active" | "paused" | "cancelled";
  url: string | null;
  notes: string | null;
  monthly_equivalent_minor: number;
};
export type SubscriptionList = { subscriptions: Subscription[]; monthly_total_minor: number; yearly_total_minor: number };

export type ImportMapping = {
  date_column: number;
  description_column: number;
  amount_column: number | null;
  debit_column: number | null;
  credit_column: number | null;
  date_format: string;
  negative_is_expense: boolean;
  has_header: boolean;
};
export type ImportPreview = { delimiter: string; rows: string[][]; total_rows: number; suggested_mapping: ImportMapping; date_formats: string[] };
export type ImportResult = {
  batch?: { id: string; filename: string; rows_imported: number; rows_skipped: number; created_at: string };
  valid: number;
  duplicates: number;
  errors: { line: number; message: string }[];
  sample: { line: number; occurred_on: string; description: string; kind: Kind; amount_minor: number; category_id: string | null; duplicate: boolean }[];
};
export type ImportBatch = NonNullable<ImportResult["batch"]>;

export type FinanceSummary = {
  month: string;
  currency: string;
  income_minor: number;
  expense_minor: number;
  net_minor: number;
  savings_rate: number | null;
  expense_by_category: { category_id: string | null; name: string; color: Color; total_minor: number }[];
  daily_expenses: { day: string; expense_minor: number }[];
  last_12_months: { month: string; income_minor: number; expense_minor: number }[];
  budgets: Budget[];
  savings_saved_minor: number;
  savings_target_minor: number;
  top_payees: { name: string; total_minor: number }[];
};

/** Digits after the decimal point for a currency (INR 2, JPY 0). */
export function minorDigits(currency: string): number {
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

export function formatMoney(minor: number, currency: string, opts: { compact?: boolean; sign?: boolean } = {}): string {
  const value = minor / 10 ** minorDigits(currency);
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency,
    notation: opts.compact ? "compact" : "standard",
    signDisplay: opts.sign ? "exceptZero" : "auto",
    maximumFractionDigits: opts.compact ? 1 : undefined,
  }).format(value);
}

/** "450.50" -> 45050 for INR. Returns null for anything that isn't a positive amount. */
export function parseMoney(input: string, currency: string): number | null {
  const cleaned = input.replace(/[,\s]/g, "");
  if (!/^\d+(\.\d+)?$/.test(cleaned)) return null;
  const minor = Math.round(Number(cleaned) * 10 ** minorDigits(currency));
  return minor > 0 ? minor : null;
}

export const financeApi = {
  summary: (month: string) => api<FinanceSummary>(`/finance/summary?month=${month}`),
  categories: () => api<FinanceCategory[]>("/finance/categories"),
  transactions: (query: string) => api<Transaction[]>(`/finance/transactions?${query}`),
  createTransaction: (body: Record<string, unknown>) => api<Transaction>("/finance/transactions", { method: "POST", body: JSON.stringify(body) }),
  updateTransaction: (id: string, body: Record<string, unknown>, version?: string) =>
    api<Transaction>(`/finance/transactions/${id}`, { method: "PATCH", body: JSON.stringify(body), headers: versioned(version) }),
  deleteTransaction: (id: string) => api<void>(`/finance/transactions/${id}`, { method: "DELETE" }),
  setBudget: (categoryId: string | null, amountMinor: number) =>
    api<Budget>("/finance/budgets", { method: "PUT", body: JSON.stringify({ category_id: categoryId, amount_minor: amountMinor }) }),
  deleteBudget: (id: string) => api<void>(`/finance/budgets/${id}`, { method: "DELETE" }),
  subscriptions: () => api<SubscriptionList>("/finance/subscriptions"),
  createSubscription: (body: Record<string, unknown>) => api<Subscription>("/finance/subscriptions", { method: "POST", body: JSON.stringify(body) }),
  updateSubscription: (id: string, body: Record<string, unknown>) =>
    api<Subscription>(`/finance/subscriptions/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteSubscription: (id: string) => api<void>(`/finance/subscriptions/${id}`, { method: "DELETE" }),
  previewImport: (csv: string) => api<ImportPreview>("/finance/import/preview", { method: "POST", body: JSON.stringify({ csv }) }),
  runImport: (body: { filename: string; csv: string; mapping: ImportMapping; dry_run: boolean }) =>
    api<ImportResult>("/finance/import", { method: "POST", body: JSON.stringify(body) }),
  imports: () => api<ImportBatch[]>("/finance/imports"),
  undoImport: (id: string) => api<void>(`/finance/imports/${id}`, { method: "DELETE" }),
  savingsGoals: () => api<SavingsGoal[]>("/finance/savings-goals"),
  createSavingsGoal: (body: Record<string, unknown>) => api<SavingsGoal>("/finance/savings-goals", { method: "POST", body: JSON.stringify(body) }),
  contribute: (id: string, amountMinor: number) =>
    api<SavingsGoal>(`/finance/savings-goals/${id}/contribute`, { method: "POST", body: JSON.stringify({ amount_minor: amountMinor }) }),
  deleteSavingsGoal: (id: string) => api<void>(`/finance/savings-goals/${id}`, { method: "DELETE" }),
};
