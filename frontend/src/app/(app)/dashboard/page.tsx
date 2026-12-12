"use client";

import { ApiStatus } from "@/components/api-status";
import { useAuth } from "@/lib/auth";

// Placeholder widgets until each module lands (SOP §6.1).
const upcoming = [
  { title: "Tasks", phase: "Phase 3" },
  { title: "GitHub activity", phase: "Phase 2" },
  { title: "LeetCode progress", phase: "Phase 2" },
  { title: "Habits", phase: "Phase 3" },
  { title: "Monthly expenses", phase: "Phase 4" },
];

export default function DashboardPage() {
  const { user } = useAuth();

  return (
    <div className="flex flex-col gap-8">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Welcome, {user?.display_name}</h1>
        <p className="mt-1 text-sm text-zinc-500">
          {new Date().toLocaleDateString(undefined, {
            weekday: "long",
            month: "long",
            day: "numeric",
            timeZone: user?.profile?.timezone,
          })}
        </p>
      </div>

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {upcoming.map((w) => (
          <div key={w.title} className="rounded-xl border border-dashed border-zinc-300 p-4 dark:border-zinc-700">
            <div className="text-sm font-medium">{w.title}</div>
            <div className="mt-1 text-xs text-zinc-500">Coming in {w.phase}</div>
          </div>
        ))}
        <ApiStatus />
      </div>
    </div>
  );
}
