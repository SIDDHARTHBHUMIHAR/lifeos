"use client";

import { useEffect } from "react";
import { API_URL, ApiRequestError } from "@/lib/api";

// Sends uncaught browser errors to the server's error tracking (Settings → System). At most a
// few distinct messages per page load, so a loop can't flood it; no user data is sent.
export function ErrorReporter() {
  useEffect(() => {
    if (process.env.NODE_ENV !== "production") return;
    const sent = new Set<string>();
    const report = (message: string) => {
      if (!message || sent.size >= 5 || sent.has(message)) return;
      sent.add(message);
      fetch(`${API_URL}/client-errors`, {
        method: "POST",
        credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ message: message.slice(0, 500), path: location.pathname }),
        keepalive: true,
      }).catch(() => {});
    };
    const onError = (e: ErrorEvent) => report(e.error instanceof Error ? `${e.error.name}: ${e.error.message}` : e.message);
    const onRejection = (e: PromiseRejectionEvent) =>
      // Being offline (or a change queued for later) is expected, not a bug.
      !(e.reason instanceof ApiRequestError && e.reason.status === 0) &&
      report(e.reason instanceof Error ? `Unhandled rejection: ${e.reason.name}: ${e.reason.message}` : `Unhandled rejection: ${String(e.reason)}`);
    window.addEventListener("error", onError);
    window.addEventListener("unhandledrejection", onRejection);
    return () => {
      window.removeEventListener("error", onError);
      window.removeEventListener("unhandledrejection", onRejection);
    };
  }, []);
  return null;
}
