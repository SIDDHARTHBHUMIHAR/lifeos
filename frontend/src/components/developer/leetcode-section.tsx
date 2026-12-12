"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Stat } from "@/components/developer/github-section";
import { api, ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import type { LeetCodeOverview, LeetCodeSubmission } from "@/lib/leetcode";

const difficultyColor = {
  Easy: "text-emerald-600 dark:text-emerald-400",
  Medium: "text-amber-600 dark:text-amber-400",
  Hard: "text-red-600 dark:text-red-400",
};

export function LeetCodeSection() {
  const [overview, setOverview] = useState<LeetCodeOverview | null>(null);
  const [subs, setSubs] = useState<LeetCodeSubmission[]>([]);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    Promise.all([api<LeetCodeOverview>("/leetcode/overview"), api<LeetCodeSubmission[]>("/leetcode/submissions?limit=10")])
      .then(([o, s]) => {
        setOverview(o);
        setSubs(s);
      })
      .catch((e: Error) => setError(e.message));
  }, []);
  useEffect(load, [load]);

  if (error) return <p className="text-sm text-red-600">LeetCode: {error}</p>;
  if (!overview) return <p className="text-sm text-zinc-500">Loading LeetCode…</p>;

  const { solved, profile: p } = overview;

  return (
    <section className="flex flex-col gap-6">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="text-lg font-semibold tracking-tight">LeetCode</h2>
        <span className="text-sm text-zinc-500">
          {overview.connected && p ? (
            <>
              @{p.username} · synced {timeAgo(p.synced_at)}
            </>
          ) : (
            <>
              Manual tracking ·{" "}
              <Link href="/settings/integrations" className="underline">
                connect your username
              </Link>
            </>
          )}
        </span>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        <Stat label="Solved" value={solved.total} />
        <Stat label="Current streak" value={`${overview.current_streak}d`} />
        <Stat label="Longest streak (1y)" value={`${overview.longest_streak}d`} />
        <Stat label="Active days (1y)" value={overview.active_days_365} />
        {overview.acceptance_rate !== null && <Stat label="Acceptance" value={`${overview.acceptance_rate.toFixed(1)}%`} />}
        {p?.ranking && <Stat label="Global ranking" value={p.ranking.toLocaleString()} />}
        {p && p.contests_attended > 0 && <Stat label="Contest rating" value={Math.round(p.contest_rating ?? 0)} />}
        {p && p.contests_attended > 0 && <Stat label="Contests" value={p.contests_attended} />}
      </div>

      <div className="flex flex-col gap-2">
        {(["Easy", "Medium", "Hard"] as const).map((d) => {
          const count = solved[d.toLowerCase() as "easy" | "medium" | "hard"];
          const total = p ? p[`questions_${d.toLowerCase()}` as "questions_easy"] : 0;
          // Without LeetCode's question totals (manual tracking), scale against the largest count.
          const scale = total || Math.max(solved.easy, solved.medium, solved.hard, 1);
          return (
            <div key={d} className="flex items-center gap-3 text-sm">
              <span className={`w-16 ${difficultyColor[d]}`}>{d}</span>
              <div className="h-2 flex-1 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                <div
                  className="h-full rounded-full bg-zinc-900 dark:bg-zinc-100"
                  style={{ width: `${Math.min(100, (count / scale) * 100)}%` }}
                />
              </div>
              <span className="w-24 text-right tabular-nums text-zinc-500">
                {count}
                {total ? ` / ${total}` : ""}
              </span>
            </div>
          );
        })}
      </div>

      <div className="grid gap-8 lg:grid-cols-2">
        <div>
          <h3 className="text-sm font-medium">Recent accepted</h3>
          {subs.length === 0 && <p className="mt-2 text-sm text-zinc-500">Nothing yet.</p>}
          <ul className="mt-2 divide-y divide-zinc-100 text-sm dark:divide-zinc-900">
            {subs.map((s) => (
              <li key={s.id} className="flex items-baseline justify-between gap-3 py-2">
                <span className="min-w-0 truncate">
                  {s.title_slug ? (
                    <a href={`https://leetcode.com/problems/${s.title_slug}/`} target="_blank" rel="noreferrer" className="hover:underline">
                      {s.title}
                    </a>
                  ) : (
                    s.title
                  )}
                  {s.difficulty && <span className={`ml-2 text-xs ${difficultyColor[s.difficulty]}`}>{s.difficulty}</span>}
                  {s.source === "manual" && <span className="ml-2 text-xs text-zinc-500">manual</span>}
                </span>
                <span className="flex shrink-0 items-center gap-2 text-xs text-zinc-500">
                  {timeAgo(s.submitted_at)}
                  {s.source === "manual" && (
                    <button
                      aria-label={`Delete ${s.title}`}
                      className="hover:text-red-600"
                      onClick={() => api(`/leetcode/submissions/${s.id}`, { method: "DELETE" }).then(load)}
                    >
                      ✕
                    </button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </div>
        <ManualEntryForm onAdded={load} />
      </div>
    </section>
  );
}

function ManualEntryForm({ onAdded }: { onAdded: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function onSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const data = new FormData(form);
    const title = String(data.get("title")).trim();
    const slugOrURL = String(data.get("slug")).trim();
    // Accept either a slug or a full problem URL.
    const slug = slugOrURL.match(/problems\/([^/?#]+)/)?.[1] ?? slugOrURL;
    setBusy(true);
    setError(null);
    try {
      await api("/leetcode/submissions", {
        method: "POST",
        body: JSON.stringify({ title, title_slug: slug, difficulty: data.get("difficulty") || "", language: data.get("language") }),
      });
      form.reset();
      onAdded();
    } catch (err) {
      if (err instanceof ApiRequestError && err.error.details) {
        setError(Object.entries(err.error.details as Record<string, string>).map(([k, v]) => `${k} ${v}`).join("; "));
      } else {
        setError(err instanceof Error ? err.message : "Could not save");
      }
    } finally {
      setBusy(false);
    }
  }

  const input =
    "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";
  return (
    <form onSubmit={onSubmit} className="flex flex-col gap-2">
      <h3 className="text-sm font-medium">Log a solved problem</h3>
      <input name="title" required placeholder="Problem title, e.g. Two Sum" className={input} />
      <input name="slug" placeholder="Problem URL or slug (optional)" className={input} />
      <div className="flex gap-2">
        <select name="difficulty" defaultValue="" className={`${input} flex-1`}>
          <option value="">Difficulty</option>
          <option>Easy</option>
          <option>Medium</option>
          <option>Hard</option>
        </select>
        <input name="language" placeholder="Language" className={`${input} flex-1`} />
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
      <button
        disabled={busy}
        className="self-start rounded-lg bg-zinc-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-zinc-700 disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900"
      >
        Add
      </button>
    </form>
  );
}
