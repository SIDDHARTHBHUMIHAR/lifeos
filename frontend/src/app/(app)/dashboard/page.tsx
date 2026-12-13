"use client";

import { type Summary as FitnessSummary, fitnessApi, formatMetric } from "@/lib/fitness";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { ApiStatus } from "@/components/api-status";
import { api } from "@/lib/api";
import type { DevReport } from "@/lib/analytics";
import { type QuickAction, quickActions } from "@/lib/assistant";
import { useAuth } from "@/lib/auth";
import { type CalendarView, calendarApi } from "@/lib/calendar";
import { type FinanceSummary, financeApi, formatMoney } from "@/lib/finance";
import { timeAgo } from "@/lib/format";
import type { GitHubOverview } from "@/lib/github";
import { type Goal, goalApi } from "@/lib/goals";
import { type HabitSummary, habitApi } from "@/lib/habits";
import type { LeetCodeOverview } from "@/lib/leetcode";
import { type AppNotification, notificationApi } from "@/lib/notifications";
import { type TaskStats, taskApi } from "@/lib/tasks";

// Every widget the dashboard can show, in the default order (SOP §6.1). Users can hide and
// reorder them; the layout is saved on their profile, so it follows them across devices.
const WIDGETS = [
  { id: "today", title: "Today" },
  { id: "tasks", title: "Tasks" },
  { id: "habits", title: "Habits" },
  { id: "fitness", title: "Fitness" },
  { id: "upcoming", title: "Upcoming events" },
  { id: "notifications", title: "Notifications" },
  { id: "goals", title: "Goals" },
  { id: "money", title: "Monthly expenses" },
  { id: "coding", title: "Coding streak" },
  { id: "github", title: "GitHub activity" },
  { id: "leetcode", title: "LeetCode progress" },
  { id: "assistant", title: "Assistant" },
  { id: "status", title: "System status" },
] as const;
type WidgetID = (typeof WIDGETS)[number]["id"];
const titleOf = Object.fromEntries(WIDGETS.map((w) => [w.id, w.title])) as Record<WidgetID, string>;

type Layout = { order: string[]; hidden: string[] };

// The saved order, with widgets added since the layout was saved appended in default order.
function resolve(layout: Layout | undefined): { order: WidgetID[]; hidden: Set<WidgetID> } {
  const known = new Set<string>(WIDGETS.map((w) => w.id));
  const saved = (layout?.order ?? []).filter((id) => known.has(id)) as WidgetID[];
  const order = [...saved, ...WIDGETS.map((w) => w.id).filter((id) => !saved.includes(id))];
  return { order, hidden: new Set((layout?.hidden ?? []).filter((id) => known.has(id)) as WidgetID[]) };
}

function localDate(tz: string | undefined, offsetDays = 0) {
  const d = new Date(Date.now() + offsetDays * 86_400_000);
  return new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(d);
}

