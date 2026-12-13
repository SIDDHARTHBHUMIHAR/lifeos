import { API_URL, api } from "@/lib/api";

export type MetricKey = "steps" | "distance_km" | "active_kcal" | "exercise_min" | "stand_hours" | "flights" | "sleep_hours" | "resting_hr" | "weight_kg";
export type Metric = { key: MetricKey; label: string; unit: string; habit: boolean };
export type Day = { day: string; updated_at?: string } & Partial<Record<MetricKey, number | null>>;
export type Goals = { steps: number; active_kcal: number; exercise_min: number; stand_hours: number; sleep_hours: number };
export type Summary = {
  goals: Goals;
  metrics: Metric[];
  today: Day | null;
  days: Day[];
  averages: Partial<Record<MetricKey, number | null>>;
  step_streak: number;
  last_import: string | null;
};
export type Token = { id: string; name: string; prefix: string; scopes: string[]; last_used_at: string | null; created_at: string };

export const fitnessApi = {
  summary: (days = 30) => api<Summary>(`/fitness?days=${days}`),
  setGoals: (g: Goals) => api<Goals>("/fitness/goals", { method: "PUT", body: JSON.stringify(g) }),
  tokens: () => api<Token[]>("/tokens"),
  createToken: (name: string) => api<{ token: Token; secret: string }>("/tokens", { method: "POST", body: JSON.stringify({ name, scopes: ["health:write"] }) }),
  deleteToken: (id: string) => api<void>(`/tokens/${id}`, { method: "DELETE" }),
};

/** The full address the iPhone Shortcut posts to. */
export const importURL = () => new URL(`${API_URL}/fitness/import`, typeof window === "undefined" ? "http://localhost" : window.location.origin).toString();

export const formatMetric = (key: MetricKey, v: number | null | undefined): string => {
  if (v == null) return "—";
  switch (key) {
    case "steps":
    case "flights":
      return Math.round(v).toLocaleString();
    case "distance_km":
      return `${v.toFixed(1)} km`;
    case "active_kcal":
      return `${Math.round(v)} kcal`;
    case "exercise_min":
      return `${Math.round(v)} min`;
    case "stand_hours":
      return `${Math.round(v)} h`;
    case "sleep_hours": {
      const h = Math.floor(v);
      return `${h}h ${String(Math.round((v - h) * 60)).padStart(2, "0")}m`;
    }
    case "resting_hr":
      return `${Math.round(v)} bpm`;
    case "weight_kg":
      return `${v.toFixed(1)} kg`;
  }
};
