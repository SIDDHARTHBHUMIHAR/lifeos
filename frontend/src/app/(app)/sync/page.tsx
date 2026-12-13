"use client";

import { useEffect, useState } from "react";
import { type Conflict, OUTBOX_EVENT, conflicts as loadConflicts, resolve } from "@/lib/outbox";

// Changes made offline that couldn't be applied as they were: either the record was changed
// elsewhere meanwhile (conflict), or the server refused the change.
export default function SyncPage() {
  const [items, setItems] = useState<Conflict[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const load = () => loadConflicts().then(setItems).catch(() => setItems([]));
    load();
    window.addEventListener(OUTBOX_EVENT, load);
    return () => window.removeEventListener(OUTBOX_EVENT, load);
  }, []);

  async function decide(c: Conflict, choice: "mine" | "theirs") {
    setError(null);
    try {
      await resolve(c, choice);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Couldn't apply that");
    }
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Sync conflicts</h1>
        <p className="mt-1 text-sm text-zinc-500">Changes you made offline that need a decision before they can be saved.</p>
      </div>
      {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
      {items && items.length === 0 && <p className="text-sm text-zinc-500">Nothing to resolve. Everything made offline has been saved.</p>}
      <ul className="flex flex-col gap-4">
        {items?.map((c) => {
          let mine: Record<string, unknown> = {};
          try {
            mine = c.body ? JSON.parse(c.body) : {};
          } catch {
            // not JSON
          }
          const fields = Object.keys(mine);
          return (
            <li key={c.id} className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <span className="font-medium">{c.label}</span>
                <span className="text-xs text-zinc-500">made offline {new Date(c.queuedAt).toLocaleString()}</span>
              </div>
              <p className="mt-1 text-sm text-zinc-500">
                {c.kind === "conflict" ? "This was changed on another device after you started editing." : `Not saved: ${c.message}.`}
              </p>
              {c.kind === "conflict" && c.current && fields.length > 0 && (
                <table className="mt-3 w-full text-left text-sm">
                  <thead className="text-xs text-zinc-500">
                    <tr>
                      <th className="py-1 font-normal">Field</th>
                      <th className="py-1 font-normal">Your change</th>
                      <th className="py-1 font-normal">Now on the server</th>
                    </tr>
                  </thead>
                  <tbody>
                    {fields.map((f) => (
                      <tr key={f} className="border-t border-zinc-100 align-top dark:border-zinc-900">
                        <td className="py-1.5 pr-3 text-zinc-500">{f.replace(/_/g, " ")}</td>
                        <td className="py-1.5 pr-3 break-words">{String(mine[f] ?? "–")}</td>
                        <td className="py-1.5 break-words">{String(c.current?.[f] ?? "–")}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
              <div className="mt-3 flex flex-wrap gap-2">
                {c.kind === "conflict" && (
                  <button onClick={() => decide(c, "mine")} className="rounded-lg bg-zinc-900 px-3.5 py-1.5 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
                    Keep mine
                  </button>
                )}
                <button onClick={() => decide(c, "theirs")} className="rounded-lg border border-zinc-300 px-3.5 py-1.5 text-sm dark:border-zinc-700">
                  {c.kind === "conflict" ? "Keep theirs" : "Discard"}
                </button>
              </div>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
