import { api } from "@/lib/api";
import type { Color } from "@/lib/tasks";

export type Habit = {
  id: string;
  goal_id: string | null;
  name: string;
  description: string | null;
  color: Color;
  schedule: "daily" | "weekdays" | "weekly";
  weekdays: number[];
  target_per_week: number | null;
  health_metric: string | null; // completes itself from Apple Health (Fitness)
  health_target: number | null;
  archived_at: string | null;
  recent_logs: string[];
  stats: {
    done_today: boolean;
    scheduled_today: boolean;
    current_streak: number;
    longest_streak: number;
    streak_unit: "day" | "week";
    this_week: number;
    completion_30d: number;
  };
};

export type HabitSummary = { due_today: number; done_today: number; habits: number };

export const habitApi = {
  list: () => api<Habit[]>("/habits"),
  summary: () => api<HabitSummary>("/habits/summary"),
  create: (body: Record<string, unknown>) => api<Habit>("/habits", { method: "POST", body: JSON.stringify(body) }),
  update: (id: string, body: Record<string, unknown>) => api<Habit>(`/habits/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  remove: (id: string) => api<void>(`/habits/${id}`, { method: "DELETE" }),
  setDone: (id: string, day: string, done: boolean) => api<Habit>(`/habits/${id}/logs/${day}`, { method: done ? "PUT" : "DELETE" }),
};
