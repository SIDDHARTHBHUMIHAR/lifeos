"use client";

import { useEffect } from "react";
import { ApiRequestError } from "@/lib/api";
import { counts, flush } from "@/lib/outbox";
import { notice } from "@/lib/offline";

// Replays changes made offline: when the connection returns, when the app opens, and every
// 30 seconds while something is waiting.
export function OutboxSync() {
  useEffect(() => {
    const run = async () => {
      if (!navigator.onLine) return;
      const { queued } = await counts();
      if (queued === 0) return;
      const applied = await flush();
      if (applied > 0) notice(`Synced ${applied} change${applied === 1 ? "" : "s"} made offline. Refresh to see them everywhere.`);
    };
    // Screens that don't handle errors still tell the user their change was kept offline.
    const onRejection = (e: PromiseRejectionEvent) => {
      if (e.reason instanceof ApiRequestError && e.reason.status === 0) {
        notice(e.reason.error.message);
        e.preventDefault();
      }
    };
    window.addEventListener("unhandledrejection", onRejection);
    run();
    window.addEventListener("online", run);
    const timer = setInterval(run, 30_000);
    return () => {
      window.removeEventListener("online", run);
      window.removeEventListener("unhandledrejection", onRejection);
      clearInterval(timer);
    };
  }, []);
  return null;
}
