"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ApiStatus } from "@/components/api-status";
import { api } from "@/lib/api";
import type { DevReport } from "@/lib/analytics";
import { useAuth } from "@/lib/auth";
import type { GitHubOverview } from "@/lib/github";
import type { LeetCodeOverview } from "@/lib/leetcode";
import { type TaskStats, taskApi } from "@/lib/tasks";
import { type FinanceSummary, financeApi, formatMoney } from "@/lib/finance";
import { type Goal, goalApi } from "@/lib/goals";
import { type HabitSummary, habitApi } from "@/lib/habits";
import { type QuickAction, quickActions } from "@/lib/assistant";

// Modules still to come (SOP §6.1).
const upcoming: { title: string; phase: string }[] = [];

export default function DashboardPage() {
  const { user } = useAuth();
  const [dev, setDev] = useState<DevReport | null>(null);
  const [github, setGitHub] = useState<GitHubOverview | null>(null);
  const [leetcode, setLeetCode] = useState<LeetCodeOverview | null>(null);
  const [tasks, setTasks] = useState<TaskStats | null>(null);
  const [habits, setHabits] = useState<HabitSummary | null>(null);
  const [money, setMoney] = useState<FinanceSummary | null>(null);
  const [goals, setGoals] = useState<Goal[] | null>(null);

  useEffect(() => {
    // Each widget loads on its own: one failing integration must not blank the dashboard.
    api<DevReport>("/analytics/developer?days=7").then(setDev).catch(() => setDev(null));
    api("/integrations/github")
      .then(() => api<GitHubOverview>("/github/overview"))
      .then(setGitHub)
      .catch(() => setGitHub(null));
    api<LeetCodeOverview>("/leetcode/overview").then(setLeetCode).catch(() => setLeetCode(null));
    taskApi.stats().then(setTasks).catch(() => setTasks(null));
    habitApi.summary().then(setHabits).catch(() => setHabits(null));
    financeApi.summary(new Date().toISOString().slice(0, 7)).then(setMoney).catch(() => setMoney(null));
    goalApi.list().then((g) => setGoals(g.filter((x) => x.status === "active"))).catch(() => setGoals(null));
  }, []);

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
        <Widget title="Tasks" href="/tasks">
          {tasks ? (
            <>
              <Big>{tasks.due_today} due today</Big>
              <Sub>
                {tasks.overdue > 0 && <span className="text-red-600 dark:text-red-400">{tasks.overdue} overdue · </span>}
                {tasks.open} open · {tasks.completed_7d} done this week
              </Sub>
            </>
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <Widget title="Habits" href="/habits">
          {habits ? (
            habits.habits === 0 ? (
              <Sub>Start tracking a habit →</Sub>
            ) : (
              <>
                <Big>
                  {habits.done_today}/{habits.due_today} today
                </Big>
                <Sub>{habits.due_today - habits.done_today === 0 ? "All done for today" : `${habits.due_today - habits.done_today} still to do`}</Sub>
              </>
            )
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <Widget title="Goals" href="/goals">
          {goals ? (
            goals.length === 0 ? (
              <Sub>Set your first goal →</Sub>
            ) : (
              <div className="flex flex-col gap-2">
                {goals.slice(0, 3).map((g) => (
                  <div key={g.id}>
                    <div className="flex justify-between text-xs">
                      <span className="truncate">{g.title}</span>
                      <span className="tabular-nums text-zinc-500">{Math.round(g.progress.ratio * 100)}%</span>
                    </div>
                    <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                      <div className="h-full rounded-full" style={{ width: `${g.progress.ratio * 100}%`, background: `var(--cat-${g.color})` }} />
                    </div>
                  </div>
                ))}
              </div>
            )
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <Widget title="Monthly expenses" href="/finance">
          {money ? (
            <>
              <Big>{formatMoney(money.expense_minor, money.currency)}</Big>
              <Sub>
                {formatMoney(money.income_minor, money.currency)} income · net{" "}
                <span className={money.net_minor < 0 ? "text-red-600 dark:text-red-400" : ""}>{formatMoney(money.net_minor, money.currency, { sign: true })}</span>
                {money.budgets.some((b) => b.ratio >= 1) && <span className="text-red-600 dark:text-red-400"> · budget exceeded</span>}
              </Sub>
            </>
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <Widget title="Coding streak" href="/developer">
          {dev ? (
            <>
              <Big>{dev.summary.current_streak} days</Big>
              <Sub>
                {dev.summary.this_week.active_days}/7 active days this week · best {dev.summary.longest_streak}d
              </Sub>
            </>
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <Widget title="GitHub activity" href={github ? "/developer" : "/settings/integrations"}>
          {github ? (
            <>
              <Big>{github.commits_30d} commits</Big>
              <Sub>
                last 30 days · {github.open_pull_requests} open PRs
                {github.failed_runs_7d > 0 && (
                  <span className="text-red-600 dark:text-red-400"> · {github.failed_runs_7d} failed CI runs</span>
                )}
              </Sub>
            </>
          ) : (
            <Sub>Connect GitHub to see your activity →</Sub>
          )}
        </Widget>

        <Widget title="LeetCode progress" href="/developer">
          {leetcode ? (
            <>
              <Big>{leetcode.solved.total} solved</Big>
              <Sub>
                {leetcode.solved.easy} easy · {leetcode.solved.medium} medium · {leetcode.solved.hard} hard
                {leetcode.current_streak > 0 && ` · ${leetcode.current_streak}d streak`}
              </Sub>
            </>
          ) : (
            <Sub>Loading…</Sub>
          )}
        </Widget>

        <div className="rounded-xl border border-zinc-200 p-4 dark:border-zinc-800">
          <div className="text-sm font-medium">Assistant</div>
          <div className="mt-3 flex flex-col gap-2">
            {(Object.keys(quickActions) as QuickAction[]).map((k) => (
              <Link
                key={k}
                href={`/assistant?ask=${k}`}
                className="rounded-lg border border-zinc-300 px-3 py-1.5 text-center text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900"
              >
                {quickActions[k].label}
              </Link>
            ))}
          </div>
        </div>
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

function Widget({ title, href, children }: { title: string; href: string; children: React.ReactNode }) {
  return (
    <Link href={href} className="rounded-xl border border-zinc-200 p-4 hover:border-zinc-400 dark:border-zinc-800 dark:hover:border-zinc-600">
      <div className="text-sm font-medium">{title}</div>
      <div className="mt-2">{children}</div>
    </Link>
  );
}

const Big = ({ children }: { children: React.ReactNode }) => <div className="text-2xl font-semibold tabular-nums">{children}</div>;
const Sub = ({ children }: { children: React.ReactNode }) => <div className="mt-1 text-xs text-zinc-500">{children}</div>;
