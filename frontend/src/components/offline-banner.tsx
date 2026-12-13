"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { NOTICE_EVENT, OFFLINE_EVENT } from "@/lib/offline";
import { OUTBOX_EVENT, counts } from "@/lib/outbox";

// OfflineBanner says when the page shows saved (possibly stale) data, and relays one-off
// notices such as "can't sign out while offline".
export function OfflineBanner() {
  const [offline, setOffline] = useState(false);
  const [savedAt, setSavedAt] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [pending, setPending] = useState({ queued: 0, conflicts: 0 });

  useEffect(() => {
    const goOffline = () => setOffline(true);
    const goOnline = () => {
      setOffline(false);
      setSavedAt(null);
    };
    const onSaved = (e: Event) => {
      setOffline(true);
      const at = (e as CustomEvent<string | null>).detail;
      // Show the oldest timestamp on screen: that's how stale the page can be.
      if (at) setSavedAt((cur) => (cur && cur < at ? cur : at));
    };
    let timer: ReturnType<typeof setTimeout> | undefined;
    const onNotice = (e: Event) => {
      setMessage((e as CustomEvent<string>).detail);
      clearTimeout(timer);
      timer = setTimeout(() => setMessage(null), 6000);
    };
    const onOutbox = (e: Event) => setPending((e as CustomEvent<{ queued: number; conflicts: number }>).detail);
    counts().then(setPending);
    window.addEventListener(OUTBOX_EVENT, onOutbox);
    if (!navigator.onLine) goOffline();
    window.addEventListener("offline", goOffline);
    window.addEventListener("online", goOnline);
    window.addEventListener(OFFLINE_EVENT, onSaved);
    window.addEventListener(NOTICE_EVENT, onNotice);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("offline", goOffline);
      window.removeEventListener("online", goOnline);
      window.removeEventListener(OFFLINE_EVENT, onSaved);
      window.removeEventListener(NOTICE_EVENT, onNotice);
      window.removeEventListener(OUTBOX_EVENT, onOutbox);
    };
  }, []);

  if (!offline && !message && pending.queued === 0 && pending.conflicts === 0) return null;
  const when = savedAt ? new Date(savedAt) : null;
  const label = when
    ? when.toDateString() === new Date().toDateString()
      ? when.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
      : when.toLocaleString(undefined, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })
    : null;
  return (
    <div role="status" className="border-b border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900 dark:bg-amber-950 dark:text-amber-200">
      <div className="mx-auto max-w-6xl px-4 py-2 text-sm">
        {message ??
          (offline
            ? label
              ? `You're offline. Showing data saved at ${label}. Tasks, notes, habits, money and events you change are kept on this device and synced later.`
              : "You're offline. Tasks, notes, habits, money and events you change are kept on this device and synced later."
            : null)}
        {pending.queued > 0 && (
          <span className="block">
            {pending.queued} change{pending.queued === 1 ? "" : "s"} waiting to sync.
          </span>
        )}
        {pending.conflicts > 0 && (
          <Link href="/sync" className="block font-medium underline">
            {pending.conflicts} change{pending.conflicts === 1 ? " needs" : "s need"} your decision →
          </Link>
        )}
      </div>
    </div>
  );
}
