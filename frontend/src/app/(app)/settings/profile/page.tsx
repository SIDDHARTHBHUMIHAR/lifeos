"use client";

import { useState } from "react";
import { AccountData } from "@/components/account-data";
import { SettingsNav } from "@/components/settings-nav";
import { api, ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";

const currencies = ["INR", "USD", "EUR", "GBP", "AED", "SGD", "AUD", "CAD", "JPY"];
const input =
  "w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export default function ProfileSettingsPage() {
  const { user, refresh } = useAuth();
  const [name, setName] = useState(user?.display_name ?? "");
  const [timezone, setTimezone] = useState(user?.profile?.timezone ?? "UTC");
  const [currency, setCurrency] = useState(user?.profile?.currency ?? "INR");
  const [message, setMessage] = useState<string | null>(null);
  const zones = typeof Intl.supportedValuesOf === "function" ? Intl.supportedValuesOf("timeZone") : [timezone];
  const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setMessage(null);
    try {
      await api("/users/me", { method: "PATCH", body: JSON.stringify({ display_name: name, timezone, currency }) });
      await refresh();
      setMessage("Saved.");
    } catch (err) {
      setMessage(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not save");
    }
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <SettingsNav />
      <h1 className="text-2xl font-semibold tracking-tight">Profile</h1>
      <form onSubmit={save} className="flex max-w-md flex-col gap-4">
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="font-medium">Name</span>
          <input value={name} onChange={(e) => setName(e.target.value)} className={input} />
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="font-medium">Timezone</span>
          <select value={timezone} onChange={(e) => setTimezone(e.target.value)} className={input}>
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
          <span className="text-xs text-zinc-500">
            Dates, reminders and streaks use this.{" "}
            {browserZone !== timezone && (
              <button type="button" onClick={() => setTimezone(browserZone)} className="underline">
                Use this device&apos;s ({browserZone})
              </button>
            )}
          </span>
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="font-medium">Currency</span>
          <select value={currency} onChange={(e) => setCurrency(e.target.value)} className={input}>
            {Array.from(new Set([currency, ...currencies])).map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
          <span className="text-xs text-zinc-500">Changing currency doesn&apos;t convert amounts you&apos;ve already recorded.</span>
        </label>
        <div className="flex items-center gap-3">
          <button className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Save</button>
          {message && <span className="text-sm text-zinc-500">{message}</span>}
        </div>
      </form>
      {user && <AccountData email={user.email} />}
    </div>
  );
}
