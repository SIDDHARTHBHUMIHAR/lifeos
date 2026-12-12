import { api } from "@/lib/api";
import type { Color } from "@/lib/tasks";

export type Milestone = { id: string; goal_id: string; title: string; due_date: string | null; position: number; completed_at: string | null };

export type Goal = {
  id: string;
  title: string;
  description: string | null;
  kind: "milestone" | "numeric" | "coding";
  color: Color;
  target_value: number | null;
  current_value: number;
  unit: string | null;
  metric: "commits" | "problems_solved" | "active_days" | "github_contributions" | null;
  period: "week" | "month" | "custom" | null;
  start_date: string | null;
  target_date: string | null;
  status: "active" | "achieved" | "abandoned";
  achieved_at: string | null;
  milestones: Milestone[];
  progress: { value: number; target: number; ratio: number; from?: string; to?: string; days_left?: number };
};

export const metricLabels: Record<NonNullable<Goal["metric"]>, string> = {
  commits: "commits",
  problems_solved: "problems solved",
  active_days: "active coding days",
  github_contributions: "GitHub contributions",
};

export const goalApi = {
  list: () => api<Goal[]>("/goals"),
  create: (body: Record<string, unknown>) => api<Goal>("/goals", { method: "POST", body: JSON.stringify(body) }),
  update: (id: string, body: Record<string, unknown>) => api<Goal>(`/goals/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  remove: (id: string) => api<void>(`/goals/${id}`, { method: "DELETE" }),
  addMilestone: (id: string, title: string) => api<Goal>(`/goals/${id}/milestones`, { method: "POST", body: JSON.stringify({ title }) }),
  updateMilestone: (id: string, body: Record<string, unknown>) => api<Goal>(`/milestones/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  removeMilestone: (id: string) => api<Goal>(`/milestones/${id}`, { method: "DELETE" }),
};
