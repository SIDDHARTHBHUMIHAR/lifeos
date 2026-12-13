import { API_URL, ApiRequestError, api, versioned } from "@/lib/api";

export type Note = { id: string; title: string; body: string; tags: string[]; pinned: boolean; archived_at: string | null; created_at: string; updated_at: string };
export type Bookmark = { id: string; url: string; title: string; description: string | null; tags: string[]; read_at: string | null; created_at: string };
export type ResourceKind = "book" | "course" | "article" | "video" | "podcast" | "other";
export type ResourceStatus = "want" | "in_progress" | "done" | "dropped";
export type Resource = {
  id: string;
  kind: ResourceKind;
  title: string;
  creator: string | null;
  url: string | null;
  status: ResourceStatus;
  progress_current: number;
  progress_total: number | null;
  unit: string | null;
  rating: number | null;
  notes: string | null;
  tags: string[];
  started_on: string | null;
  finished_on: string | null;
};
export type Document = {
  id: string;
  note_id: string | null;
  filename: string;
  content_type: string;
  size_bytes: number;
  created_at: string;
  summary: string | null;
  summarized_at: string | null;
};
export type DocumentSummary = { summary: string; summarized_at: string; truncated: boolean };
export type SemanticStatus = { enabled: boolean; indexed: number; total: number };
export type StorageUsage = { used_bytes: number; quota_bytes: number; max_file_bytes: number };

export const documentURL = (id: string, download = false) => `${API_URL}/knowledge/documents/${id}/content${download ? "?download=1" : ""}`;

/** Multipart upload (the JSON api() helper can't send files). note_id goes first: the API streams the file part. */
export async function uploadDocument(file: File, noteId?: string | null): Promise<Document> {
  const form = new FormData();
  if (noteId) form.append("note_id", noteId);
  form.append("file", file);
  const res = await fetch(`${API_URL}/knowledge/documents`, { method: "POST", body: form, credentials: "include" });
  const body = await res.json().catch(() => null);
  if (!res.ok) throw new ApiRequestError(res.status, body?.error ?? { code: "network_error", message: res.statusText }, body?.request_id);
  return body.data as Document;
}

export function formatBytes(n: number): string {
  const units = ["B", "KB", "MB", "GB"];
  let i = 0;
  while (n >= 1024 && i < units.length - 1) {
    n /= 1024;
    i++;
  }
  return `${n.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

export type SearchHit = { kind: "note" | "bookmark" | "resource" | "document"; id: string; title: string; snippet: string; url: string | null; rank: number; match: "words" | "meaning" | "both" };

const json = (method: string, body: unknown) => ({ method, body: JSON.stringify(body) });

export const knowledgeApi = {
  search: (q: string) => api<SearchHit[]>(`/knowledge/search?q=${encodeURIComponent(q)}`),
  notes: (query = "") => api<Note[]>(`/knowledge/notes?page_size=200&${query}`),
  // version: the note's updated_at when it was loaded; a stale edit is refused (412) not applied.
  saveNote: (id: string | null, body: Partial<Note> & { archived?: boolean }, version?: string) =>
    id ? api<Note>(`/knowledge/notes/${id}`, { ...json("PATCH", body), headers: versioned(version) }) : api<Note>("/knowledge/notes", json("POST", body)),
  deleteNote: (id: string) => api<void>(`/knowledge/notes/${id}`, { method: "DELETE" }),
  bookmarks: (query = "") => api<Bookmark[]>(`/knowledge/bookmarks?page_size=200&${query}`),
  saveBookmark: (id: string | null, body: Partial<Bookmark> & { read?: boolean }) =>
    id ? api<Bookmark>(`/knowledge/bookmarks/${id}`, json("PATCH", body)) : api<Bookmark>("/knowledge/bookmarks", json("POST", body)),
  deleteBookmark: (id: string) => api<void>(`/knowledge/bookmarks/${id}`, { method: "DELETE" }),
  documents: (query = "") => api<Document[]>(`/knowledge/documents?page_size=200&${query}`),
  usage: () => api<StorageUsage>("/knowledge/documents/usage"),
  updateDocument: (id: string, body: { filename?: string; note_id?: string | null }) => api<Document>(`/knowledge/documents/${id}`, json("PATCH", body)),
  summarize: (id: string) => api<DocumentSummary>(`/knowledge/documents/${id}/summary`, { method: "POST" }),
  semantic: () => api<SemanticStatus>("/knowledge/semantic"),
  deleteDocument: (id: string) => api<void>(`/knowledge/documents/${id}`, { method: "DELETE" }),
  resources: (query = "") => api<Resource[]>(`/knowledge/resources?page_size=200&${query}`),
  saveResource: (id: string | null, body: Partial<Resource>) =>
    id ? api<Resource>(`/knowledge/resources/${id}`, json("PATCH", body)) : api<Resource>("/knowledge/resources", json("POST", body)),
  deleteResource: (id: string) => api<void>(`/knowledge/resources/${id}`, { method: "DELETE" }),
};
