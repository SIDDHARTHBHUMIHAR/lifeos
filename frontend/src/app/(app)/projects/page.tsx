"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { ProgressRing } from "@/components/experience/viz";
import { api, ApiRequestError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { addDays } from "@/lib/calendar";
import { type Category, type Color, type Project, type Task, colorVar, colors, taskApi, todayIn } from "@/lib/tasks";

type Status = { key: "complete" | "off" | "risk" | "on" | "standby"; label: string; color: string; blink?: boolean };

// A mission's state from its tasks: overdue work puts it off track, blocked work at risk.
function statusOf(p: Project, overdue: number, blocked: number): Status {
  if (p.open_tasks === 0 && p.done_tasks > 0) return { key: "complete", label: "Complete", color: "#4ade80" };
  if (p.open_tasks === 0) return { key: "standby", label: "Standby", color: "#7a6561" };
  if (overdue > 0) return { key: "off", label: "Off track", color: "#ff4d4d", blink: true };
  if (blocked > 0) return { key: "risk", label: "At risk", color: "#fbbf24" };
  return { key: "on", label: "On track", color: "#4ade80" };
}

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export default function ProjectsPage() {
  const { user } = useAuth();
  const today = todayIn(user?.profile?.timezone);
  const [projects, setProjects] = useState<Project[] | null>(null); // null until loaded
  const [tasks, setTasks] = useState<Task[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  const [categories, setCategories] = useState<Category[]>([]);
  const [showArchived, setShowArchived] = useState(false);

  const load = useCallback(() => {
    taskApi.projects(showArchived).then(setProjects).catch(() => {});
    taskApi.categories().then(setCategories).catch(() => {});
    taskApi.list("include_done=true&page_size=500").then(setTasks).catch(() => {});
  }, [showArchived]);

  const byProject = useMemo(() => {
    const m = new Map<string, Task[]>();
    for (const t of tasks) if (t.project_id) m.set(t.project_id, [...(m.get(t.project_id) ?? []), t]);
    return m;
  }, [tasks]);
  useEffect(load, [load]);

  async function archive(p: Project) {
    await api(`/projects/${p.id}`, { method: "PATCH", body: JSON.stringify({ archived: !p.archived_at }) });
    load();
  }

  async function remove(p: Project) {
    if (!confirm(`Delete project "${p.name}"? Its tasks move to the Inbox.`)) return;
    await api(`/projects/${p.id}`, { method: "DELETE" });
    load();
  }

  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h1 className="text-2xl font-semibold tracking-tight">Projects</h1>
          <label className="flex items-center gap-1.5 text-sm text-zinc-500">
            <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} /> Show archived
          </label>
        </div>
        <NameColorForm placeholder="New project name" endpoint="/projects" onCreated={load} />
        {projects?.length === 0 && <p className="text-sm text-zinc-500">No projects yet.</p>}
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {projects?.map((p, i) => {
            const total = p.open_tasks + p.done_tasks;
            const list = byProject.get(p.id) ?? [];
            const openList = list.filter((t) => t.status !== "done");
            const overdue = openList.filter((t) => t.due_date && t.due_date < today).length;
            const blocked = openList.filter((t) => t.status === "blocked").length;
            const next = openList.filter((t) => t.due_date && t.due_date >= today).sort((a, b) => (a.due_date! < b.due_date! ? -1 : 1))[0];
            const st = statusOf(p, overdue, blocked);
            const expanded = open === p.id;
            return (
              <li
                key={p.id}
                style={{ animationDelay: `${i * 50}ms` }}
                className={`animate-rise min-w-0 rounded-xl border border-zinc-200 p-4 dark:border-zinc-800 ${expanded ? "sm:col-span-2 lg:col-span-3" : ""} ${p.archived_at ? "opacity-60" : ""}`}
              >
                <div className="flex items-start gap-4">
                  <ProgressRing ratio={total ? p.done_tasks / total : 0} size={58} stroke={5} color={colorVar(p.color)} label={`${total ? Math.round((p.done_tasks / total) * 100) : 0}% complete`}>
                    <span className="font-display text-sm font-semibold tabular-nums">{total ? Math.round((p.done_tasks / total) * 100) : 0}%</span>
                  </ProgressRing>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between gap-2">
                      <span className="hud-label text-zinc-600">MSN-{String(i + 1).padStart(2, "0")}</span>
                      <span className="hud-label flex items-center gap-1.5" style={{ color: st.color }}>
                        <span className={`lamp ${st.blink ? "blink" : ""}`} />
                        {st.label}
                      </span>
                    </div>
                    <Link href={`/tasks?project=${p.id}`} className="font-display mt-1 block truncate text-lg font-semibold hover:underline">
                      {p.name}
                      {p.archived_at && <span className="ml-2 text-xs font-normal text-zinc-500">archived</span>}
                    </Link>
                    <p className="text-xs text-zinc-500">
                      {p.open_tasks} open · {p.done_tasks} done
                      {overdue > 0 && <span className="text-red-400"> · {overdue} overdue</span>}
                      {blocked > 0 && <span className="text-amber-400"> · {blocked} blocked</span>}
                    </p>
                  </div>
                </div>
                <p className="mt-3 truncate border-l-2 pl-2 text-xs text-zinc-400" style={{ borderColor: colorVar(p.color) }}>
                  {next ? (
                    <>
                      <span className="hud-label mr-1 text-zinc-600">Next objective</span> {next.title} · {next.due_date === today ? "today" : next.due_date}
                    </>
                  ) : openList.length ? (
                    <span className="text-zinc-500">No dated objectives ahead.</span>
                  ) : (
                    <span className="text-zinc-500">All objectives cleared.</span>
                  )}
                </p>
                {expanded && <MissionTimeline tasks={list} today={today} color={colorVar(p.color)} />}
                <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-zinc-500">
                  <button onClick={() => setOpen(expanded ? null : p.id)} aria-expanded={expanded} className="hud-label text-[rgb(var(--accent-hi-rgb))] hover:text-white">
                    {expanded ? "Hide timeline" : "Timeline"}
                  </button>
                  <Link href={`/tasks?project=${p.id}&view=board`} className="hover:text-zinc-900 dark:hover:text-zinc-100">
                    Board
                  </Link>
                  <span className="ml-auto flex gap-3">
                    <button onClick={() => archive(p)} className="hover:text-zinc-900 dark:hover:text-zinc-100">
                      {p.archived_at ? "Unarchive" : "Archive"}
                    </button>
                    <button onClick={() => remove(p)} className="hover:text-red-600">
                      Delete
                    </button>
                  </span>
                </div>
              </li>
            );
          })}
        </ul>
      </section>

      <section className="flex flex-col gap-4">
        <h2 className="text-lg font-semibold tracking-tight">Categories</h2>
        <NameColorForm placeholder="New category name" endpoint="/task-categories" onCreated={load} />
        <ul className="flex flex-wrap gap-2">
          {categories.map((c) => (
            <li key={c.id} className="flex items-center gap-2 rounded-full border border-zinc-200 px-3 py-1 text-sm dark:border-zinc-800">
              <span className="h-2 w-2 rounded-full" style={{ background: colorVar(c.color) }} />
              {c.name}
              <button
                aria-label={`Delete category ${c.name}`}
                onClick={async () => {
                  if (confirm(`Delete category "${c.name}"? Tasks keep everything else.`)) {
                    await api(`/task-categories/${c.id}`, { method: "DELETE" });
                    load();
                  }
                }}
                className="text-zinc-500 hover:text-red-600"
              >
                ✕
              </button>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}

function NameColorForm({ placeholder, endpoint, onCreated }: { placeholder: string; endpoint: string; onCreated: () => void }) {
  const [name, setName] = useState("");
  const [color, setColor] = useState<Color>("blue");
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await api(endpoint, { method: "POST", body: JSON.stringify({ name, color }) });
      setName("");
      onCreated();
    } catch (err) {
      setError(err instanceof ApiRequestError ? err.error.message : "Could not create");
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <input value={name} onChange={(e) => setName(e.target.value)} placeholder={placeholder} required className={`${input} min-w-0 flex-1`} />
        <div className="flex gap-1" role="radiogroup" aria-label="Color">
          {colors.map((c) => (
            <button
              key={c}
              type="button"
              role="radio"
              aria-checked={color === c}
              aria-label={c}
              onClick={() => setColor(c)}
              className={`h-6 w-6 rounded-full border-2 ${color === c ? "border-zinc-900 dark:border-zinc-100" : "border-transparent"}`}
              style={{ background: colorVar(c) }}
            />
          ))}
        </div>
        <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}

const PAST = 14;
const AHEAD = 28;

/** A project's tasks on a line from two weeks ago to four weeks ahead, today marked. */
function MissionTimeline({ tasks, today, color }: { tasks: Task[]; today: string; color: string }) {
  const [hover, setHover] = useState<string | null>(null);
  const start = addDays(today, -PAST);
  const end = addDays(today, AHEAD);
  const span = PAST + AHEAD;
  const pos = (d: string) => ((new Date(d + "T00:00:00Z").getTime() - new Date(start + "T00:00:00Z").getTime()) / 86_400_000 / span) * 100;
  // Done tasks sit on the day they were finished; open ones on their due date.
  const points = tasks
    .map((t) => {
      const done = t.status === "done";
      const day = done ? t.completed_at?.slice(0, 10) ?? t.due_date : t.due_date;
      return day && day >= start && day <= end ? { t, day, done, late: !done && day < today } : null;
    })
    .filter((x): x is NonNullable<typeof x> => !!x)
    .sort((a, b) => (a.day < b.day ? -1 : 1));
  const stack = new Map<string, number>();
  const undated = tasks.filter((t) => t.status !== "done" && !t.due_date).length;
  const active = points.find((p) => p.t.id === hover);
  return (
    <div className="mt-4">
      <div className="relative h-24 select-none" role="list" aria-label="Mission timeline">
        <div className="absolute inset-x-0 top-1/2 h-px bg-white/10" />
        {[0, 7, 14, 21, 28, 35, 42].map((d) => (
          <span key={d} className="hud-label absolute bottom-0 -translate-x-1/2 text-[9px] text-zinc-700" style={{ left: `${(d / span) * 100}%` }}>
            {d === PAST ? "" : new Date(addDays(start, d) + "T00:00:00Z").toLocaleDateString(undefined, { month: "short", day: "numeric", timeZone: "UTC" })}
          </span>
        ))}
        <div className="now-line absolute top-1 bottom-4 w-px bg-[rgb(var(--accent-hi-rgb))]" style={{ left: `${pos(today)}%` }}>
          <span className="hud-label absolute -top-1 left-1.5 text-[9px] text-[rgb(var(--accent-hi-rgb))]">Today</span>
        </div>
        {points.map((p, i) => {
          const n = stack.get(p.day) ?? 0;
          stack.set(p.day, n + 1);
          const up = n % 2 === 0;
          const off = Math.floor(n / 2) * 12 + 8;
          return (
            <button
              key={p.t.id}
              role="listitem"
              onMouseEnter={() => setHover(p.t.id)}
              onMouseLeave={() => setHover(null)}
              onFocus={() => setHover(p.t.id)}
              onBlur={() => setHover(null)}
              aria-label={`${p.t.title}: ${p.done ? "done" : p.late ? "overdue" : "due"} ${p.day}`}
              className="slide-in absolute h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-full transition-transform hover:scale-150 focus-visible:scale-150"
              style={{
                left: `${pos(p.day)}%`,
                top: `calc(50% ${up ? "-" : "+"} ${off}px)`,
                animationDelay: `${i * 25}ms`,
                background: p.done ? color : "transparent",
                border: `2px solid ${p.late ? "#ff4d4d" : color}`,
                boxShadow: p.late ? "0 0 10px #ff4d4d" : p.done ? `0 0 8px ${color}` : "none",
              }}
            />
          );
        })}
      </div>
      <p className="mt-1 min-h-5 text-xs text-zinc-400">
        {active ? (
          <>
            <span className="text-zinc-100">{active.t.title}</span> · {active.done ? "done" : active.late ? "overdue since" : "due"} {active.day}
          </>
        ) : (
          <span className="text-zinc-600">
            ● done · ○ due · <span className="text-red-400">○</span> overdue{undated ? ` · ${undated} open without a date` : ""}
          </span>
        )}
      </p>
    </div>
  );
}
