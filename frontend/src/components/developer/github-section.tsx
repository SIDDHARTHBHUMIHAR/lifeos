"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import type { ActivityItem, GitHubOverview, GitHubRepository, WorkflowRun } from "@/lib/github";

type Data = { overview: GitHubOverview; repos: GitHubRepository[]; activity: ActivityItem[]; failed: WorkflowRun[] };

export function GitHubSection() {
  const [data, setData] = useState<Data | null>(null);
  const [notConnected, setNotConnected] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api("/integrations/github")
      .then(() =>
        Promise.all([
          api<GitHubOverview>("/github/overview"),
          api<GitHubRepository[]>("/github/repositories"),
          api<ActivityItem[]>("/github/activity?limit=15"),
          api<WorkflowRun[]>("/github/workflow-runs?failed=true&limit=5"),
        ]),
      )
      .then(([overview, repos, activity, failed]) => setData({ overview, repos, activity, failed }))
      .catch((e) => {
        if (e instanceof ApiRequestError && (e.status === 404 || e.status === 503)) setNotConnected(true);
        else setError(e instanceof Error ? e.message : "Failed to load");
      });
  }, []);

  if (notConnected) {
    return (
      <section>
        <h2 className="text-lg font-semibold tracking-tight">GitHub</h2>
        <p className="mt-1 text-sm text-zinc-500">
          Connect GitHub to see your repositories, activity and CI status here.{" "}
          <Link href="/settings/integrations" className="font-medium text-zinc-900 underline dark:text-zinc-100">
            Go to integrations
          </Link>
        </p>
      </section>
    );
  }
  if (error) return <p className="text-sm text-red-600">GitHub: {error}</p>;
  if (!data) return <p className="text-sm text-zinc-500">Loading GitHub…</p>;

  const { overview: o, repos, activity, failed } = data;
  const totalBytes = Object.values(o.languages).reduce((a, b) => a + b, 0);

  return (
    <section className="flex flex-col gap-8">
      <h2 className="text-lg font-semibold tracking-tight">GitHub</h2>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <Stat label="Commits (30d)" value={o.commits_30d} />
        <Stat label="Contributions (30d)" value={o.contributions_30d} />
        <Stat label="Open PRs" value={o.open_pull_requests} />
        <Stat label="Open issues" value={o.open_issues} />
        <Stat label="Repositories" value={o.repositories} />
        <Stat label="Stars" value={o.stars} />
        <Stat label="Failed CI runs (7d)" value={o.failed_runs_7d} alert={o.failed_runs_7d > 0} />
        <Stat label="Inactive repos (90d)" value={o.inactive_repos} />
      </div>

      {totalBytes > 0 && (
        <section>
          <h3 className="text-sm font-medium">Languages</h3>
          <ul className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm text-zinc-500">
            {Object.entries(o.languages).map(([lang, bytes]) => (
              <li key={lang}>
                {lang} <span className="tabular-nums">{Math.round((bytes / totalBytes) * 100)}%</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {failed.length > 0 && (
        <section>
          <h3 className="text-sm font-medium">Recent CI failures</h3>
          <ul className="mt-2 flex flex-col gap-1 text-sm">
            {failed.map((r) => (
              <li key={r.id}>
                <a href={r.html_url} target="_blank" rel="noreferrer" className="text-red-600 hover:underline dark:text-red-400">
                  {r.repository} · {r.name}
                </a>{" "}
                <span className="text-zinc-500">
                  on {r.head_branch} · {timeAgo(r.updated_at)}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      <div className="grid gap-8 lg:grid-cols-2">
        <section>
          <h3 className="text-sm font-medium">Recent activity</h3>
          {activity.length === 0 && <p className="mt-2 text-sm text-zinc-500">Nothing synced yet.</p>}
          <ul className="mt-2 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
            {activity.map((a, i) => (
              <li key={i} className="flex items-baseline justify-between gap-3 py-2">
                <a href={a.html_url} target="_blank" rel="noreferrer" className="min-w-0 truncate hover:underline">
                  <span className="text-zinc-500">{kindLabel[a.kind]}</span> {a.title}
                </a>
                <span className="shrink-0 text-xs text-zinc-500">{timeAgo(a.at)}</span>
              </li>
            ))}
          </ul>
        </section>

        <section>
          <h3 className="text-sm font-medium">Repositories</h3>
          <ul className="mt-2 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
            {repos.map((r) => (
              <li key={r.id} className="flex items-baseline justify-between gap-3 py-2">
                <a href={r.html_url} target="_blank" rel="noreferrer" className="min-w-0 truncate hover:underline">
                  {r.full_name}
                  {r.private && <span className="ml-1 text-xs text-zinc-500">private</span>}
                  {r.inactive && <span className="ml-1 text-xs text-amber-600">inactive</span>}
                </a>
                <span className="flex shrink-0 items-center gap-3 text-xs text-zinc-500">
                  {r.latest_run_conclusion && <CIDot conclusion={r.latest_run_conclusion} />}
                  {r.language}
                  <span>★ {r.stargazers}</span>
                  <span>{timeAgo(r.pushed_at)}</span>
                </span>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </section>
  );
}

const kindLabel: Record<ActivityItem["kind"], string> = { commit: "Commit", pull_request: "PR", issue: "Issue" };

export function Stat({ label, value, alert }: { label: string; value: number | string; alert?: boolean }) {
  return (
    <div className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
      <div className="text-xs text-zinc-500">{label}</div>
      <div className={`mt-1 text-2xl font-semibold tabular-nums ${alert ? "text-red-600 dark:text-red-400" : ""}`}>{value}</div>
    </div>
  );
}

function CIDot({ conclusion }: { conclusion: string }) {
  const color = conclusion === "success" ? "bg-emerald-500" : conclusion === "failure" ? "bg-red-500" : "bg-zinc-400";
  return <span title={`CI: ${conclusion}`} className={`inline-block h-2 w-2 rounded-full ${color}`} />;
}
