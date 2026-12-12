"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiRequestError } from "@/lib/api";
import { type Category, type Color, type Project, colorVar, colors, taskApi } from "@/lib/tasks";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export default function ProjectsPage() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [categories, setCategories] = useState<Category[]>([]);
  const [showArchived, setShowArchived] = useState(false);

  const load = useCallback(() => {
    taskApi.projects(showArchived).then(setProjects).catch(() => {});
    taskApi.categories().then(setCategories).catch(() => {});
  }, [showArchived]);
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
        {projects.length === 0 && <p className="text-sm text-zinc-500">No projects yet.</p>}
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {projects.map((p) => {
            const total = p.open_tasks + p.done_tasks;
            return (
              <li key={p.id} className={`rounded-xl border border-zinc-200 p-4 dark:border-zinc-800 ${p.archived_at ? "opacity-60" : ""}`}>
                <Link href={`/tasks?project=${p.id}`} className="flex items-center gap-2 font-medium hover:underline">
                  <span className="h-2.5 w-2.5 rounded-full" style={{ background: colorVar(p.color) }} />
                  {p.name}
                  {p.archived_at && <span className="text-xs font-normal text-zinc-500">archived</span>}
                </Link>
                <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
                  <div className="h-full rounded-full" style={{ width: total ? `${(p.done_tasks / total) * 100}%` : 0, background: colorVar(p.color) }} />
                </div>
                <div className="mt-2 flex items-center justify-between text-xs text-zinc-500">
                  <span>
                    {p.open_tasks} open · {p.done_tasks} done
                  </span>
                  <span className="flex gap-3">
                    <Link href={`/tasks?project=${p.id}&view=board`} className="hover:text-zinc-900 dark:hover:text-zinc-100">
                      Board
                    </Link>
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
