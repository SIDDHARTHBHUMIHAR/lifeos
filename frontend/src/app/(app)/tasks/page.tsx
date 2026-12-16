"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useMemo, useState } from "react";
import { TaskBoard } from "@/components/tasks/task-board";
import { TaskEditor } from "@/components/tasks/task-editor";
import { TaskRow, priorityBar } from "@/components/tasks/task-row";
import { useAuth } from "@/lib/auth";
import { type Category, type Project, type Status, type Task, priorities, taskApi, todayIn } from "@/lib/tasks";

export default function TasksPage() {
  return (
    <Suspense>
      <Tasks />
    </Suspense>
  );
}

function Tasks() {
  const { user } = useAuth();
  const router = useRouter();
  const params = useSearchParams();
  const view = params.get("view") === "board" ? "board" : "list";
  const projectFilter = params.get("project") ?? "";
  const [tasks, setTasks] = useState<Task[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [search, setSearch] = useState("");
  const [tag, setTag] = useState("");
  const [showDone, setShowDone] = useState(false);
  const [editing, setEditing] = useState<Task | "new" | null>(null);
  const [quick, setQuick] = useState("");
  const [prio, setPrio] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const today = todayIn(user?.profile?.timezone);

  const query = useMemo(() => {
    const q = new URLSearchParams({ page_size: "500" });
    if (view === "board") q.set("sort", "board");
    if (showDone || view === "board") q.set("include_done", "true");
    if (projectFilter) q.set("project_id", projectFilter);
    if (search) q.set("q", search);
    if (tag) q.set("tag", tag);
    return q.toString();
  }, [view, showDone, projectFilter, search, tag]);

  const load = useCallback(() => {
    taskApi.list(query).then(setTasks).catch((e: Error) => setError(e.message));
  }, [query]);
  useEffect(load, [load]);
  useEffect(() => {
    taskApi.projects().then(setProjects).catch(() => {});
    taskApi.categories().then(setCategories).catch(() => {});
  }, []);

  const projectMap = useMemo(() => new Map(projects.map((p) => [p.id, p])), [projects]);
  const categoryMap = useMemo(() => new Map(categories.map((c) => [c.id, c])), [categories]);

  function setParam(key: string, value: string) {
    const q = new URLSearchParams(params.toString());
    if (value) q.set(key, value);
    else q.delete(key);
    router.replace(`/tasks?${q}`);
  }

  async function toggle(t: Task) {
    // Optimistic: flip locally, then reload to pick up a spawned recurring occurrence.
    setTasks((all) => all.map((x) => (x.id === t.id ? { ...x, status: t.status === "done" ? "todo" : "done" } : x)));
    try {
      if (t.status === "done") await taskApi.update(t.id, { status: "todo" }, t.updated_at);
      else await taskApi.complete(t.id);
    } finally {
      load();
    }
  }

  async function move(t: Task, status: Status, position: number) {
    setTasks((all) => all.map((x) => (x.id === t.id ? { ...x, status, position } : x)));
    try {
      await taskApi.update(t.id, { status, position }, t.updated_at);
    } finally {
      load();
    }
  }

  async function quickAdd(e: React.FormEvent) {
    e.preventDefault();
    const title = quick.trim();
    if (!title) return;
    setQuick("");
    await taskApi.create({ title, project_id: projectFilter && projectFilter !== "none" ? projectFilter : null });
    load();
  }

  const shown = useMemo(() => (prio === null ? tasks : tasks.filter((t) => t.priority === prio)), [tasks, prio]);
  const groups = useMemo(() => groupByDue(shown, today), [shown, today]);
  // The threat board: open work by priority, most urgent first.
  const threat = useMemo(() => {
    const open = tasks.filter((t) => t.status !== "done");
    return [4, 3, 2, 1, 0].map((p) => ({ p, n: open.filter((t) => t.priority === p).length }));
  }, [tasks]);
  const activeProject = projectFilter && projectFilter !== "none" ? projectMap.get(projectFilter) : undefined;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{activeProject ? activeProject.name : projectFilter === "none" ? "Inbox" : "Tasks"}</h1>
        <div className="flex items-center gap-2">
          <div className="flex rounded-lg border border-zinc-300 p-0.5 text-sm dark:border-zinc-700" role="tablist">
            {(["list", "board"] as const).map((v) => (
              <button
                key={v}
                role="tab"
                aria-selected={view === v}
                onClick={() => setParam("view", v === "list" ? "" : v)}
                className={`rounded-md px-3 py-1 capitalize ${view === v ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : ""}`}
              >
                {v}
              </button>
            ))}
          </div>
          <button
            onClick={() => setEditing("new")}
            className="rounded-lg bg-zinc-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900"
          >
            New task
          </button>
        </div>
      </div>

      <form onSubmit={quickAdd}>
        <input
          value={quick}
          onChange={(e) => setQuick(e.target.value)}
          placeholder="Quick add a task and press Enter"
          className="w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100"
        />
      </form>

      <div className="flex flex-wrap items-center gap-2 text-sm">
        <select value={projectFilter} onChange={(e) => setParam("project", e.target.value)} className={filterCls} aria-label="Project">
          <option value="">All projects</option>
          <option value="none">Inbox</option>
          {projects.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Search" className={filterCls} aria-label="Search" />
        <input value={tag} onChange={(e) => setTag(e.target.value.replace(/^#/, ""))} placeholder="#tag" className={`${filterCls} w-28`} aria-label="Tag" />
        {view === "list" && (
          <label className="flex items-center gap-1.5 text-zinc-500">
            <input type="checkbox" checked={showDone} onChange={(e) => setShowDone(e.target.checked)} /> Show completed
          </label>
        )}
      </div>

      {view === "list" && tasks.some((t) => t.status !== "done") && (
        <div className="flex flex-wrap items-center gap-2" role="group" aria-label="Filter by priority">
          <span className="hud-label mr-1 text-zinc-600">Threat board</span>
          {threat.map(({ p, n }) => (
            <button
              key={p}
              onClick={() => setPrio(prio === p ? null : p)}
              aria-pressed={prio === p}
              disabled={n === 0 && prio !== p}
              className={`flex items-center gap-2 border px-2.5 py-1 text-xs transition-colors disabled:opacity-30 ${prio === p ? "border-white/40 bg-white/[0.06] text-white" : "border-white/[0.08] text-zinc-400 hover:border-white/20"}`}
            >
              <span className="h-2 w-2" style={{ background: priorityBar[p] === "transparent" ? "#3d2c2d" : priorityBar[p], boxShadow: p >= 3 ? `0 0 8px ${priorityBar[p]}` : "none" }} />
              {priorities[p]}
              <span className="font-display font-semibold tabular-nums text-zinc-100">{n}</span>
            </button>
          ))}
          {prio !== null && (
            <button onClick={() => setPrio(null)} className="hud-label text-zinc-500 hover:text-white">
              Clear
            </button>
          )}
        </div>
      )}

      {error && <p className="text-sm text-red-600">{error}</p>}

      {view === "board" ? (
        <TaskBoard tasks={tasks} projects={projectMap} categories={categoryMap} today={today} onMove={move} onToggle={toggle} onOpen={setEditing} />
      ) : shown.length === 0 ? (
        <p className="text-sm text-zinc-500">{prio !== null ? `No ${priorities[prio].toLowerCase()}-priority tasks here.` : "No tasks here. Add one above."}</p>
      ) : (
        <div className="flex flex-col gap-6">
          {groups.map((g) =>
            g.tasks.length === 0 ? null : (
              <section key={g.key}>
                <h2 className={`text-sm font-medium ${g.key === "overdue" ? "text-red-600 dark:text-red-400" : ""}`}>
                  {g.label} <span className="font-normal text-zinc-500">{g.tasks.length}</span>
                </h2>
                <ul className="mt-2 divide-y divide-zinc-100 dark:divide-zinc-900">
                  {g.tasks.map((t, i) => (
                    <li key={t.id} className="slide-in py-2 pl-3" style={{ animationDelay: `${Math.min(i, 12) * 30}ms` }}>
                      <TaskRow
                        task={t}
                        project={t.project_id ? projectMap.get(t.project_id) : undefined}
                        category={t.category_id ? categoryMap.get(t.category_id) : undefined}
                        today={today}
                        onToggle={toggle}
                        onOpen={setEditing}
                      />
                    </li>
                  ))}
                </ul>
              </section>
            ),
          )}
        </div>
      )}

      {editing && (
        <TaskEditor
          task={editing === "new" ? null : editing}
          projects={projects}
          categories={categories}
          defaults={editing === "new" && activeProject ? { project_id: activeProject.id } : undefined}
          onClose={() => setEditing(null)}
          onSaved={() => {
            setEditing(null);
            load();
          }}
        />
      )}
    </div>
  );
}

const filterCls =
  "rounded-lg border border-zinc-300 bg-transparent px-2.5 py-1.5 outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

function groupByDue(tasks: Task[], today: string) {
  const weekAhead = new Date(today + "T00:00:00Z");
  weekAhead.setUTCDate(weekAhead.getUTCDate() + 7);
  const week = weekAhead.toISOString().slice(0, 10);
  const groups = [
    { key: "overdue", label: "Overdue", tasks: [] as Task[] },
    { key: "today", label: "Today", tasks: [] as Task[] },
    { key: "week", label: "Next 7 days", tasks: [] as Task[] },
    { key: "later", label: "Later", tasks: [] as Task[] },
    { key: "none", label: "No date", tasks: [] as Task[] },
    { key: "done", label: "Completed", tasks: [] as Task[] },
  ];
  const by = Object.fromEntries(groups.map((g) => [g.key, g.tasks]));
  for (const t of tasks) {
    if (t.status === "done") by.done.push(t);
    else if (!t.due_date) by.none.push(t);
    else if (t.due_date < today) by.overdue.push(t);
    else if (t.due_date === today) by.today.push(t);
    else if (t.due_date <= week) by.week.push(t);
    else by.later.push(t);
  }
  return groups;
}
