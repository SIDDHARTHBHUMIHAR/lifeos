"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { type Resource, type ResourceKind, type ResourceStatus, knowledgeApi } from "@/lib/knowledge";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";
const kinds: ResourceKind[] = ["book", "course", "article", "video", "podcast", "other"];
const defaultUnit: Record<ResourceKind, string> = { book: "pages", course: "lessons", article: "", video: "minutes", podcast: "episodes", other: "" };
const sections: { status: ResourceStatus; label: string }[] = [
  { status: "in_progress", label: "In progress" },
  { status: "want", label: "Reading & learning list" },
  { status: "done", label: "Finished" },
  { status: "dropped", label: "Dropped" },
];

export function LearningPanel() {
  const [items, setItems] = useState<Resource[]>([]);
  const load = useCallback(() => {
    knowledgeApi.resources().then(setItems).catch(() => {});
  }, []);
  useEffect(load, [load]);

  return (
    <div className="flex flex-col gap-6">
      <NewResourceForm onCreated={load} />
      {items.length === 0 && <p className="text-sm text-zinc-500">Add books, courses and articles you want to get through.</p>}
      {sections.map((s) => {
        const list = items.filter((r) => r.status === s.status);
        if (list.length === 0) return null;
        return (
          <section key={s.status}>
            <h3 className="text-sm font-medium">
              {s.label} <span className="font-normal text-zinc-500">{list.length}</span>
            </h3>
            <ul className="mt-2 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {list.map((r) => (
                <ResourceCard key={r.id} r={r} onChange={load} />
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

function ResourceCard({ r, onChange }: { r: Resource; onChange: () => void }) {
  const pct = r.progress_total ? Math.min(100, Math.round((r.progress_current / r.progress_total) * 100)) : null;
  const save = (body: Partial<Resource>) => knowledgeApi.saveResource(r.id, body).then(onChange);
  return (
    <li className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="truncate text-sm font-medium">
            {r.url ? (
              <a href={r.url} target="_blank" rel="noreferrer noopener" className="hover:underline">
                {r.title}
              </a>
            ) : (
              r.title
            )}
          </div>
          <div className="truncate text-xs capitalize text-zinc-500">
            {r.kind}
            {r.creator && <span className="normal-case"> · {r.creator}</span>}
          </div>
        </div>
        {r.rating && <span className="shrink-0 text-xs text-zinc-500" aria-label={`Rated ${r.rating} of 5`}>{"★".repeat(r.rating)}</span>}
      </div>
      {pct !== null && (
        <div>
          <div className="h-1.5 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
            <div className="h-full rounded-full" style={{ width: `${pct}%`, background: "var(--viz-series-1)" }} />
          </div>
          <div className="mt-1 text-xs tabular-nums text-zinc-500">
            {r.progress_current} / {r.progress_total} {r.unit} · {pct}%
          </div>
        </div>
      )}
      <div className="mt-auto flex flex-wrap gap-3 text-xs text-zinc-500">
        {r.status !== "done" && r.progress_total && (
          <form
            className="flex items-center gap-1"
            onSubmit={(e) => {
              e.preventDefault();
              const v = Number(new FormData(e.currentTarget).get("p"));
              if (!Number.isNaN(v)) save({ progress_current: v });
            }}
          >
            <input name="p" type="number" min={0} max={r.progress_total} defaultValue={r.progress_current} className="w-16 rounded border border-zinc-300 bg-transparent px-1 py-0.5 dark:border-zinc-700" aria-label="Progress" />
            <button className="hover:text-zinc-900 dark:hover:text-zinc-100">Update</button>
          </form>
        )}
        {r.status === "want" && (
          <button onClick={() => save({ status: "in_progress" })} className="hover:text-zinc-900 dark:hover:text-zinc-100">
            Start
          </button>
        )}
        {r.status === "in_progress" && (
          <button onClick={() => save({ status: "done" })} className="hover:text-zinc-900 dark:hover:text-zinc-100">
            Finish
          </button>
        )}
        {r.status === "done" && (
          <select value={r.rating ?? ""} onChange={(e) => save({ rating: e.target.value ? Number(e.target.value) : null })} className="bg-transparent" aria-label="Rating">
            <option value="">Rate…</option>
            {[5, 4, 3, 2, 1].map((n) => (
              <option key={n} value={n}>
                {"★".repeat(n)}
              </option>
            ))}
          </select>
        )}
        <button onClick={() => confirm(`Delete "${r.title}"?`) && knowledgeApi.deleteResource(r.id).then(onChange)} className="ml-auto hover:text-red-600">
          Delete
        </button>
      </div>
    </li>
  );
}

function NewResourceForm({ onCreated }: { onCreated: () => void }) {
  const [kind, setKind] = useState<ResourceKind>("book");
  const [title, setTitle] = useState("");
  const [creator, setCreator] = useState("");
  const [total, setTotal] = useState("");
  const [url, setUrl] = useState("");
  const [error, setError] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await knowledgeApi.saveResource(null, {
        kind, title, creator: creator || null, url: url || null,
        progress_total: total ? Number(total) : null, unit: defaultUnit[kind] || null,
      });
      setTitle("");
      setCreator("");
      setTotal("");
      setUrl("");
      onCreated();
    } catch (err) {
      setError(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not save");
    }
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
      <div className="flex flex-wrap gap-2">
        <select value={kind} onChange={(e) => setKind(e.target.value as ResourceKind)} className={`${input} capitalize`} aria-label="Type">
          {kinds.map((k) => (
            <option key={k} value={k}>
              {k}
            </option>
          ))}
        </select>
        <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Title" required className={`${input} min-w-48 flex-[2]`} aria-label="Title" />
        <input value={creator} onChange={(e) => setCreator(e.target.value)} placeholder={kind === "course" ? "Instructor / platform" : "Author"} className={`${input} min-w-36 flex-1`} aria-label="Creator" />
        {defaultUnit[kind] && (
          <input value={total} onChange={(e) => setTotal(e.target.value)} type="number" min={1} placeholder={`Total ${defaultUnit[kind]}`} className={`${input} w-32`} aria-label="Total" />
        )}
        <input value={url} onChange={(e) => setUrl(e.target.value)} type="url" placeholder="Link (optional)" className={`${input} min-w-40 flex-1`} aria-label="Link" />
        <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">Add</button>
      </div>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </form>
  );
}
