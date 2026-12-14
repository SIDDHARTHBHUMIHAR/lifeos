import { API_URL, ApiRequestError, api } from "@/lib/api";

export type Drop = {
  id: string;
  kind: "file" | "text";
  filename: string | null;
  content_type: string | null;
  size_bytes: number;
  text: string | null;
  device: string;
  expires_at: string | null;
  created_at: string;
};
export type DropList = { items: Drop[]; used_bytes: number; quota_bytes: number; max_file_bytes: number; ttl_days: number };

export const dropURL = (id: string, inline = false) => `${API_URL}/drops/${id}/content${inline ? "?inline=1" : ""}`;

export const dropApi = {
  list: () => api<DropList>("/drops"),
  sendText: (text: string) => api<Drop[]>("/drops", { method: "POST", body: JSON.stringify({ text }) }),
  keep: (id: string, keep: boolean) => api<Drop>(`/drops/${id}/keep`, { method: "PUT", body: JSON.stringify({ keep }) }),
  remove: (id: string) => api<void>(`/drops/${id}`, { method: "DELETE" }),
};

/** Uploads files with progress (fetch can't report upload progress). */
export function uploadFiles(files: File[], onProgress: (ratio: number) => void): Promise<Drop[]> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    for (const f of files) form.append("files", f, f.name);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${API_URL}/drops`);
    xhr.withCredentials = true;
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total);
    xhr.onload = () => {
      let body: { data?: Drop[]; error?: { code: string; message: string } } | null = null;
      try {
        body = JSON.parse(xhr.responseText);
      } catch {
        // not JSON (e.g. the proxy refused it)
      }
      if (xhr.status >= 200 && xhr.status < 300) resolve(body?.data ?? []);
      else if (xhr.status === 413) reject(new ApiRequestError(413, { code: "too_large", message: body?.error?.message ?? "the file is too large" }));
      else reject(new ApiRequestError(xhr.status, body?.error ?? { code: "upload_failed", message: `upload failed (${xhr.status})` }));
    };
    xhr.onerror = () => reject(new ApiRequestError(0, { code: "network_error", message: "couldn't reach LifeOS: check your connection" }));
    xhr.send(form);
  });
}

export const isLink = (t: string) => /^https?:\/\/\S+$/i.test(t.trim());
