"use client";

import { useEffect, useState } from "react";
import { MiniBars } from "@/components/insights/mini-bars";
import { api } from "@/lib/api";
import type { HealthSignal, RepoHealth, RepoReport } from "@/lib/github";

const gradeStyle: Record<RepoHealth["grade"], string> = {
  A: "border-emerald-300 text-emerald-800 dark:border-emerald-800 dark:text-emerald-300",
  B: "border-emerald-300 text-emerald-800 dark:border-emerald-800 dark:text-emerald-300",
  C: "border-amber-300 text-amber-800 dark:border-amber-800 dark:text-amber-300",
  D: "border-red-300 text-red-800 dark:border-red-800 dark:text-red-300",
  F: "border-red-300 text-red-800 dark:border-red-800 dark:text-red-300",
};
// Status shown with an icon as well as colour, never colour alone.
const signalIcon: Record<HealthSignal["status"], { icon: string; tone: string }> = {
  good: { icon: "✓", tone: "text-emerald-700 dark:text-emerald-400" },
  warn: { icon: "!", tone: "text-amber-700 dark:text-amber-400" },
  bad: { icon: "✕", tone: "text-red-700 dark:text-red-400" },
  neutral: { icon: "–", tone: "text-zinc-500" },
};

// Repository health and project activity reports (SOP §6.2 advanced features).
export function RepoHealthSection() {
  const [repos, setRepos] = useState<RepoHealth[] | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const [report, setReport] = useState<RepoReport | null>(null);

  useEffect(() => {
    api<RepoHealth[]>("/github/health").then(setRepos).catch(() => setRepos(null));
  }, []);
  useEffect(() => {
    if (!open) return;
    api<RepoReport>(`/github/repositories/${open}/report?weeks=12`)
      .then(setReport)
      .catch(() => setReport(null));
  }, [open]);

  if (!repos || repos.length === 0) return null;
  const weekLabel = (d: string) => new Date(d + "T00:00:00").toLocaleDateString(undefined, { day: "numeric", month: "short" });

  return (
    <section aria-labelledby="repo-health">
      <h2 id="repo-health" className="text-lg font-semibold tracking-tight">
        Repository health
      </h2>
      <p className="mt-1 text-sm text-zinc-500">Weakest first. Each grade is the sum of the signals listed, out of 100.</p>
      <ul className="mt-3 flex flex-col gap-3">
        {repos.map((r) => {
          const isOpen = open === r.repository_id;
          return (
            <li key={r.repository_id} className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
              <button
                onClick={() => {
                  setReport(null);
                  setOpen(isOpen ? null : r.repository_id);
                }}
                aria-expanded={isOpen}
                className="flex w-full flex-wrap items-center gap-3 text-left"
              >
                <span className={`flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border text-lg font-semibold ${gradeStyle[r.grade]}`} aria-label={`Grade ${r.grade}`}>
                  {r.grade}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium">{r.full_name}</span>
                  <span className="block text-xs text-zinc-500">
                    {r.score}/100{r.archived && " · archived"}
                    {r.last_release && ` · latest release ${r.last_release.tag_name}`}
                  </span>
                </span>
                <span className="text-xs text-zinc-500">{isOpen ? "Hide report ▲" : "Activity report ▼"}</span>
              </button>
              <ul className="mt-3 grid gap-1.5 text-sm sm:grid-cols-2">
                {r.signals.map((s) => (
                  <li key={s.key} className="flex gap-2">
                    <span className={`w-4 shrink-0 text-center font-semibold ${signalIcon[s.status].tone}`} aria-hidden>
                      {signalIcon[s.status].icon}
                    </span>
                    <span>
                      <span className="font-medium">{s.label}</span>{" "}
                      <span className="text-zinc-500">
                        {s.detail} ({s.points}/{s.max})
                      </span>
                    </span>
                  </li>
                ))}
              </ul>
              {isOpen && (
                <div className="mt-4 border-t border-zinc-100 pt-4 dark:border-zinc-900">
                  {!report ? (
                    <p className="text-sm text-zinc-500">Loading report…</p>
                  ) : (
                    <>
                      <div className="grid gap-3 sm:grid-cols-2">
                        <MiniBars
                          title="Commits per week"
                          labels={report.weeks.map((w) => weekLabel(w.week_start))}
                          values={report.weeks.map((w) => w.commits)}
                          color="var(--cat-blue)"
                          format={(v) => `${v}`}
                          note="last 12 weeks"
                        />
                        <MiniBars
                          title="Pull requests merged per week"
                          labels={report.weeks.map((w) => weekLabel(w.week_start))}
                          values={report.weeks.map((w) => w.pull_requests_merged)}
                          color="var(--cat-aqua)"
                          format={(v) => `${v}`}
                          note="last 12 weeks"
                        />
                      </div>
                      <p className="mt-3 text-sm text-zinc-600 dark:text-zinc-400">
                        In 12 weeks: {report.weeks.reduce((a, w) => a + w.commits, 0)} commits,{" "}
                        {report.weeks.reduce((a, w) => a + w.pull_requests_opened, 0)} pull requests opened ({report.weeks.reduce((a, w) => a + w.pull_requests_merged, 0)} merged),{" "}
                        {report.weeks.reduce((a, w) => a + w.issues_opened, 0)} issues opened ({report.weeks.reduce((a, w) => a + w.issues_closed, 0)} closed),{" "}
                        {report.weeks.reduce((a, w) => a + w.releases, 0)} releases.
                      </p>
                      {report.releases.length > 0 && (
                        <>
                          <h3 className="mt-4 text-sm font-medium">Releases</h3>
                          <ul className="mt-1 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
                            {report.releases.map((rl) => (
                              <li key={rl.html_url} className="flex items-baseline justify-between gap-3 py-1.5">
                                <a href={rl.html_url} target="_blank" rel="noreferrer" className="truncate hover:underline">
                                  {rl.tag_name}
                                  {rl.name && rl.name !== rl.tag_name && <span className="text-zinc-500"> · {rl.name}</span>}
                                  {rl.draft && <span className="text-xs text-zinc-500"> (draft)</span>}
                                  {rl.prerelease && <span className="text-xs text-zinc-500"> (pre-release)</span>}
                                </a>
                                <span className="shrink-0 text-xs text-zinc-500">{rl.published_at ? new Date(rl.published_at).toLocaleDateString() : "unpublished"}</span>
                              </li>
                            ))}
                          </ul>
                        </>
                      )}
                    </>
                  )}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
