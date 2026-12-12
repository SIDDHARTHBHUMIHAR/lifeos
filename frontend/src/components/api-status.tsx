"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";

type Checks = Record<string, string>;
type State = { kind: "loading" } | { kind: "ok"; checks: Checks } | { kind: "down"; message: string };

export function ApiStatus() {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    api<{ checks: Checks }>("/health/ready")
      .then((d) => setState({ kind: "ok", checks: d.checks }))
      .catch((e: Error) => setState({ kind: "down", message: e.message }));
  }, []);

  const dot =
    state.kind === "ok" ? "bg-emerald-500" : state.kind === "down" ? "bg-red-500" : "bg-zinc-400 animate-pulse";

  return (
    <div className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="flex items-center gap-2 text-sm font-medium">
        <span className={`h-2.5 w-2.5 rounded-full ${dot}`} />
        API {state.kind === "ok" ? "online" : state.kind === "down" ? "unreachable" : "checking…"}
      </div>
      {state.kind === "ok" && (
        <ul className="mt-2 text-sm text-zinc-500">
          {Object.entries(state.checks).map(([name, status]) => (
            <li key={name}>
              {name}: {status}
            </li>
          ))}
        </ul>
      )}
      {state.kind === "down" && <p className="mt-2 text-sm text-zinc-500">{state.message}</p>}
    </div>
  );
}
