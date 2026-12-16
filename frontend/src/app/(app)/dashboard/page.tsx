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
import { CountUp } from "@/components/experience/count-up";
import { type GameStats, gamesApi } from "@/lib/games";
import { type Progress, levelRatio, progressApi } from "@/lib/progress";
import { type ZoneKey, zones } from "@/lib/zones";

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
  const [progress, setProgress] = useState<Progress | null>(null);
  const [arcade, setArcade] = useState<GameStats | null>(null);
  const [now] = useState(() => Date.now()); // when the page opened: "next" event is after this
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
    progressApi.get().then(setProgress).catch(() => setProgress(null));
    gamesApi.stats("ridgeline").then(setArcade).catch(() => setArcade(null));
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
                  style={{ width: `${Math.min(100, ((fit.today?.steps ?? 0) / fit.goals.steps) * 100)}%`, background: "linear-gradient(90deg, rgb(var(--accent-deep-rgb)), rgb(var(--accent-hi-rgb)))" }}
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

  const hour = new Date().getHours();
  const greeting = hour < 5 ? "Burning the midnight oil" : hour < 12 ? "Good morning" : hour < 18 ? "Good afternoon" : "Good evening";
  const nextEvent = [...eventsToday, ...laterEvents].find((e) => new Date(e.occurrence_start).getTime() > now);
  const habitsLeft = habits ? habits.due_today - habits.done_today : 0;
  const stepRatio = fit?.today?.steps ? Math.min(1, fit.today.steps / fit.goals.steps) : 0;

  // What each zone tile reports, from data already loaded above.
  const zoneStat: Partial<Record<ZoneKey, string>> = {
    tasks: tasks ? `${tasks.due_today} due today · ${tasks.open} open` : undefined,
    calendar: week ? (nextEvent ? `Next: ${nextEvent.title}` : "Clear skies ahead") : undefined,
    habits: habits ? (habits.habits === 0 ? "No challenges yet" : `${habits.done_today}/${habits.due_today} done today`) : undefined,
    fitness: fit ? (fit.last_import ? `${formatMetric("steps", fit.today?.steps)} steps today` : "Connect your iPhone") : undefined,
    goals: goals ? `${goals.length} active objective${goals.length === 1 ? "" : "s"}` : undefined,
    finance: money ? `${formatMoney(money.expense_minor, money.currency)} spent this month` : undefined,
    developer: dev ? `${dev.summary.current_streak}-day coding streak` : undefined,
    character: progress ? `Level ${progress.level.level} · ${progress.title}` : undefined,
    play: arcade ? (arcade.best > 0 ? `Best run ${Math.floor(arcade.best).toLocaleString()} m` : "No runs yet") : undefined,
    assistant: "Ask, plan, delegate",
    projects: "Campaigns and boards",
    insights: "Patterns in your days",
    knowledge: "Notes, docs, learning",
    drop: "Pass files between devices",
  };
  const map: { key: ZoneKey; wide?: boolean }[] = [
    { key: "tasks", wide: true },
    { key: "calendar" },
    { key: "habits" },
    { key: "fitness", wide: true },
    { key: "projects" },
    { key: "goals" },
    { key: "finance" },
    { key: "knowledge" },
    { key: "insights" },
    { key: "developer" },
    { key: "character" },
    { key: "assistant" },
    { key: "drop" },
    { key: "play" },
  ];

  return (
    <div className="flex flex-col gap-8">
      {/* Briefing: who, when, what matters, and your level. */}
      <section className="grid gap-6 lg:grid-cols-[1fr_auto] lg:items-end">
        <div>
          <p className="hud-label text-[rgb(var(--accent-hi-rgb))]">
            Command Center · {new Date().toLocaleDateString(undefined, { weekday: "long", month: "long", day: "numeric", timeZone: tz })}
          </p>
          <h1 className="mt-2 text-3xl tracking-tight sm:text-4xl">
            {greeting}, {user?.display_name}
          </h1>
          <p className="mt-3 max-w-2xl text-sm leading-relaxed text-zinc-400 sm:text-base">
            {tasks || habits || week ? (
              <>
                Briefing:{" "}
                {tasks && (
                  <>
                    <B>{tasks.due_today}</B> operation{tasks.due_today === 1 ? "" : "s"} due today
                    {tasks.overdue > 0 && (
                      <>
                        , <B tone="alert">{tasks.overdue} overdue</B>
                      </>
                    )}
                    .{" "}
                  </>
                )}
                {habits && habits.habits > 0 && (
                  <>{habitsLeft > 0 ? <><B>{habitsLeft}</B> daily challenge{habitsLeft === 1 ? "" : "s"} still open. </> : <>Every daily challenge cleared. </>}</>
                )}
                {week && (nextEvent ? <>Next on the timeline: <B>{nextEvent.title}</B>{nextEvent.all_day ? "" : ` at ${time(nextEvent.occurrence_start)}`}.</> : <>Nothing else on the timeline this week.</>)}
              </>
            ) : (
              "Gathering intel…"
            )}
          </p>
        </div>
        <LevelBadge progress={progress} />
      </section>

      {/* Vital signs: four numbers that decide the day. */}
      <section className="grid grid-cols-2 border-y border-[rgb(255_70_80/0.1)] sm:grid-cols-4" aria-label="Today at a glance">
        <Vital label="Operations today" href="/tasks" alert={!!tasks?.overdue}>
          {tasks ? <CountUp value={tasks.due_today} /> : "–"}
          {tasks && tasks.overdue > 0 && <span className="ml-2 text-sm text-red-400">+{tasks.overdue} late</span>}
        </Vital>
        <Vital label="Daily challenges" href="/habits">
          {habits ? (
            <>
              <CountUp value={habits.done_today} />
              <span className="text-zinc-600">/{habits.due_today}</span>
            </>
          ) : (
            "–"
          )}
        </Vital>
        <Vital label="Steps" href="/fitness">
          <span className="flex items-center gap-3">
            {fit?.today?.steps != null ? <CountUp value={fit.today.steps} /> : "–"}
            {fit?.last_import && <Ring ratio={stepRatio} />}
          </span>
        </Vital>
        <Vital label="Spent this month" href="/finance">
          {money ? formatMoney(money.expense_minor, money.currency) : "–"}
        </Vital>
      </section>

      {/* The map: every zone is a destination with its own live readout. */}
      <section aria-labelledby="map-title">
        <div className="mb-3 flex items-center gap-3">
          <h2 id="map-title" className="hud-label text-zinc-400">
            World map
          </h2>
          <span className="h-px flex-1 bg-gradient-to-r from-[rgb(var(--accent-rgb)/0.35)] to-transparent" />
          <span className="hud-label hidden text-zinc-600 sm:inline">Ctrl K to jump anywhere</span>
        </div>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {map.map(({ key, wide }, i) => {
            const z = zones[key];
            return (
              <Link
                key={key}
                href={z.href}
                style={{ "--tile-rgb": z.rgb, animationDelay: `${i * 35}ms` } as React.CSSProperties}
                onPointerMove={(e) => {
                  const r = e.currentTarget.getBoundingClientRect();
                  e.currentTarget.style.setProperty("--mx", `${e.clientX - r.left}px`);
                  e.currentTarget.style.setProperty("--my", `${e.clientY - r.top}px`);
                }}
                className={`zone-tile animate-rise group flex min-h-28 flex-col justify-between p-4 ${wide ? "sm:col-span-2" : ""}`}
              >
                <div className="flex items-start justify-between gap-2">
                  <svg viewBox="0 0 24 24" className="zone-icon h-6 w-6" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                    <path d={z.icon} />
                  </svg>
                  <span className="hud-label zone-code">{z.code}</span>
                </div>
                <div className="mt-4">
                  <p className="font-display text-base font-semibold leading-tight text-zinc-100">{z.codename}</p>
                  <p className="mt-0.5 truncate text-xs text-zinc-500">
                    <span className="text-zinc-400">{z.label}</span>
                    {zoneStat[key] && <> · {zoneStat[key]}</>}
                  </p>
                </div>
              </Link>
            );
          })}
        </div>
      </section>

      {/* Telemetry: the detailed widgets, still customizable. */}
      <section aria-labelledby="telemetry-title" className="flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <h2 id="telemetry-title" className="hud-label text-zinc-400">
            Telemetry
          </h2>
          <span className="h-px flex-1 bg-gradient-to-r from-[rgb(var(--accent-rgb)/0.35)] to-transparent" />
          {!editing && (
            <button
              onClick={() => setEditing({ order: [...layout.order], hidden: new Set(layout.hidden) })}
              className="hud-label rounded-md border border-zinc-700 px-3 py-1.5 text-zinc-300 hover:border-[rgb(var(--accent-rgb)/0.6)] hover:text-white"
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
      </section>
    </div>
  );
}

function B({ children, tone }: { children: React.ReactNode; tone?: "alert" }) {
  return <span className={`font-semibold ${tone === "alert" ? "text-red-400" : "text-zinc-100"}`}>{children}</span>;
}

function Vital({ label, href, alert, children }: { label: string; href: string; alert?: boolean; children: React.ReactNode }) {
  return (
    <Link href={href} className="group relative px-4 py-4 transition-colors hover:bg-[rgb(var(--accent-rgb)/0.05)] sm:border-l sm:border-[rgb(255_70_80/0.08)] sm:first:border-l-0 [&:nth-child(n+3)]:border-t [&:nth-child(n+3)]:border-[rgb(255_70_80/0.08)] sm:[&:nth-child(n+3)]:border-t-0">
      <p className={`hud-label ${alert ? "text-red-400" : "text-zinc-500"} group-hover:text-zinc-300`}>{label}</p>
      <div className="font-display mt-1.5 flex items-baseline text-2xl font-semibold tabular-nums text-zinc-100 sm:text-3xl">{children}</div>
    </Link>
  );
}

function Ring({ ratio }: { ratio: number }) {
  const r = 9;
  const c = 2 * Math.PI * r;
  return (
    <svg viewBox="0 0 24 24" className="h-7 w-7 -rotate-90" aria-label={`${Math.round(ratio * 100)}% of the step goal`}>
      <circle cx="12" cy="12" r={r} fill="none" stroke="rgb(255 255 255 / 0.08)" strokeWidth="3" />
      <circle cx="12" cy="12" r={r} fill="none" stroke="rgb(var(--accent-hi-rgb))" strokeWidth="3" strokeLinecap="round" strokeDasharray={c} strokeDashoffset={c * (1 - ratio)} className="transition-[stroke-dashoffset] duration-1000" />
    </svg>
  );
}

function LevelBadge({ progress }: { progress: Progress | null }) {
  const ratio = progress ? levelRatio(progress.level) : 0;
  return (
    <Link href="/character" className="group flex items-center gap-4 lg:min-w-72" aria-label={progress ? `Level ${progress.level.level}, ${progress.title}. Open Character Progression` : "Character Progression"}>
      <span className="relative grid h-16 w-14 shrink-0 place-items-center">
        <svg viewBox="0 0 56 64" className="absolute inset-0 h-full w-full drop-shadow-[0_0_14px_rgb(var(--accent-rgb)/0.55)] transition-transform duration-500 group-hover:rotate-[30deg]" aria-hidden>
          <path d="M28 2 54 17v30L28 62 2 47V17Z" fill="rgb(var(--accent-deep-rgb) / 0.55)" stroke="rgb(var(--accent-hi-rgb))" strokeWidth="1.5" />
        </svg>
        <span className="font-display relative text-xl font-bold text-white">{progress?.level.level ?? "·"}</span>
      </span>
      <span className="min-w-0 flex-1">
        <span className="hud-label block text-zinc-500">Level · {progress?.title ?? "…"}</span>
        <span className="mt-1.5 block h-1.5 overflow-hidden bg-white/[0.06]">
          {progress && <span className="xp-fill block h-full bg-gradient-to-r from-[rgb(var(--accent-deep-rgb))] via-[rgb(var(--accent-rgb))] to-[rgb(var(--accent-hi-rgb))]" style={{ width: `${Math.max(2, ratio * 100)}%` }} />}
        </span>
        <span className="hud-label mt-1.5 block text-zinc-600">
          {progress ? `${(progress.level.xp - progress.level.from).toLocaleString()} / ${(progress.level.to - progress.level.from).toLocaleString()} XP` : "Loading"}
        </span>
      </span>
    </Link>
  );
}

function Widget({ title, href, children }: { title: string; href: string; children: React.ReactNode }) {
  return (
    <Link href={href} className="rounded-xl border border-zinc-200 p-4 hover:border-zinc-400 dark:border-zinc-800 dark:hover:border-zinc-600">
      <div className="hud-label text-zinc-500">{title}</div>
      <div className="mt-2">{children}</div>
    </Link>
  );
}

const Big = ({ children }: { children: React.ReactNode }) => <div className="text-2xl font-semibold tabular-nums">{children}</div>;
const Sub = ({ children }: { children: React.ReactNode }) => <div className="mt-1 text-xs text-zinc-500">{children}</div>;
