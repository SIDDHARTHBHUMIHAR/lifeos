"use client";

import { useEffect, useRef, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import {
  type Category,
  type Project,
  type Recurrence,
  type Task,
  type TaskPatch,
  priorities,
  statuses,
  taskApi,
  weekdayNames,
} from "@/lib/tasks";

type Props = {
  task: Task | null; // null = new task
  projects: Project[];
  categories: Category[];
  defaults?: TaskPatch;
  onClose: () => void;
  onSaved: () => void;
};

const input =
  "w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export function TaskEditor({ task, projects, categories, defaults, onClose, onSaved }: Props) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [form, setForm] = useState(() => toForm(task, defaults));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    dialog.current?.showModal();
  }, []);

  const set = <K extends keyof FormState>(key: K, value: FormState[K]) => setForm((f) => ({ ...f, [key]: value }));

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErrors({});
    const body = fromForm(form);
    try {
      if (task) await taskApi.update(task.id, body, task.updated_at);
      else await taskApi.create(body);
      onSaved();
    } catch (err) {
      if (err instanceof ApiRequestError && err.error.details) setErrors(err.error.details as Record<string, string>);
      else setErrors({ form: err instanceof Error ? err.message : "Could not save" });
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!task || !confirm(`Delete "${task.title}"?`)) return;
    await taskApi.remove(task.id);
    onSaved();
  }

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      className="m-auto w-[min(36rem,calc(100vw-2rem))] rounded-xl border border-zinc-200 bg-white p-0 text-zinc-900 backdrop:bg-black/40 dark:border-zinc-800 dark:bg-zinc-950 dark:text-zinc-100"
    >
      <form onSubmit={save} className="flex flex-col gap-4 p-5">
        <div className="flex items-center justify-between">
          <h2 className="font-semibold">{task ? "Edit task" : "New task"}</h2>
          <button type="button" onClick={() => dialog.current?.close()} aria-label="Close" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
            ✕
          </button>
        </div>

        <Field label="Title" error={errors.title}>
          <input autoFocus value={form.title} onChange={(e) => set("title", e.target.value)} className={input} />
        </Field>
        <Field label="Description" error={errors.description}>
          <textarea rows={3} value={form.description} onChange={(e) => set("description", e.target.value)} className={input} />
        </Field>

        <div className="grid grid-cols-2 gap-3">
          <Field label="Status" error={errors.status}>
            <select value={form.status} onChange={(e) => set("status", e.target.value as Task["status"])} className={input}>
              {statuses.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Priority" error={errors.priority}>
            <select value={form.priority} onChange={(e) => set("priority", Number(e.target.value))} className={input}>
              {priorities.map((p, i) => (
                <option key={p} value={i}>
                  {p}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Due date" error={errors.due_date}>
            <input type="date" value={form.due_date} onChange={(e) => set("due_date", e.target.value)} className={input} />
          </Field>
          <Field label="Time" error={errors.due_time}>
            <input type="time" value={form.due_time} disabled={!form.due_date} onChange={(e) => set("due_time", e.target.value)} className={input} />
          </Field>
          <Field label="Project" error={errors.project_id}>
            <select value={form.project_id} onChange={(e) => set("project_id", e.target.value)} className={input}>
              <option value="">Inbox</option>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </Field>
          <Field label="Category" error={errors.category_id}>
            <select value={form.category_id} onChange={(e) => set("category_id", e.target.value)} className={input}>
              <option value="">None</option>
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </Field>
        </div>

        <Field label="Tags (comma-separated)" error={errors.tags}>
          <input value={form.tags} onChange={(e) => set("tags", e.target.value)} placeholder="go, backend" className={input} />
        </Field>

        <Field label="Repeat" error={errors.recurrence}>
          <div className="flex flex-wrap items-center gap-2">
            <select value={form.freq} onChange={(e) => set("freq", e.target.value as FormState["freq"])} className={`${input} w-auto`}>
              <option value="">Doesn&apos;t repeat</option>
              <option value="daily">Daily</option>
              <option value="weekly">Weekly</option>
              <option value="monthly">Monthly</option>
              <option value="yearly">Yearly</option>
            </select>
            {form.freq && (
              <>
                <label className="flex items-center gap-1 text-sm text-zinc-500">
                  every
                  <input type="number" min={1} max={365} value={form.interval} onChange={(e) => set("interval", Number(e.target.value))} className={`${input} w-16`} />
                </label>
                <label className="flex items-center gap-1 text-sm text-zinc-500">
                  until
                  <input type="date" value={form.until} onChange={(e) => set("until", e.target.value)} className={`${input} w-auto`} />
                </label>
              </>
            )}
          </div>
          {form.freq === "weekly" && (
            <div className="mt-2 flex flex-wrap gap-1" role="group" aria-label="Repeat on">
              {weekdayNames.map((name, i) => {
                const on = form.weekdays.includes(i);
                return (
                  <button
                    key={name}
                    type="button"
                    aria-pressed={on}
                    onClick={() => set("weekdays", on ? form.weekdays.filter((d) => d !== i) : [...form.weekdays, i])}
                    className={`rounded-md border px-2 py-1 text-xs ${on ? "border-zinc-900 bg-zinc-900 text-white dark:border-zinc-100 dark:bg-zinc-100 dark:text-zinc-900" : "border-zinc-300 dark:border-zinc-700"}`}
                  >
                    {name}
                  </button>
                );
              })}
            </div>
          )}
          {form.freq && !form.due_date && <p className="mt-1 text-xs text-zinc-500">Repeating tasks need a due date.</p>}
        </Field>

        {errors.form && <p className="text-sm text-red-600">{errors.form}</p>}

        <div className="flex items-center justify-between gap-2">
          {task ? (
            <button type="button" onClick={remove} className="text-sm text-red-600 hover:underline dark:text-red-400">
              Delete
            </button>
          ) : (
            <span />
          )}
          <button
            disabled={busy}
            className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-700 disabled:opacity-50 dark:bg-zinc-100 dark:text-zinc-900"
          >
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </dialog>
  );
}

type FormState = {
  title: string;
  description: string;
  status: Task["status"];
  priority: number;
  due_date: string;
  due_time: string;
  project_id: string;
  category_id: string;
  tags: string;
  freq: "" | Recurrence["freq"];
  interval: number;
  weekdays: number[];
  until: string;
};

function toForm(t: Task | null, d?: TaskPatch): FormState {
  const src = { ...d, ...t };
  return {
    title: src.title ?? "",
    description: src.description ?? "",
    status: src.status ?? "todo",
    priority: src.priority ?? 0,
    due_date: src.due_date ?? "",
    due_time: src.due_time ?? "",
    project_id: src.project_id ?? "",
    category_id: src.category_id ?? "",
    tags: (src.tags ?? []).join(", "),
    freq: src.recurrence?.freq ?? "",
    interval: src.recurrence?.interval ?? 1,
    weekdays: src.recurrence?.weekdays ?? [],
    until: src.recurrence?.until ?? "",
  };
}

function fromForm(f: FormState): TaskPatch {
  return {
    title: f.title,
    description: f.description || null,
    status: f.status,
    priority: f.priority,
    due_date: f.due_date || null,
    due_time: f.due_date && f.due_time ? f.due_time : null,
    project_id: f.project_id || null,
    category_id: f.category_id || null,
    tags: f.tags.split(",").map((t) => t.trim()).filter(Boolean),
    recurrence: f.freq
      ? { freq: f.freq, interval: f.interval || 1, ...(f.freq === "weekly" ? { weekdays: f.weekdays } : {}), ...(f.until ? { until: f.until } : {}) }
      : null,
  };
}

function Field({ label, error, children }: { label: string; error?: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 text-sm">
      <span className="font-medium">{label}</span>
      {children}
      {error && <span className="text-red-600 dark:text-red-400">{error}</span>}
    </div>
  );
}
