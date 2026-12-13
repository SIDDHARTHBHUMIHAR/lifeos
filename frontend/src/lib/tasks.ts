import { api, versioned } from "@/lib/api";

export type Status = "todo" | "in_progress" | "blocked" | "done";
export type Color = "blue" | "orange" | "aqua" | "yellow" | "magenta" | "green" | "violet" | "red";

export type Recurrence = {
  freq: "daily" | "weekly" | "monthly" | "yearly";
  interval: number;
  weekdays?: number[];
  until?: string;
};

export type Task = {
  id: string;
  updated_at: string; // version for If-Match
  project_id: string | null;
  category_id: string | null;
  title: string;
  description: string | null;
  status: Status;
  priority: number;
  tags: string[];
  due_date: string | null;
  due_time: string | null;
  recurrence: Recurrence | null;
  series_id: string | null;
  position: number;
  completed_at: string | null;
  created_at: string;
};

export type Project = {
  id: string;
  name: string;
  description: string | null;
  color: Color;
  archived_at: string | null;
  open_tasks: number;
  done_tasks: number;
};

export type Category = { id: string; name: string; color: Color };

export type TaskStats = {
  open: number;
  in_progress: number;
  blocked: number;
  overdue: number;
  due_today: number;
  completed_7d: number;
  completion_history: { day: string; count: number }[];
};

export const statuses: { key: Status; label: string }[] = [
  { key: "todo", label: "To do" },
  { key: "in_progress", label: "In progress" },
  { key: "blocked", label: "Blocked" },
  { key: "done", label: "Done" },
];

export const priorities = ["None", "Low", "Medium", "High", "Urgent"];

export const colors: Color[] = ["blue", "orange", "aqua", "yellow", "magenta", "green", "violet", "red"];

export const colorVar = (c: Color | undefined) => `var(--cat-${c ?? "blue"})`;

// Text on a filled palette color: the lighter hues fall below 3:1 against white, so use dark ink.
export const onColor = (c: Color) => (c === "yellow" || c === "aqua" || c === "magenta" ? "#0b0b0b" : "#ffffff");

export const weekdayNames = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

// "Today" in the user's timezone, as YYYY-MM-DD.
export function todayIn(timezone?: string): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: timezone || undefined }).format(new Date());
}

export function formatDue(t: Pick<Task, "due_date" | "due_time">, today: string): string {
  if (!t.due_date) return "";
  const date = new Date(t.due_date + "T00:00:00Z");
  const diff = Math.round((date.getTime() - new Date(today + "T00:00:00Z").getTime()) / 86400000);
  const label =
    diff === 0
      ? "Today"
      : diff === 1
        ? "Tomorrow"
        : diff === -1
          ? "Yesterday"
          : date.toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC", ...(Math.abs(diff) > 300 ? { year: "numeric" } : {}) });
  return t.due_time ? `${label} ${t.due_time}` : label;
}

export function describeRecurrence(r: Recurrence | null): string {
  if (!r) return "";
  const unit = { daily: "day", weekly: "week", monthly: "month", yearly: "year" }[r.freq];
  const every = r.interval > 1 ? `Every ${r.interval} ${unit}s` : `Every ${unit}`;
  const days = r.freq === "weekly" && r.weekdays?.length ? ` on ${r.weekdays.map((d) => weekdayNames[d]).join(", ")}` : "";
  return `${every}${days}${r.until ? ` until ${r.until}` : ""}`;
}

export type TaskPatch = Partial<Omit<Task, "id" | "series_id" | "completed_at" | "created_at">>;

export const taskApi = {
  list: (query: string) => api<Task[]>(`/tasks?${query}`),
  create: (body: TaskPatch) => api<Task>("/tasks", { method: "POST", body: JSON.stringify(body) }),
  // version: the task's updated_at when it was loaded; a stale edit is refused (412) not applied.
  update: (id: string, body: TaskPatch, version?: string) =>
    api<{ task: Task; next?: Task }>(`/tasks/${id}`, { method: "PATCH", body: JSON.stringify(body), headers: versioned(version) }),
  complete: (id: string) => api<{ task: Task; next?: Task }>(`/tasks/${id}/complete`, { method: "POST" }),
  remove: (id: string) => api<void>(`/tasks/${id}`, { method: "DELETE" }),
  stats: () => api<TaskStats>("/tasks/stats"),
  projects: (includeArchived = false) => api<Project[]>(`/projects${includeArchived ? "?include_archived=true" : ""}`),
  categories: () => api<Category[]>("/task-categories"),
};