export default function DashboardPage() {
  const { user, refresh } = useAuth();
  const tz = user?.profile?.timezone;
  const [dev, setDev] = useState<DevReport | null>(null);
  const [github, setGitHub] = useState<GitHubOverview | null>(null);
  const [leetcode, setLeetCode] = useState<LeetCodeOverview | null>(null);
  const [tasks, setTasks] = useState<TaskStats | null>(null);
  const [habits, setHabits] = useState<HabitSummary | null>(null);
  const [money, setMoney] = useState<FinanceSummary | null>(null);
  const [goals, setGoals] = useState<Goal[] | null>(null);
  const [week, setWeek] = useState<CalendarView | null>(null);
  const [unread, setUnread] = useState<AppNotification[] | null>(null);
  const [fit, setFit] = useState<FitnessSummary | null>(null);
  const [editing, setEditing] = useState<{ order: WidgetID[]; hidden: Set<WidgetID> } | null>(null);
  const [saving, setSaving] = useState(false);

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
    notificationApi.list(true).then(setUnread).catch(() => setUnread(null));
    fitnessApi.summary(7).then(setFit).catch(() => setFit(null));
  }, []);
  useEffect(() => {
    calendarApi.view(localDate(tz), localDate(tz, 7)).then(setWeek).catch(() => setWeek(null));
  }, [tz]);

  const layout = useMemo(() => resolve(user?.profile?.dashboard), [user?.profile?.dashboard]);
  const today = localDate(tz);
  const dayOf = (iso: string) => new Intl.DateTimeFormat("en-CA", { timeZone: tz }).format(new Date(iso));
  const time = (iso: string) => new Date(iso).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", timeZone: tz });
  const eventsToday = week?.events.filter((e) => dayOf(e.occurrence_start) === today) ?? [];
  const tasksToday = week?.tasks.filter((t) => t.due_date === today && t.status !== "done") ?? [];
  const laterEvents = week?.events.filter((e) => dayOf(e.occurrence_start) > today).slice(0, 4) ?? [];

  async function save(next: { order: WidgetID[]; hidden: Set<WidgetID> } | null) {
    setSaving(true);
    try {
      const dashboard = next ? { order: next.order, hidden: [...next.hidden] } : { order: [], hidden: [] };
      await api("/users/me", { method: "PATCH", body: JSON.stringify({ dashboard }) });
      await refresh();
      setEditing(null);
    } finally {
      setSaving(false);
    }
  }

  const render: Record<WidgetID, () => React.ReactNode> = {
    today: () => (
      <Widget title="Today" href="/calendar">
        {week ? (
          eventsToday.length + tasksToday.length === 0 ? (
            <Sub>Nothing scheduled today.</Sub>
          ) : (
            <ul className="flex flex-col gap-1 text-sm">
              {eventsToday.slice(0, 4).map((e) => (
                <li key={e.occurrence_key} className="flex gap-2">
                  <span className="w-16 shrink-0 whitespace-nowrap tabular-nums text-zinc-500">{e.all_day ? "All day" : time(e.occurrence_start)}</span>
                  <span className="truncate">{e.title}</span>
                </li>
              ))}
              {tasksToday.slice(0, 4).map((t) => (
                <li key={t.id} className="flex gap-2">
                  <span className="w-16 shrink-0 whitespace-nowrap tabular-nums text-zinc-500">{t.due_time?.slice(0, 5) ?? "Task"}</span>
                  <span className="truncate">{t.title}</span>
                </li>
              ))}
            </ul>
          )
        ) : (
          <Sub>Loading…</Sub>
        )}
      </Widget>
    ),
    tasks: () => (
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
    ),
    habits: () => (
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
    ),
    fitness: () => (
      <Widget title="Fitness" href="/fitness">
        {fit ? (
          !fit.last_import ? (
            <Sub>Connect Apple Health from your iPhone →</Sub>
          ) : (
            <>
              <Big>{formatMetric("steps", fit.today?.steps)} steps</Big>
              <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-zinc-800">
                <div
                  className="h-full rounded-full transition-[width] duration-1000"
                  style={{ width: `${Math.min(100, ((fit.today?.steps ?? 0) / fit.goals.steps) * 100)}%`, background: "linear-gradient(90deg, #22c55e, #22d3ee)" }}
                />
              </div>
              <Sub>
                {formatMetric("active_kcal", fit.today?.active_kcal)} · {formatMetric("exercise_min", fit.today?.exercise_min)} exercise
                {fit.step_streak > 1 ? ` · 🔥 ${fit.step_streak} days` : ""}
              </Sub>
            </>
          )
        ) : (
          <Sub>Loading…</Sub>
        )}
      </Widget>
    ),
    upcoming: () => (
      <Widget title="Upcoming events" href="/calendar">
        {week ? (
          laterEvents.length === 0 ? (
            <Sub>Nothing in the next 7 days.</Sub>
          ) : (
            <ul className="flex flex-col gap-1 text-sm">
              {laterEvents.map((e) => (
                <li key={e.occurrence_key} className="flex gap-2">
                  <span className="w-16 shrink-0 text-zinc-500">
                    {new Date(e.occurrence_start).toLocaleDateString(undefined, { weekday: "short", day: "numeric", timeZone: tz })}
                  </span>
                  <span className="truncate">{e.title}</span>
                </li>
              ))}
            </ul>
          )
        ) : (
          <Sub>Loading…</Sub>
        )}
      </Widget>
    ),
    notifications: () => (
      <Widget title="Notifications" href="/dashboard">
        {unread ? (
          unread.length === 0 ? (
            <Sub>You&apos;re all caught up.</Sub>
          ) : (
            <ul className="flex flex-col gap-1.5 text-sm">
              {unread.slice(0, 3).map((n) => (
                <li key={n.id}>
                  <span className="line-clamp-1">{n.title}</span>
                  <span className="text-xs text-zinc-500">{timeAgo(n.created_at)}</span>
                </li>
              ))}
              {unread.length > 3 && <Sub>+{unread.length - 3} more in the bell</Sub>}
            </ul>
          )
        ) : (
          <Sub>Loading…</Sub>
        )}
      </Widget>
    ),
    goals: () => (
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
    ),
    money: () => (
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
    ),
    coding: () => (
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
    ),
    github: () => (
      <Widget title="GitHub activity" href={github ? "/developer" : "/settings/integrations"}>
        {github ? (
          <>
            <Big>{github.commits_30d} commits</Big>
            <Sub>
              last 30 days · {github.open_pull_requests} open PRs
              {github.failed_runs_7d > 0 && <span className="text-red-600 dark:text-red-400"> · {github.failed_runs_7d} failed CI runs</span>}
            </Sub>
          </>
        ) : (
          <Sub>Connect GitHub to see your activity →</Sub>
        )}
      </Widget>
    ),
    leetcode: () => (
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
    ),
    assistant: () => (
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
    ),
    status: () => <ApiStatus />,
  };

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Welcome, {user?.display_name}</h1>
          <p className="mt-1 text-sm text-zinc-500">
            {new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric", timeZone: tz })}
          </p>
        </div>
        {!editing && (
          <button
            onClick={() => setEditing({ order: [...layout.order], hidden: new Set(layout.hidden) })}
            className="rounded-lg border border-zinc-300 px-3 py-1.5 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900"
          >
            Customize
          </button>
        )}
      </div>

      {editing ? (
        <section className="max-w-xl rounded-xl border border-zinc-200 p-4 dark:border-zinc-800" aria-label="Customize dashboard">
          <p className="text-sm text-zinc-500">Choose what your dashboard shows, and in which order.</p>
          <ul className="mt-3 flex flex-col divide-y divide-zinc-100 dark:divide-zinc-900">
            {editing.order.map((id, i) => {
              const shown = !editing.hidden.has(id);
              const move = (to: number) => {
                const order = [...editing.order];
                [order[i], order[to]] = [order[to], order[i]];
                setEditing({ ...editing, order });
              };
              return (
                <li key={id} className="flex items-center gap-3 py-2">
                  <label className="flex flex-1 items-center gap-2 text-sm">
                    <input
                      type="checkbox"
                      checked={shown}
                      onChange={() => {
                        const hidden = new Set(editing.hidden);
                        if (shown) hidden.add(id);
                        else hidden.delete(id);
                        setEditing({ ...editing, hidden });
                      }}
                      className="h-4 w-4 accent-zinc-900 dark:accent-zinc-100"
                    />
                    <span className={shown ? "" : "text-zinc-400"}>{titleOf[id]}</span>
                  </label>
                  <button aria-label={`Move ${titleOf[id]} up`} disabled={i === 0} onClick={() => move(i - 1)} className="rounded px-2 py-1 text-zinc-500 hover:bg-zinc-100 disabled:opacity-30 dark:hover:bg-zinc-900">
                    ↑
                  </button>
                  <button
                    aria-label={`Move ${titleOf[id]} down`}
                    disabled={i === editing.order.length - 1}
                    onClick={() => move(i + 1)}
                    className="rounded px-2 py-1 text-zinc-500 hover:bg-zinc-100 disabled:opacity-30 dark:hover:bg-zinc-900"
                  >
                    ↓
                  </button>
                </li>
              );
            })}
          </ul>
          <div className="mt-4 flex flex-wrap gap-2">
            <button onClick={() => save(editing)} disabled={saving} className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900">
              {saving ? "Saving…" : "Save"}
            </button>
            <button onClick={() => setEditing(null)} className="rounded-lg border border-zinc-300 px-4 py-2 text-sm dark:border-zinc-700">
              Cancel
            </button>
            <button onClick={() => save(null)} disabled={saving} className="ml-auto text-sm text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Reset to default
            </button>
          </div>
        </section>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {layout.order
            .filter((id) => !layout.hidden.has(id))
            .map((id) => (
              <div key={id} className="contents">
                {render[id]()}
              </div>
            ))}
          {layout.order.every((id) => layout.hidden.has(id)) && <p className="text-sm text-zinc-500">All widgets are hidden. Use Customize to bring some back.</p>}
        </div>
      )}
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
