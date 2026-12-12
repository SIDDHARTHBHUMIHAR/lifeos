"use client";

import { useEffect, useState } from "react";
import { SettingsNav } from "@/components/settings-nav";
import { ApiRequestError } from "@/lib/api";
import { type Channel, type NotificationPreferences, notificationApi } from "@/lib/notifications";

export default function NotificationSettingsPage() {
  const [prefs, setPrefs] = useState<NotificationPreferences | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    notificationApi.preferences().then(setPrefs).catch((e: Error) => setMessage(e.message));
  }, []);

  async function save(patch: Parameters<typeof notificationApi.updatePreferences>[0]) {
    try {
      setPrefs(await notificationApi.updatePreferences(patch));
    } catch (e) {
      setMessage(e instanceof Error ? e.message : "Could not save");
    }
  }

  function toggle(kind: string, channel: keyof Channel) {
    if (!prefs) return;
    const current = prefs.channels[kind];
    save({ channels: { [kind]: { ...current, [channel]: !current[channel] } } });
  }

  async function sendTest() {
    setMessage(null);
    try {
      const r = await notificationApi.sendTest();
      setMessage(r.email_configured ? "Test sent: check the bell and your inbox." : "Test sent to the bell. Email isn't configured on this server.");
    } catch (e) {
      setMessage(e instanceof ApiRequestError ? e.error.message : "Could not send");
    }
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <SettingsNav />
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Notifications</h1>
        <p className="mt-1 text-sm text-zinc-500">Choose what reaches you, and where.</p>
      </div>

      {prefs && !prefs.email_configured && (
        <p className="rounded-lg bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-300">
          Email isn&apos;t configured on this server (SMTP settings), so only in-app notifications are delivered.
        </p>
      )}

      {prefs && (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500 dark:border-zinc-800">
              <th className="py-2 font-normal">Notification</th>
              <th className="w-24 text-center font-normal">In app</th>
              <th className="w-24 text-center font-normal">Email</th>
            </tr>
          </thead>
          <tbody>
            {prefs.kinds.map((k) => (
              <tr key={k.kind} className="border-b border-zinc-100 dark:border-zinc-900">
                <td className="py-3">{k.label}</td>
                {(["in_app", "email"] as const).map((ch) => (
                  <td key={ch} className="text-center">
                    <input
                      type="checkbox"
                      checked={prefs.channels[k.kind]?.[ch] ?? false}
                      onChange={() => toggle(k.kind, ch)}
                      aria-label={`${k.label}: ${ch === "in_app" ? "in app" : "email"}`}
                      className="h-4 w-4 accent-zinc-900 dark:accent-zinc-100"
                    />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}

      {prefs && (
        <section className="flex flex-col gap-3 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
          <label className="flex items-center gap-2 text-sm font-medium">
            <input
              type="checkbox"
              checked={prefs.digest_enabled}
              onChange={() => save({ digest_enabled: !prefs.digest_enabled })}
              className="h-4 w-4 accent-zinc-900 dark:accent-zinc-100"
            />
            Morning digest email
          </label>
          <p className="text-sm text-zinc-500">One email with today&apos;s events, tasks due and anything overdue.</p>
          <label className="flex items-center gap-2 text-sm text-zinc-500">
            Send at
            <select
              value={prefs.digest_hour}
              disabled={!prefs.digest_enabled}
              onChange={(e) => save({ digest_hour: Number(e.target.value) })}
              className="rounded-lg border border-zinc-300 bg-transparent px-2 py-1 disabled:opacity-50 dark:border-zinc-700"
            >
              {Array.from({ length: 24 }, (_, h) => (
                <option key={h} value={h}>
                  {String(h).padStart(2, "0")}:00
                </option>
              ))}
            </select>
            in your timezone
          </label>
        </section>
      )}

      <div className="flex items-center gap-3">
        <button onClick={sendTest} className="rounded-lg border border-zinc-300 px-3.5 py-2 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
          Send a test notification
        </button>
        {message && <span className="text-sm text-zinc-500">{message}</span>}
      </div>
    </div>
  );
}
