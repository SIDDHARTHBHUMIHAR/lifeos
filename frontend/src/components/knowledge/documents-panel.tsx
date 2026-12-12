"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { timeAgo } from "@/lib/format";
import { type Document, type StorageUsage, documentURL, formatBytes, knowledgeApi, uploadDocument } from "@/lib/knowledge";

const icon = (ct: string) => (ct === "application/pdf" ? "PDF" : ct.startsWith("image/") ? "IMG" : "TXT");

/** Document list with upload. With noteId it shows and uploads attachments of that note. */
export function DocumentsPanel({ noteId, compact }: { noteId?: string; compact?: boolean }) {
  const [docs, setDocs] = useState<Document[]>([]);
  const [usage, setUsage] = useState<StorageUsage | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const load = useCallback(() => {
    knowledgeApi.documents(noteId ? `note_id=${noteId}` : "").then(setDocs).catch(() => {});
    if (!compact) knowledgeApi.usage().then(setUsage).catch(() => {});
  }, [noteId, compact]);
  useEffect(load, [load]);

  async function upload(files: FileList | null) {
    if (!files?.length) return;
    setBusy(true);
    setError(null);
    for (const f of Array.from(files)) {
      try {
        await uploadDocument(f, noteId);
      } catch (e) {
        setError(`${f.name}: ${e instanceof ApiRequestError ? e.error.message : "upload failed"}`);
      }
    }
    setBusy(false);
    if (input.current) input.current.value = "";
    load();
  }

  return (
    <div className="flex flex-col gap-3">
      <label
        onDragOver={(e) => {
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          upload(e.dataTransfer.files);
        }}
        className={`flex cursor-pointer flex-col items-center gap-1 rounded-xl border-2 border-dashed text-center text-sm ${compact ? "p-3" : "p-6"} ${
          dragging ? "border-zinc-900 dark:border-zinc-100" : "border-zinc-300 hover:border-zinc-500 dark:border-zinc-700"
        }`}
      >
        <span className="font-medium">{busy ? "Uploading…" : compact ? "Attach files" : "Drop files here, or click to choose"}</span>
        {!compact && <span className="text-xs text-zinc-500">PDF, PNG, JPEG, WebP or text · up to {usage ? formatBytes(usage.max_file_bytes) : "20 MB"} each</span>}
        <input ref={input} type="file" multiple accept=".pdf,.png,.jpg,.jpeg,.webp,.txt,.md,application/pdf,image/*,text/plain" className="sr-only" onChange={(e) => upload(e.target.files)} />
      </label>
      {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
      {usage && (
        <div className="text-xs text-zinc-500">
          <div className="h-1.5 overflow-hidden rounded-full bg-zinc-100 dark:bg-zinc-800">
            <div className="h-full rounded-full" style={{ width: `${Math.min(100, (usage.used_bytes / usage.quota_bytes) * 100)}%`, background: "var(--viz-series-1)" }} />
          </div>
          <span className="mt-1 block tabular-nums">
            {formatBytes(usage.used_bytes)} of {formatBytes(usage.quota_bytes)} used
          </span>
        </div>
      )}
      {!compact && docs.length === 0 && <p className="text-sm text-zinc-500">No documents yet.</p>}
      <ul className="divide-y divide-zinc-100 dark:divide-zinc-900">
        {docs.map((d) => (
          <li key={d.id} className="flex items-center gap-3 py-2 text-sm">
            <span className="w-9 shrink-0 rounded border border-zinc-300 py-0.5 text-center text-[10px] font-semibold text-zinc-500 dark:border-zinc-700">{icon(d.content_type)}</span>
            <a href={documentURL(d.id)} target="_blank" rel="noreferrer noopener" className="min-w-0 flex-1 truncate hover:underline">
              {d.filename}
            </a>
            <span className="shrink-0 text-xs tabular-nums text-zinc-500">
              {formatBytes(d.size_bytes)} · {timeAgo(d.created_at)}
            </span>
            <a href={documentURL(d.id, true)} className="shrink-0 text-xs text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100" aria-label={`Download ${d.filename}`}>
              ↓
            </a>
            <button
              onClick={() => confirm(`Delete "${d.filename}"?`) && knowledgeApi.deleteDocument(d.id).then(load)}
              aria-label={`Delete ${d.filename}`}
              className="shrink-0 text-xs text-zinc-400 hover:text-red-600"
            >
              ✕
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
