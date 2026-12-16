"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { BookmarksPanel } from "@/components/knowledge/bookmarks-panel";
import { DocumentsPanel } from "@/components/knowledge/documents-panel";
import { LearningPanel } from "@/components/knowledge/learning-panel";
import { NotesPanel } from "@/components/knowledge/notes-panel";
import { VaultMap } from "@/components/knowledge/vault-map";
import { type SearchHit, type SemanticStatus, documentURL, knowledgeApi } from "@/lib/knowledge";

const tabs = [
  { key: "notes", label: "Notes" },
  { key: "bookmarks", label: "Bookmarks" },
  { key: "learning", label: "Learning" },
  { key: "documents", label: "Documents" },
  { key: "map", label: "Map" },
] as const;

type Tab = (typeof tabs)[number]["key"];

// The API escapes snippet text and only adds <mark>; this strips anything else as a second line of defence.
const safeSnippet = (s: string) => s.replace(/<(?!\/?mark>)/g, "&lt;");

export default function KnowledgePage() {
  return (
    <Suspense>
      <Knowledge />
    </Suspense>
  );
}

function Knowledge() {
  const router = useRouter();
  const params = useSearchParams();
  const tab = (tabs.find((t) => t.key === params.get("tab"))?.key ?? "notes") as Tab;
  const [q, setQ] = useState("");
  const [hits, setHits] = useState<SearchHit[] | null>(null);
  const [semantic, setSemantic] = useState<SemanticStatus | null>(null);
  useEffect(() => {
    knowledgeApi.semantic().then(setSemantic).catch(() => {});
  }, []);

  // Debounced global search.
  useEffect(() => {
    if (q.trim().length < 2) return;
    const t = setTimeout(() => knowledgeApi.search(q).then(setHits).catch(() => setHits([])), 250);
    return () => clearTimeout(t);
  }, [q]);
  const showHits = q.trim().length >= 2 ? hits : null;

  function openHit(h: SearchHit) {
    setQ("");
    setHits(null);
    if (h.kind === "bookmark" && h.url) window.open(h.url, "_blank", "noopener");
    else if (h.kind === "document") window.open(documentURL(h.id), "_blank", "noopener");
    else router.push(h.kind === "note" ? `/knowledge?tab=notes&note=${h.id}` : `/knowledge?tab=learning`);
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">Knowledge</h1>
        <div className="relative w-full sm:w-96">
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={semantic?.enabled ? "Search by words or meaning…" : "Search notes, bookmarks and learning…"}
            className="w-full rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none focus:border-zinc-900 dark:border-zinc-700 dark:focus:border-zinc-100"
            aria-label="Search knowledge"
          />
          {showHits && (
            <div className="absolute right-0 z-20 mt-1 max-h-96 w-full overflow-y-auto rounded-xl border border-zinc-200 bg-white shadow-lg dark:border-zinc-800 dark:bg-zinc-950">
              {showHits.length === 0 && <p className="px-4 py-3 text-sm text-zinc-500">No matches.</p>}
              {semantic?.enabled && semantic.indexed < semantic.total && (
                <p className="border-b border-zinc-100 px-4 py-2 text-xs text-zinc-500 dark:border-zinc-900">
                  Indexing for meaning: {semantic.indexed} of {semantic.total} items so far.
                </p>
              )}
              {showHits.map((h) => (
                <button key={h.kind + h.id} onClick={() => openHit(h)} className="block w-full px-4 py-2.5 text-left hover:bg-zinc-50 dark:hover:bg-zinc-900">
                  <span className="text-[10px] uppercase tracking-wide text-zinc-500">
                    {h.kind}
                    {h.match === "meaning" && <span className="ml-2 normal-case tracking-normal">· similar meaning</span>}
                  </span>
                  <span className="block truncate text-sm font-medium">{h.title}</span>
                  {h.snippet && <span className="line-clamp-2 block text-xs text-zinc-500" dangerouslySetInnerHTML={{ __html: safeSnippet(h.snippet) }} />}
                </button>
              ))}
            </div>
          )}
        </div>
      </div>

      <nav className="flex gap-1 border-b border-zinc-200 text-sm dark:border-zinc-800" aria-label="Knowledge">
        {tabs.map((t) => (
          <button
            key={t.key}
            onClick={() => router.replace(`/knowledge?tab=${t.key}`)}
            aria-current={tab === t.key ? "page" : undefined}
            className={`-mb-px border-b-2 px-3 py-2 ${tab === t.key ? "border-zinc-900 font-medium dark:border-zinc-100" : "border-transparent text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100"}`}
          >
            {t.label}
          </button>
        ))}
      </nav>

      {tab === "notes" && <NotesPanel openId={params.get("note")} />}
      {tab === "bookmarks" && <BookmarksPanel />}
      {tab === "learning" && <LearningPanel />}
      {tab === "documents" && <DocumentsPanel />}
      {tab === "map" && <VaultMap />}
    </div>
  );
}
