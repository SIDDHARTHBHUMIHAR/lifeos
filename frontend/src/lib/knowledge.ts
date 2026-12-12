import { api } from "@/lib/api";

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
export type SearchHit = { kind: "note" | "bookmark" | "resource" | "document"; id: string; title: string; snippet: string; url: string | null; rank: number };

const json = (method: string, body: unknown) => ({ method, body: JSON.stringify(body) });

export const knowledgeApi = {
  search: (q: string) => api<SearchHit[]>(`/knowledge/search?q=${encodeURIComponent(q)}`),
  notes: (query = "") => api<Note[]>(`/knowledge/notes?page_size=200&${query}`),
  saveNote: (id: string | null, body: Partial<Note> & { archived?: boolean }) =>
    id ? api<Note>(`/knowledge/notes/${id}`, json("PATCH", body)) : api<Note>("/knowledge/notes", json("POST", body)),
  deleteNote: (id: string) => api<void>(`/knowledge/notes/${id}`, { method: "DELETE" }),
  bookmarks: (query = "") => api<Bookmark[]>(`/knowledge/bookmarks?page_size=200&${query}`),
  saveBookmark: (id: string | null, body: Partial<Bookmark> & { read?: boolean }) =>
    id ? api<Bookmark>(`/knowledge/bookmarks/${id}`, json("PATCH", body)) : api<Bookmark>("/knowledge/bookmarks", json("POST", body)),
  deleteBookmark: (id: string) => api<void>(`/knowledge/bookmarks/${id}`, { method: "DELETE" }),
  resources: (query = "") => api<Resource[]>(`/knowledge/resources?page_size=200&${query}`),
  saveResource: (id: string | null, body: Partial<Resource>) =>
    id ? api<Resource>(`/knowledge/resources/${id}`, json("PATCH", body)) : api<Resource>("/knowledge/resources", json("POST", body)),
  deleteResource: (id: string) => api<void>(`/knowledge/resources/${id}`, { method: "DELETE" }),
};
