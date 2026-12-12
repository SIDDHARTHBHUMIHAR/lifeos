"use client";

import { useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { SettingsNav } from "@/components/settings-nav";
import { api, ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { githubConnectURL, githubErrorMessage } from "@/lib/github";
import type { Integration, ProviderStatus, SyncRun } from "@/lib/integrations";

const providerInfo: Record<string, { name: string; description: string }> = {
  github: {
    name: "GitHub",
    description: "Repositories, commits, pull requests, issues, Actions runs and your contribution calendar.",
  },
  leetcode: { name: "LeetCode", description: "Solved problems, submission calendar and contests." },
};

export default function IntegrationsPage() {
  return (
    <Suspense>
      <Integrations />
    </Suspense>
  );
}

function Integrations() {
  const params = useSearchParams();
  const [providers, setProviders] = useState<ProviderStatus[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const flash = githubErrorMessage(params.get("github_error"));
  const connected = params.get("connected");

  const load = useCallback(() => {
    api<ProviderStatus[]>("/integrations")
      .then(setProviders)
      .catch((e: Error) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <SettingsNav />
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Integrations</h1>
        <p className="mt-1 text-sm text-zinc-500">Connect the services LifeOS keeps in sync. Data refreshes in the background every hour.</p>
      </div>

      {flash && <Banner tone="error">{flash}</Banner>}
      {connected && !flash && <Banner tone="ok">{providerInfo[connected]?.name ?? connected} connected. The first sync is running.</Banner>}
      {error && <Banner tone="error">{error}</Banner>}

      {providers === null && !error && <p className="text-sm text-zinc-500">Loading…</p>}
      {providers?.length === 0 && (
        <p className="text-sm text-zinc-500">No integrations are configured on this server yet.</p>
      )}
      {providers?.map((p) => <ProviderCard key={p.provider} status={p} onChange={load} />)}
    </div>
  );
}

function ProviderCard({ status, onChange }: { status: ProviderStatus; onChange: () => void }) {
  const info = providerInfo[status.provider] ?? { name: status.provider, description: "" };
  const integ = status.integration;
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);

  async function act(fn: () => Promise<unknown>, done: string) {
    setBusy(true);
    setMessage(null);
    try {
      await fn();
      setMessage(done);
      onChange();
    } catch (e) {
      setMessage(e instanceof ApiRequestError ? e.error.message : "Request failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="rounded-xl border border-zinc-200 p-5 dark:border-zinc-800">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="font-medium">{info.name}</h2>
          <p className="mt-1 text-sm text-zinc-500">{info.description}</p>
        </div>
        {!status.connected && status.provider === "github" && (
          <a href={githubConnectURL} className={primaryButton}>
            Connect GitHub
          </a>
        )}
      </div>
      {!status.connected && status.provider === "leetcode" && <LeetCodeConnect onDone={onChange} />}

      {integ && (
        <>
          <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-2 text-sm sm:grid-cols-4">
            <Item label="Account">{integ.external_account_name ?? "—"}</Item>
            <Item label="Status">
              <StatusBadge status={integ.status} />
            </Item>
            <Item label="Last sync">{timeAgo(integ.last_success_at)}</Item>
            <Item label="Connected">{timeAgo(integ.connected_at)}</Item>
          </dl>
          {integ.last_error && (
            <p className="mt-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">
              Last sync failed {timeAgo(integ.last_failure_at)}: {integ.last_error}
            </p>
          )}

          <div className="mt-4 flex flex-wrap gap-2">
            {integ.status === "reauth_required" && status.provider === "github" ? (
              <a href={githubConnectURL} className={primaryButton}>
                Reconnect
              </a>
            ) : integ.status === "reauth_required" ? null : (
              <button
                disabled={busy}
                className={secondaryButton}
                onClick={() => act(() => api(`/integrations/${status.provider}/sync`, { method: "POST" }), "Sync queued.")}
              >
                Sync now
              </button>
            )}
            {status.provider === "github" && <InstallMoreLink />}
            <button
              disabled={busy}
              className={`${secondaryButton} text-red-600 dark:text-red-400`}
              onClick={() => {
                if (confirm(`Disconnect ${info.name}? All synced ${info.name} data will be deleted from LifeOS.`)) {
                  act(() => api(`/integrations/${status.provider}`, { method: "DELETE" }), "Disconnected.");
                }
              }}
            >
              Disconnect
            </button>
          </div>
          {message && <p className="mt-2 text-sm text-zinc-500">{message}</p>}
          {integ.status === "reauth_required" && status.provider === "leetcode" && <LeetCodeConnect onDone={onChange} />}
          <SyncHistory provider={status.provider} integration={integ} />
        </>
      )}
    </section>
  );
}

function LeetCodeConnect({ onDone }: { onDone: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const username = String(new FormData(e.currentTarget).get("username")).trim();
    setBusy(true);
    setError(null);
    try {
      await api("/integrations/leetcode/connect", { method: "POST", body: JSON.stringify({ username }) });
      onDone();
    } catch (err) {
      setError(err instanceof ApiRequestError ? err.error.message : "Could not connect.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={onSubmit} className="mt-4 flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        <input
          name="username"
          required
          placeholder="LeetCode username"
          autoComplete="off"
          className="min-w-0 flex-1 rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100"
        />
        <button disabled={busy} className={primaryButton}>
          {busy ? "Checking…" : "Connect"}
        </button>
      </div>
      <p className="text-xs text-zinc-500">
        Reads your public profile only. No password needed. You can also log problems manually on the Developer page.
      </p>
      {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
    </form>
  );
}

function InstallMoreLink() {
  const [url, setUrl] = useState<string | null>(null);
  useEffect(() => {
    api<{ install_url: string }>("/github/install-url")
      .then((d) => setUrl(d.install_url || null))
      .catch(() => setUrl(null));
  }, []);
  if (!url) return null;
  return (
    <a href={url} target="_blank" rel="noreferrer" className={secondaryButton}>
      Choose repositories ↗
    </a>
  );
}

function SyncHistory({ provider, integration }: { provider: string; integration: Integration }) {
  const [runs, setRuns] = useState<SyncRun[]>([]);
  useEffect(() => {
    api<SyncRun[]>(`/integrations/${provider}/history`).then(setRuns).catch(() => setRuns([]));
  }, [provider, integration.last_sync_started_at]);

  if (runs.length === 0) return null;
  return (
    <details className="mt-4 text-sm">
      <summary className="cursor-pointer text-zinc-500">Sync history</summary>
      <ul className="mt-2 divide-y divide-zinc-100 dark:divide-zinc-900">
        {runs.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
            <span>
              <StatusBadge status={r.status} /> <span className="text-zinc-500">{r.trigger}</span>
              {r.attempt > 1 && <span className="text-zinc-500"> · attempt {r.attempt}</span>}
            </span>
            <span className="text-zinc-500">
              {Object.entries(r.stats)
                .filter(([, v]) => v > 0)
                .slice(0, 4)
                .map(([k, v]) => `${v} ${k.replaceAll("_", " ")}`)
                .join(" · ") || r.error}
            </span>
            <span className="text-zinc-500">{timeAgo(r.started_at)}</span>
          </li>
        ))}
      </ul>
    </details>
  );
}

function StatusBadge({ status }: { status: string }) {
  const tone =
    status === "active" || status === "succeeded"
      ? "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300"
      : status === "running"
        ? "bg-zinc-100 text-zinc-700 dark:bg-zinc-800 dark:text-zinc-300"
        : "bg-red-100 text-red-800 dark:bg-red-950 dark:text-red-300";
  const label = status === "reauth_required" ? "reconnect needed" : status;
  return <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${tone}`}>{label}</span>;
}

function Item({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-zinc-500">{label}</dt>
      <dd className="mt-0.5">{children}</dd>
    </div>
  );
}

function Banner({ tone, children }: { tone: "ok" | "error"; children: React.ReactNode }) {
  const cls =
    tone === "ok"
      ? "bg-emerald-50 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300"
      : "bg-red-50 text-red-700 dark:bg-red-950 dark:text-red-300";
  return (
    <p role={tone === "error" ? "alert" : "status"} className={`rounded-lg px-4 py-3 text-sm ${cls}`}>
      {children}
    </p>
  );
}

const primaryButton =
  "rounded-lg bg-zinc-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900 dark:hover:bg-zinc-300";
const secondaryButton =
  "rounded-lg border border-zinc-300 px-3.5 py-2 text-sm font-medium hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:hover:bg-zinc-900";
