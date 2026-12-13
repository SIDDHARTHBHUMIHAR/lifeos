import { api } from "@/lib/api";

export type MetricKey = "tasks_done" | "habit_rate" | "coding" | "spending" | "notes" | "steps";

export type Series = { key: MetricKey; label: string; unit: "count" | "ratio" | "money"; values: (number | null)[]; total: number; mean: number };
export type Correlation = { pair: [MetricKey, MetricKey]; r: number; days: number; strength: "moderate" | "strong"; direction: "together" | "opposite"; with_a: number; without_a: number; summary: string };
export type Month = { month: string; tasks_done: number; habit_rate: number | null; coding_days: number; spent: number; income: number; notes: number };
export type GoalForecast = {
  id: string;
  title: string;
  ratio: number;
  expected_ratio?: number;
  target_date?: string;
  projected_date?: string;
  needed_per_week?: number;
  unit?: string;
  status: "done" | "on_track" | "at_risk" | "behind" | "no_deadline" | "not_started";
  summary: string;
};
export type Insights = {
  from: string;
  to: string;
  days: string[];
  active_days: number;
  enough_data: boolean;
  currency: string;
  series: Series[];
  weekdays: Record<MetricKey, (number | null)[]>;
  correlations: Correlation[];
  months: Month[];
  goals: GoalForecast[];
};

export const insightsApi = { get: (days: number) => api<Insights>(`/insights?days=${days}`) };

// One fixed colour per metric, in the categorical order, so a metric looks the same everywhere.
export const metricColor: Record<MetricKey, string> = {
  tasks_done: "var(--cat-blue)",
  habit_rate: "var(--cat-orange)",
  coding: "var(--cat-aqua)",
  spending: "var(--cat-yellow)",
  notes: "var(--cat-magenta)",
  steps: "var(--cat-green)",
};
