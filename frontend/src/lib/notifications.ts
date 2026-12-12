import { api } from "@/lib/api";

export type AppNotification = {
  id: string;
  kind: string;
  title: string;
  body: string | null;
  link: string | null;
  read_at: string | null;
  email_status: "pending" | "sent" | "failed" | "skipped" | null;
  created_at: string;
};

export type Channel = { in_app: boolean; email: boolean };

export type NotificationPreferences = {
  channels: Record<string, Channel>;
  digest_enabled: boolean;
  digest_hour: number;
  kinds: { kind: string; label: string }[];
  email_configured: boolean;
};

export const notificationApi = {
  list: (unreadOnly = false) => api<AppNotification[]>(`/notifications?limit=30${unreadOnly ? "&unread=true" : ""}`),
  unreadCount: () => api<{ unread: number }>("/notifications/unread-count"),
  markRead: (id: string) => api<void>(`/notifications/${id}/read`, { method: "POST" }),
  markAllRead: () => api<void>("/notifications/read-all", { method: "POST" }),
  remove: (id: string) => api<void>(`/notifications/${id}`, { method: "DELETE" }),
  preferences: () => api<NotificationPreferences>("/notifications/preferences"),
  updatePreferences: (body: Partial<Pick<NotificationPreferences, "channels" | "digest_enabled" | "digest_hour">>) =>
    api<NotificationPreferences>("/notifications/preferences", { method: "PUT", body: JSON.stringify(body) }),
  sendTest: () => api<{ email_configured: boolean }>("/notifications/test", { method: "POST" }),
};
