"use client";

import { useState } from "react";
import { API_URL, ApiRequestError, api } from "@/lib/api";
import { clearOfflineData } from "@/lib/offline";
import { forgetDevice } from "@/lib/push";

// "Your data": export everything, or delete the account (SOP §13).
export function AccountData({ email }: { email: string }) {
  const [open, setOpen] = useState(false);
  const [secret, setSecret] = useState("");
  const [sure, setSure] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function remove(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await forgetDevice();
      // The same field is the password, or the email for accounts created through GitHub.
      await api<void>("/users/me", { method: "DELETE", body: JSON.stringify({ password: secret, email: secret }) });
      await clearOfflineData();
      // A full reload, not a client navigation: it drops every bit of in-memory state of an
      // account that no longer exists.
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination
      window.location.href = "/login?deleted=1";
    } catch (err) {
      setError(err instanceof ApiRequestError ? err.error.message : "Couldn't delete the account");
      setBusy(false);
    }
  }

  return (
    <section className="flex flex-col gap-4 border-t border-zinc-200 pt-6 dark:border-zinc-800">
      <div>
        <h2 className="text-lg font-semibold tracking-tight">Your data</h2>
        <p className="mt-1 text-sm text-zinc-500">Everything you keep in LifeOS belongs to you.</p>
      </div>
      <div className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-4 sm:flex-row sm:items-center sm:justify-between dark:border-zinc-800">
        <div>
          <div className="text-sm font-medium">Download my data</div>
          <p className="text-sm text-zinc-500">A ZIP with all your records (as JSON) and the documents you uploaded.</p>
        </div>
        <a
          href={`${API_URL}/users/me/export`}
          className="shrink-0 rounded-lg border border-zinc-300 px-3.5 py-2 text-center text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900"
        >
          Download
        </a>
      </div>
      <div className="rounded-xl border border-red-200 p-4 dark:border-red-900">
        <div className="text-sm font-medium text-red-700 dark:text-red-400">Delete account</div>
        <p className="mt-1 text-sm text-zinc-500">
          Permanently deletes {email} and everything in it: tasks, notes, money, documents, history. Connected services are disconnected. This can&apos;t
          be undone, so download your data first if you want a copy.
        </p>
        {!open ? (
          <button onClick={() => setOpen(true)} className="mt-3 rounded-lg border border-red-300 px-3.5 py-2 text-sm text-red-700 hover:bg-red-50 dark:border-red-800 dark:text-red-400 dark:hover:bg-red-950">
            Delete my account…
          </button>
        ) : (
          <form onSubmit={remove} className="mt-3 flex max-w-md flex-col gap-3">
            <label className="flex flex-col gap-1.5 text-sm">
              <span>Your password (or your email, if you signed up with GitHub)</span>
              <input
                type="password"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                autoComplete="current-password"
                className="w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-red-600 dark:border-zinc-700"
              />
            </label>
            <label className="flex items-start gap-2 text-sm">
              <input type="checkbox" checked={sure} onChange={() => setSure(!sure)} className="mt-0.5 h-4 w-4 accent-red-600" />
              I understand my account and all its data will be permanently deleted.
            </label>
            {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
            <div className="flex gap-2">
              <button disabled={!sure || !secret || busy} className="rounded-lg bg-red-600 px-3.5 py-2 text-sm font-medium text-white disabled:opacity-40">
                {busy ? "Deleting…" : "Delete permanently"}
              </button>
              <button type="button" onClick={() => setOpen(false)} className="rounded-lg border border-zinc-300 px-3.5 py-2 text-sm dark:border-zinc-700">
                Cancel
              </button>
            </div>
          </form>
        )}
      </div>
    </section>
  );
}
