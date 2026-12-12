"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { type Bookmark, knowledgeApi } from "@/lib/knowledge";

const input =
  "rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export function BookmarksPanel() {
  const [items, setItems] = useState<Bookmark[]>([]);
  const [show, setShow] = useState<"" | "unread" | "read">("");
  const [url, setUrl] = useState("");
  const [title, setTitle] = useState("");
  const [tags, setTags] = useState("");
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    knowledgeApi.bookmarks(show ? `status=${show}` : "").then(setItems).catch(() => {});
  }, [show]);
  useEffect(load, [load]);

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    try {
      await knowledgeApi.saveBookmark(null, { url, title, tags: tags.split(",").map((t) => t.trim()).filter(Boolean) });
      setUrl("");
      setTitle("");
      setTags("");
      load();
    } catch (err) {
      setError(err instanceof ApiRequestError ? Object.values((err.error.details as Record<string, string>) ?? {}).join("; ") || err.error.message : "Could not save");
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={add} className="flex flex-col gap-2 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800">
        <div className="flex flex-wrap gap-2">
          <input value={url} onChange={(e) => setUrl(e.target.value)} type="url" placeholder="https://…" required className={`${input} min-w-56 flex-[2]`} aria-label="URL" />
          <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Title (optional)" className={`${input} min-w-40 flex-1`} aria-label="Title" />
          <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="Tags" className={`${input} w-36`} aria-label="Tags" />
          <button className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">Save</button>
        </div>
        {error && <p className="text-sm text-red-600">{error}</p>}
      </form>
      <div className="flex gap-1 text-sm">
        {(["", "unread", "read"] as const).map((s) => (
          <button key={s} onClick={() => setShow(s)} aria-pressed={show === s} className={`rounded-md px-2.5 py-1 ${show === s ? "bg-zinc-100 font-medium dark:bg-zinc-900" : "text-zinc-500"}`}>
            {s === "" ? "All" : s === "unread" ? "To read" : "Read"}
          </button>
        ))}
      </div>
      {items.length === 0 && <p className="text-sm text-zinc-500">No bookmarks.</p>}
      <ul className="divide-y divide-zinc-100 dark:divide-zinc-900">
        {items.map((b) => (
          <li key={b.id} className="flex items-start gap-3 py-3">
            <input
              type="checkbox"
              checked={!!b.read_at}
              onChange={() => knowledgeApi.saveBookmark(b.id, { read: !b.read_at }).then(load)}
              aria-label={b.read_at ? `Mark ${b.title} unread` : `Mark ${b.title} read`}
              className="mt-1"
            />
            <div className="min-w-0 flex-1">
              <a href={b.url} target="_blank" rel="noreferrer noopener" className={`block truncate text-sm hover:underline ${b.read_at ? "text-zinc-500" : "font-medium"}`}>
                {b.title}
              </a>
              <div className="truncate text-xs text-zinc-500">
                {new URL(b.url).host} · {timeAgo(b.created_at)}
                {b.tags.map((t) => ` #${t}`)}
              </div>
              {b.description && <p className="mt-1 line-clamp-2 text-xs text-zinc-500">{b.description}</p>}
            </div>
            <button onClick={() => knowledgeApi.deleteBookmark(b.id).then(load)} aria-label={`Delete ${b.title}`} className="text-xs text-zinc-400 hover:text-red-600">
              ✕
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
