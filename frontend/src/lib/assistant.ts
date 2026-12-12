import { api } from "@/lib/api";

export type ToolCall = { id: string; type: string; function: { name: string; arguments: string } };
export type ChatMessage = { id: string; role: "user" | "assistant" | "tool"; content: string; tool_calls?: ToolCall[]; tool_call_id?: string; created_at: string };
export type Action = {
  id: string;
  tool: string;
  summary: string;
  status: "executed" | "pending_approval" | "approved" | "rejected" | "denied" | "failed";
  sensitive: boolean;
  error?: string;
  created_at: string;
  conversation_id: string | null;
};
export type Conversation = { id: string; title: string; created_at: string; updated_at: string };
export type ConversationDetail = Conversation & { messages: ChatMessage[]; pending_actions: Action[] };
export type AISettings = { enabled: boolean; allowed_modules: string[]; weekly_report: boolean };
export type Report = {
  id: string;
  kind: "weekly";
  period_start: string;
  period_end: string;
  note_id: string | null;
  ai_summary: boolean;
  complete: boolean;
  updated_at: string;
};

// One-click requests. The prompt is what's sent; ask= links (e.g. from the dashboard) use the key.
export const quickActions = {
  plan: {
    label: "Plan my day",
    prompt: "Plan my day: check today's agenda, overdue tasks and habits, then give me a short time-blocked plan for the rest of today, most important first.",
  },
  spending: {
    label: "Analyze my spending",
    prompt:
      "Analyze my spending: compare this month with last month and with my budgets, point out the biggest categories and anything unusual, and suggest 2–3 concrete ways to save.",
  },
} as const;
export type QuickAction = keyof typeof quickActions;
export type AIStatus = { configured: boolean; model: string; daily_limit: number };

export const toolLabels: Record<string, string> = {
  get_today_overview: "Checked today's agenda",
  list_tasks: "Looked up tasks",
  list_events: "Checked the calendar",
  list_goals_and_habits: "Checked goals & habits",
  get_developer_stats: "Checked coding activity",
  get_finance_summary: "Checked finances",
  list_transactions: "Looked up transactions",
  list_subscriptions: "Checked subscriptions",
  search_knowledge: "Searched notes",
  get_note: "Read a note",
};

export const assistantApi = {
  status: () => api<AIStatus>("/ai/status"),
  settings: () => api<AISettings>("/ai/settings"),
  updateSettings: (body: Partial<AISettings>) => api<AISettings>("/ai/settings", { method: "PUT", body: JSON.stringify(body) }),
  conversations: () => api<Conversation[]>("/ai/conversations"),
  create: () => api<Conversation>("/ai/conversations", { method: "POST" }),
  get: (id: string) => api<ConversationDetail>(`/ai/conversations/${id}`),
  remove: (id: string) => api<void>(`/ai/conversations/${id}`, { method: "DELETE" }),
  send: (id: string, content: string) =>
    api<{ messages: ChatMessage[]; pending_actions: Action[] }>(`/ai/conversations/${id}/messages`, { method: "POST", body: JSON.stringify({ content }) }),
  decide: (id: string, approve: boolean) =>
    api<{ action: Action; message: ChatMessage | null }>(`/ai/actions/${id}/${approve ? "approve" : "reject"}`, { method: "POST" }),
  actions: () => api<Action[]>("/ai/actions?limit=50"),
  reports: () => api<Report[]>("/ai/reports"),
  generateReport: () => api<Report>("/ai/reports/weekly", { method: "POST" }),
};
