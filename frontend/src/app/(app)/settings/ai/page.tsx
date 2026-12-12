"use client";

import { useEffect, useState } from "react";
import { SettingsNav } from "@/components/settings-nav";
import { type Action, type AISettings, type AIStatus, assistantApi, toolLabels } from "@/lib/assistant";
import { timeAgo } from "@/lib/format";

const modules = [
  { key: "planning", label: "Planning", description: "Tasks, calendar, goals and habits" },
  { key: "developer", label: "Developer", description: "GitHub and LeetCode activity" },
  { key: "finance", label: "Finance", description: "Transactions, budgets and subscriptions" },
  { key: "knowledge", label: "Knowledge", description: "Notes, bookmarks, learning list and documents" },
];

const statusTone: Record<Action["status"], string> = {
  executed: "text-zinc-500",
  approved: "text-emerald-700 dark:text-emerald-400",
  pending_approval: "text-amber-700 dark:text-amber-400",
  rejected: "text-zinc-500",
  denied: "text-red-600 dark:text-red-400",
  failed: "text-red-600 dark:text-red-400",
};

export default function AISettingsPage() {
  const [settings, setSettings] = useState<AISettings | null>(null);
  const [status, setStatus] = useState<AIStatus | null>(null);
  const [actions, setActions] = useState<Action[]>([]);

  useEffect(() => {
    assistantApi.settings().then(setSettings).catch(() => {});
    assistantApi.status().then(setStatus).catch(() => {});
    assistantApi.actions().then(setActions).catch(() => {});
  }, []);

  const save = (patch: Partial<AISettings>) => assistantApi.updateSettings(patch).then(setSettings);

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <SettingsNav />
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">AI assistant</h1>
        <p className="mt-1 text-sm text-zinc-500">
          {status?.configured ? `Provider model: ${status.model} · up to ${status.daily_limit} messages a day.` : "No AI provider is configured on this server."}
        </p>
      </div>

      {settings && (
        <>
          <label className="flex items-center gap-2 text-sm font-medium">
            <input type="checkbox" checked={settings.enabled} onChange={() => save({ enabled: !settings.enabled })} className="h-4 w-4 accent-zinc-900 dark:accent-zinc-100" />
            Assistant enabled
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              checked={settings.weekly_report}
              onChange={() => save({ weekly_report: !settings.weekly_report })}
              className="mt-0.5 h-4 w-4 accent-zinc-900 dark:accent-zinc-100"
            />
            <span>
              <span className="font-medium">Weekly report</span>
              <span className="block text-xs text-zinc-500">
                Every Sunday at 18:00 your time, a review of the week is saved to your notes. Choose whether it&apos;s also emailed under Settings → Notifications.
              </span>
            </span>
          </label>
          <section>
            <h2 className="text-sm font-medium">What the assistant may read</h2>
            <p className="mt-1 text-xs text-zinc-500">
              Data from these areas is sent to the AI provider only when a question needs it. Changes always wait for your approval.
            </p>
            <ul className="mt-3 flex flex-col gap-2">
              {modules.map((m) => {
                const on = settings.allowed_modules.includes(m.key);
                return (
                  <li key={m.key}>
                    <label className="flex items-start gap-3 rounded-lg border border-zinc-200 p-3 text-sm dark:border-zinc-800">
                      <input
                        type="checkbox"
                        checked={on}
                        disabled={!settings.enabled}
                        onChange={() => save({ allowed_modules: on ? settings.allowed_modules.filter((x) => x !== m.key) : [...settings.allowed_modules, m.key] })}
                        className="mt-0.5 h-4 w-4 accent-zinc-900 dark:accent-zinc-100"
                      />
                      <span>
                        <span className="font-medium">{m.label}</span>
                        <span className="block text-xs text-zinc-500">{m.description}</span>
                      </span>
                    </label>
                  </li>
                );
              })}
            </ul>
          </section>
        </>
      )}

      <section>
        <h2 className="text-sm font-medium">Recent activity</h2>
        <p className="mt-1 text-xs text-zinc-500">Every tool the assistant used, for your records.</p>
        {actions.length === 0 && <p className="mt-2 text-sm text-zinc-500">Nothing yet.</p>}
        <ul className="mt-2 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
          {actions.map((a) => (
            <li key={a.id} className="flex items-baseline justify-between gap-3 py-2">
              <span className="min-w-0 truncate">{a.sensitive ? a.summary : (toolLabels[a.tool] ?? a.tool)}</span>
              <span className="flex shrink-0 gap-3 text-xs">
                <span className={statusTone[a.status]}>{a.status.replace("_", " ")}</span>
                <span className="text-zinc-500">{timeAgo(a.created_at)}</span>
              </span>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
