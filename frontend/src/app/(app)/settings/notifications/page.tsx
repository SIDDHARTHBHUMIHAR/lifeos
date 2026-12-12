"use client";

import { useEffect, useState } from "react";
import { SettingsNav } from "@/components/settings-nav";
import { ApiRequestError } from "@/lib/api";
import { type Channel, type NotificationPreferences, type PushConfig, notificationApi } from "@/lib/notifications";
import { type PushState, disablePush, enablePush, pushState } from "@/lib/push";

const pushHelp: Record<PushState, string> = {
  unsupported: "This browser doesn't support push notifications.",
  "needs-install": "On iPhone and iPad, add LifeOS to your Home Screen (Share → Add to Home Screen), open it from there, then turn push on.",
  denied: "Notifications are blocked for LifeOS in this browser. Allow them in the browser's site settings, then come back here.",
  off: "Get reminders on this device even when LifeOS is closed.",
  on: "This device receives push notifications.",
};

export default function NotificationSettingsPage() {
  const [prefs, setPrefs] = useState<NotificationPreferences | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [push, setPush] = useState<PushConfig | null>(null);
  const [device, setDevice] = useState<PushState | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    notificationApi.preferences().then(setPrefs).catch((e: Error) => setMessage(e.message));
    notificationApi.pushConfig().then(setPush).catch(() => {});
    pushState().then(setDevice).catch(() => setDevice("unsupported"));
  }, []);

  async function togglePush() {
    if (!push?.public_key) return;
    setBusy(true);
    setMessage(null);
    try {
      setDevice(device === "on" ? await disablePush() : await enablePush(push.public_key));
      setPush(await notificationApi.pushConfig());
    } catch (e) {
      setMessage(e instanceof ApiRequestError ? e.error.message : "Couldn't change push on this device");
    } finally {
      setBusy(false);
    }
  }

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
      const where = ["the bell", r.email_configured && "your inbox", device === "on" && "this device"].filter(Boolean).join(", ");
      setMessage(`Test sent: check ${where}.`);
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

      {push?.enabled && device && (
        <section className="flex flex-col gap-3 rounded-xl border border-zinc-200 p-4 sm:flex-row sm:items-center sm:justify-between dark:border-zinc-800">
          <div>
            <div className="text-sm font-medium">Push on this device</div>
            <p className="mt-0.5 text-sm text-zinc-500">
              {pushHelp[device]}
              {push.devices > 0 && ` ${push.devices} device${push.devices === 1 ? "" : "s"} signed up in total.`}
            </p>
          </div>
          {(device === "on" || device === "off") && (
            <button
              onClick={togglePush}
              disabled={busy}
              className={`shrink-0 rounded-lg px-3.5 py-2 text-sm font-medium disabled:opacity-50 ${device === "on" ? "border border-zinc-300 dark:border-zinc-700" : "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900"}`}
            >
              {busy ? "…" : device === "on" ? "Turn off" : "Turn on"}
            </button>
          )}
        </section>
      )}

      {prefs && (
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-zinc-200 text-left text-xs text-zinc-500 dark:border-zinc-800">
              <th className="py-2 font-normal">Notification</th>
              <th className="w-20 text-center font-normal">In app</th>
              <th className="w-20 text-center font-normal">Email</th>
              {prefs.push_configured && <th className="w-20 text-center font-normal">Push</th>}
            </tr>
          </thead>
          <tbody>
            {prefs.kinds.map((k) => (
              <tr key={k.kind} className="border-b border-zinc-100 dark:border-zinc-900">
                <td className="py-3">{k.label}</td>
                {(prefs.push_configured ? (["in_app", "email", "push"] as const) : (["in_app", "email"] as const)).map((ch) => (
                  <td key={ch} className="text-center">
                    <input
                      type="checkbox"
                      checked={prefs.channels[k.kind]?.[ch] ?? false}
                      onChange={() => toggle(k.kind, ch)}
                      aria-label={`${k.label}: ${ch === "in_app" ? "in app" : ch}`}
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
