"use client";

import { useEffect, useState } from "react";
import { SettingsNav } from "@/components/settings-nav";
import { api, ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";

type ErrorEvent = { id: string; source: "api" | "worker" | "web"; route: string; message: string; count: number; first_seen: string; last_seen: string; last_request_id: string | null };
type Status = { version: string; errors: ErrorEvent[] };

const sourceLabel = { api: "Server", worker: "Background job", web: "Browser" };

// Owner-only: the API answers 404 for everyone else.
export default function SystemPage() {
  const [status, setStatus] = useState<Status | null>(null);
  const [denied, setDenied] = useState(false);

  const load = () =>
    api<Status>("/system")
      .then(setStatus)
      .catch((e) => {
        if (e instanceof ApiRequestError && e.status === 404) setDenied(true);
      });
  useEffect(() => {
    load();
  }, []);

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <SettingsNav />
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">System</h1>
        <p className="mt-1 text-sm text-zinc-500">
          {denied ? "Only the owner of this LifeOS server can see this page." : `Running version ${status?.version ?? "…"}. Alerts reach you as "System alerts" notifications.`}
        </p>
      </div>
      {status && (
        <section>
          <div className="flex items-baseline justify-between">
            <h2 className="text-sm font-medium">Errors</h2>
            {status.errors.length > 0 && (
              <button onClick={() => api("/system/errors", { method: "DELETE" }).then(load)} className="text-xs text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
                Clear all
              </button>
            )}
          </div>
          {status.errors.length === 0 && <p className="mt-2 text-sm text-zinc-500">No errors recorded. 🎉</p>}
          <ul className="mt-2 divide-y divide-zinc-100 dark:divide-zinc-900">
            {status.errors.map((e) => (
              <li key={e.id} className="py-3 text-sm">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <span className="font-medium">
                    <span className="mr-2 rounded border border-zinc-200 px-1.5 py-0.5 text-xs font-normal text-zinc-500 dark:border-zinc-700">{sourceLabel[e.source]}</span>
                    {e.route}
                  </span>
                  <span className="text-xs text-zinc-500">
                    {e.count}× · last {timeAgo(e.last_seen)}
                  </span>
                </div>
                <p className="mt-1 break-words font-mono text-xs text-zinc-600 dark:text-zinc-400">{e.message}</p>
                {e.last_request_id && <p className="mt-0.5 text-xs text-zinc-400">request {e.last_request_id}</p>}
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
