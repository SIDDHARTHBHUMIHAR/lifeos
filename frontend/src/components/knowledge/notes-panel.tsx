"use client";

import { useCallback, useEffect, useState } from "react";
import { DocumentsPanel } from "@/components/knowledge/documents-panel";
import { Markdown } from "@/components/knowledge/markdown";
import { ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { type Note, knowledgeApi } from "@/lib/knowledge";

const input =
  "w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100";

export function NotesPanel({ openId }: { openId?: string | null }) {
  const [notes, setNotes] = useState<Note[]>([]);
  const [filter, setFilter] = useState("");
  const [current, setCurrent] = useState<Note | "new" | null>(null);

  const load = useCallback(() => {
    knowledgeApi.notes(filter ? `q=${encodeURIComponent(filter)}` : "").then(setNotes).catch(() => {});
  }, [filter]);
  useEffect(load, [load]);
  useEffect(() => {
    if (openId) knowledgeApi.notes().then((all) => setCurrent(all.find((n) => n.id === openId) ?? null));
  }, [openId]);

  return (
    <div className="grid gap-6 lg:grid-cols-[18rem_1fr]">
      <aside className="flex flex-col gap-2">
        <div className="flex gap-2">
          <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder="Filter notes" className={input} aria-label="Filter notes" />
          <button onClick={() => setCurrent("new")} className="shrink-0 rounded-lg bg-zinc-900 px-3 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
            New
          </button>
        </div>
        {notes.length === 0 && <p className="text-sm text-zinc-500">No notes yet.</p>}
        <ul className="flex flex-col">
          {notes.map((n) => (
            <li key={n.id}>
              <button
                onClick={() => setCurrent(n)}
                className={`w-full rounded-lg px-3 py-2 text-left ${current !== "new" && current?.id === n.id ? "bg-zinc-100 dark:bg-zinc-900" : "hover:bg-zinc-50 dark:hover:bg-zinc-900/60"}`}
              >
                <span className="block truncate text-sm font-medium">
                  {n.pinned && <span aria-label="Pinned">📌 </span>}
                  {n.title}
                </span>
                <span className="block truncate text-xs text-zinc-500">
                  {timeAgo(n.updated_at)}
                  {n.tags.map((t) => ` #${t}`)}
                </span>
              </button>
            </li>
          ))}
        </ul>
      </aside>
      {current ? (
        <NoteEditor
          key={current === "new" ? "new" : current.id}
          note={current === "new" ? null : current}
          onSaved={(n) => {
            setCurrent(n);
            load();
          }}
          onDeleted={() => {
            setCurrent(null);
            load();
          }}
        />
      ) : (
        <p className="text-sm text-zinc-500">Select a note, or create one. Notes support Markdown: headings, lists, checkboxes, code and tables.</p>
      )}
    </div>
  );
}

function NoteEditor({ note, onSaved, onDeleted }: { note: Note | null; onSaved: (n: Note) => void; onDeleted: () => void }) {
  const [title, setTitle] = useState(note?.title ?? "");
  const [body, setBody] = useState(note?.body ?? "");
  const [tags, setTags] = useState(note?.tags.join(", ") ?? "");
  const [mode, setMode] = useState<"write" | "preview">(note ? "preview" : "write");
  const [status, setStatus] = useState<string | null>(null);
  const dirty = title !== (note?.title ?? "") || body !== (note?.body ?? "") || tags !== (note?.tags.join(", ") ?? "");

  async function save() {
    setStatus("Saving…");
    try {
      const saved = await knowledgeApi.saveNote(note?.id ?? null, { title, body, tags: tags.split(",").map((t) => t.trim()).filter(Boolean) });
      setStatus("Saved");
      onSaved(saved);
    } catch (e) {
      setStatus(e instanceof ApiRequestError ? Object.values((e.error.details as Record<string, string>) ?? {}).join("; ") || e.error.message : "Could not save");
    }
  }

  return (
    <article
      className="flex flex-col gap-3"
      onKeyDown={(e) => {
        if ((e.metaKey || e.ctrlKey) && e.key === "s") {
          e.preventDefault();
          save();
        }
      }}
    >
      <input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Title (optional: the first line is used)" className={`${input} text-base font-semibold`} aria-label="Title" />
      <div className="flex items-center justify-between gap-2">
        <div className="flex rounded-lg border border-zinc-300 p-0.5 text-xs dark:border-zinc-700" role="tablist">
          {(["write", "preview"] as const).map((m) => (
            <button key={m} role="tab" aria-selected={mode === m} onClick={() => setMode(m)} className={`rounded-md px-3 py-1 capitalize ${mode === m ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900" : ""}`}>
              {m}
            </button>
          ))}
        </div>
        <span className="text-xs text-zinc-500">{status ?? (dirty ? "Unsaved changes · Ctrl+S to save" : "")}</span>
      </div>
      {mode === "write" ? (
        <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={18} placeholder="Write in Markdown…" className={`${input} font-mono`} aria-label="Body" />
      ) : (
        <div className="min-h-64 rounded-lg border border-zinc-200 p-4 dark:border-zinc-800">{body ? <Markdown>{body}</Markdown> : <p className="text-sm text-zinc-500">Nothing to preview.</p>}</div>
      )}
      <input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="Tags, comma-separated" className={input} aria-label="Tags" />
      {note && <DocumentsPanel noteId={note.id} compact />}
      <div className="flex flex-wrap items-center gap-3">
        <button onClick={save} className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white hover:bg-zinc-700 dark:bg-zinc-100 dark:text-zinc-900">
          Save
        </button>
        {note && (
          <>
            <button onClick={() => knowledgeApi.saveNote(note.id, { pinned: !note.pinned }).then(onSaved)} className="text-sm text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              {note.pinned ? "Unpin" : "Pin"}
            </button>
            <button onClick={() => confirm(`Delete "${note.title}"?`) && knowledgeApi.deleteNote(note.id).then(onDeleted)} className="ml-auto text-sm text-red-600 hover:underline dark:text-red-400">
              Delete
            </button>
          </>
        )}
      </div>
    </article>
  );
}
