// Thin client for the LifeOS API. Every request sends the session cookie.

import { reportSavedData } from "@/lib/offline";

export const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8000/api/v1";

export type ApiError = {
  code: string;
  message: string;
  details?: unknown;
};

export class ApiRequestError extends Error {
  constructor(
    public status: number,
    public error: ApiError,
    public requestId?: string,
  ) {
    super(error.message);
  }
}

// status 0 with code "offline": the request never reached the server.
export const isOffline = (e: unknown) => e instanceof ApiRequestError && e.status === 0;

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${API_URL}${path}`, {
      ...init,
      credentials: "include",
      headers: { "Content-Type": "application/json", ...init.headers },
    });
  } catch {
    reportSavedData(null); // tell the offline banner
    const method = (init.method ?? "GET").toUpperCase();
    const write = method !== "GET";
    // Changes that can wait are queued on this device and synced later (lib/outbox.ts).
    if (write && typeof window !== "undefined") {
      const { canQueue, enqueue } = await import("@/lib/outbox");
      if (canQueue(method, path, init.body ?? null)) {
        const ifMatch = (init.headers as Record<string, string> | undefined)?.["If-Match"]?.replace(/"/g, "") ?? null;
        try {
          await enqueue(method, path, (init.body as string | null) ?? null, ifMatch);
          throw new ApiRequestError(0, { code: "queued", message: "You're offline: saved on this device. It will sync when you're back online." });
        } catch (e) {
          if (e instanceof ApiRequestError) throw e;
          // IndexedDB unavailable: fall through to the plain offline error
        }
      }
    }
    throw new ApiRequestError(0, {
      code: "offline",
      message: write ? "You're offline, so this can't be saved yet. Try again when you're back online." : "You're offline and this hasn't been saved on this device yet.",
    });
  }
  // The service worker answers from saved data when the network is down (public/sw.js).
  if (res.headers.get("x-lifeos-offline")) reportSavedData(res.headers.get("x-lifeos-saved-at"));

  if (res.status === 204) return undefined as T;

  const body = await res.json().catch(() => null);
  if (!res.ok) {
    throw new ApiRequestError(
      res.status,
      body?.error ?? { code: "network_error", message: res.statusText },
      body?.request_id,
    );
  }
  return body.data as T;
}

// versioned adds If-Match with the version (updated_at) an edit is based on, so the server can
// refuse it if the record changed elsewhere in the meantime (see lib/outbox.ts).
export const versioned = (updatedAt: string | undefined) => (updatedAt ? { "If-Match": `"${updatedAt}"` } : undefined);
