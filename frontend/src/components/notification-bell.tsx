"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { timeAgo } from "@/lib/format";
import { type AppNotification, notificationApi } from "@/lib/notifications";

const POLL_MS = 60_000;

export function NotificationBell({ align = "right" }: { align?: "left" | "right" }) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [unread, setUnread] = useState(0);
  const [items, setItems] = useState<AppNotification[] | null>(null);
  const panel = useRef<HTMLDivElement>(null);

  const refreshCount = useCallback(() => {
    notificationApi.unreadCount().then((r) => setUnread(r.unread)).catch(() => {});
  }, []);

  // Poll the unread count; pause while the tab is hidden.
  useEffect(() => {
    refreshCount();
    const id = setInterval(() => document.visibilityState === "visible" && refreshCount(), POLL_MS);
    const onVisible = () => document.visibilityState === "visible" && refreshCount();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [refreshCount]);

  useEffect(() => {
    if (!open) return;
    notificationApi.list().then(setItems).catch(() => setItems([]));
    const close = (e: MouseEvent | KeyboardEvent) => {
      if (e instanceof KeyboardEvent ? e.key === "Escape" : !panel.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
    };
  }, [open]);

  async function openItem(n: AppNotification) {
    if (!n.read_at) {
      await notificationApi.markRead(n.id).catch(() => {});
      refreshCount();
    }
    setOpen(false);
    if (n.link) router.push(n.link);
  }

  async function readAll() {
    await notificationApi.markAllRead();
    setItems((all) => all?.map((n) => ({ ...n, read_at: n.read_at ?? new Date().toISOString() })) ?? null);
    setUnread(0);
  }

  return (
    <div ref={panel} className="relative">
      <button
        onClick={() => setOpen((o) => !o)}
        aria-label={unread ? `Notifications, ${unread} unread` : "Notifications"}
        aria-expanded={open}
        className="relative flex h-8 w-8 items-center justify-center rounded-lg text-zinc-500 hover:bg-zinc-100 hover:text-zinc-900 dark:hover:bg-zinc-900 dark:hover:text-zinc-100"
      >
        <svg aria-hidden viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
          <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
          <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
        </svg>
        {unread > 0 && (
          <span className="absolute -right-0.5 -top-0.5 min-w-4 rounded-full bg-red-600 px-1 text-center text-[10px] font-semibold leading-4 text-white">
            {unread > 99 ? "99+" : unread}
          </span>
        )}
      </button>

      {open && (
        <div
          className={`absolute ${align === "left" ? "left-0" : "right-0"} z-50 mt-2 w-[min(22rem,calc(100vw-2rem))] animate-rise rounded-xl border border-zinc-200 bg-white shadow-2xl shadow-black/60 backdrop-blur-xl dark:border-white/10 dark:bg-[#0e0e16]/95`}
        >
          <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-2.5 dark:border-zinc-800">
            <span className="text-sm font-semibold">Notifications</span>
            {unread > 0 && (
              <button onClick={readAll} className="text-xs text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
                Mark all read
              </button>
            )}
          </div>
          <ul className="max-h-96 overflow-y-auto">
            {items === null && <li className="px-4 py-6 text-center text-sm text-zinc-500">Loading…</li>}
            {items?.length === 0 && <li className="px-4 py-6 text-center text-sm text-zinc-500">You&apos;re all caught up.</li>}
            {items?.map((n) => (
              <li key={n.id}>
                <button onClick={() => openItem(n)} className="flex w-full gap-3 px-4 py-3 text-left hover:bg-zinc-50 dark:hover:bg-zinc-900">
                  <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${n.read_at ? "bg-transparent" : "bg-red-600"}`} aria-hidden />
                  <span className="min-w-0">
                    <span className={`block text-sm ${n.read_at ? "text-zinc-500" : "font-medium"}`}>{n.title}</span>
                    {n.body && <span className="mt-0.5 line-clamp-2 block text-xs text-zinc-500">{n.body}</span>}
                    <span className="mt-0.5 block text-xs text-zinc-400">{timeAgo(n.created_at)}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <div className="border-t border-zinc-200 px-4 py-2 text-right dark:border-zinc-800">
            <Link href="/settings/notifications" onClick={() => setOpen(false)} className="text-xs text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Notification settings
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}
