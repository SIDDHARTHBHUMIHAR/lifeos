// Offline edits (SOP §7.3). Changes made without a connection are queued on this device
// (IndexedDB) and replayed in order when the connection returns. Edits carry the version they
// were based on (If-Match); if the record changed elsewhere meanwhile, the server answers 412
// and the change is set aside as a conflict for the user to resolve, instead of overwriting.

import { API_URL } from "@/lib/api";

export const OUTBOX_EVENT = "lifeos:outbox";

export type QueuedChange = {
  id?: number;
  method: string;
  path: string;
  body: string | null;
  ifMatch: string | null;
  label: string;
  queuedAt: string;
};

export type Conflict = QueuedChange & {
  kind: "conflict" | "rejected";
  message: string;
  current: Record<string, unknown> | null; // the server's version, for conflicts
};

// Changes that can wait for a connection. Others (sign-in, AI, uploads, settings) need one.
const queueable: [string, RegExp][] = [
  ["POST", /^\/tasks$/],
  ["PATCH", /^\/tasks\/[\w-]+$/],
  ["DELETE", /^\/tasks\/[\w-]+$/],
  ["POST", /^\/tasks\/[\w-]+\/complete$/],
  ["POST", /^\/knowledge\/notes$/],
  ["PATCH", /^\/knowledge\/notes\/[\w-]+$/],
  ["PUT", /^\/habits\/[\w-]+\/logs\/[\d-]+$/],
  ["DELETE", /^\/habits\/[\w-]+\/logs\/[\d-]+$/],
  ["POST", /^\/finance\/transactions$/],
  ["PATCH", /^\/finance\/transactions\/[\w-]+$/],
  ["DELETE", /^\/finance\/transactions\/[\w-]+$/],
  ["POST", /^\/events$/],
  ["PATCH", /^\/events\/[\w-]+$/],
  ["DELETE", /^\/events\/[\w-]+$/],
];

export function canQueue(method: string, path: string, body: unknown) {
  if (body != null && typeof body !== "string") return false; // e.g. file uploads
  const p = path.split("?")[0];
  return queueable.some(([m, re]) => m === method && re.test(p));
}

function describe(method: string, path: string, body: string | null): string {
  let title = "";
  try {
    const b = body ? JSON.parse(body) : {};
    title = b.title || b.description || "";
  } catch {
    // not JSON
  }
  const what = path.startsWith("/tasks")
    ? "task"
    : path.startsWith("/knowledge/notes")
      ? "note"
      : path.startsWith("/habits")
        ? "habit check-in"
        : path.startsWith("/finance")
          ? "transaction"
          : "event";
  const verb = path.endsWith("/complete") ? "Complete" : { POST: "Add", PUT: "Mark", PATCH: "Edit", DELETE: "Delete" }[method] ?? method;
  return `${verb} ${what}${title ? ` “${String(title).slice(0, 60)}”` : ""}`;
}

// --- IndexedDB ---

function db(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open("lifeos-offline", 1);
    req.onupgradeneeded = () => {
      req.result.createObjectStore("outbox", { keyPath: "id", autoIncrement: true });
      req.result.createObjectStore("conflicts", { keyPath: "id", autoIncrement: true });
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function tx<T>(store: string, mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const d = await db();
  return new Promise((resolve, reject) => {
    const r = fn(d.transaction(store, mode).objectStore(store));
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error);
  });
}

const all = <T,>(store: string) => tx<T[]>(store, "readonly", (s) => s.getAll() as IDBRequest<T[]>);

function changed() {
  Promise.all([all<QueuedChange>("outbox"), all<Conflict>("conflicts")])
    .then(([q, c]) => window.dispatchEvent(new CustomEvent(OUTBOX_EVENT, { detail: { queued: q.length, conflicts: c.length } })))
    .catch(() => {});
}

export async function enqueue(method: string, path: string, body: string | null, ifMatch: string | null) {
  const item: QueuedChange = { method, path, body, ifMatch, label: describe(method, path, body), queuedAt: new Date().toISOString() };
  await tx("outbox", "readwrite", (s) => s.add(item));
  changed();
}

export const queued = () => all<QueuedChange>("outbox");
export const conflicts = () => all<Conflict>("conflicts");

export async function counts() {
  try {
    const [q, c] = await Promise.all([queued(), conflicts()]);
    return { queued: q.length, conflicts: c.length };
  } catch {
    return { queued: 0, conflicts: 0 };
  }
}

async function send(item: QueuedChange, force = false): Promise<Response> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (item.ifMatch && !force) headers["If-Match"] = `"${item.ifMatch}"`;
  return fetch(`${API_URL}${item.path}`, { method: item.method, credentials: "include", headers, body: item.body ?? undefined });
}

let flushing: Promise<number> | null = null;

// flush replays queued changes in order. It stops at the first network failure (still
// offline) and returns how many were applied.
export function flush(): Promise<number> {
  flushing ??= (async () => {
    let applied = 0;
    try {
      for (const item of (await queued()).sort((a, b) => (a.id ?? 0) - (b.id ?? 0))) {
        let res: Response;
        try {
          res = await send(item);
        } catch {
          break; // still offline
        }
        if (res.ok || res.status === 404) {
          // 404: deleted elsewhere already; nothing left to apply.
          applied++;
        } else if (res.status === 401) {
          break; // signed out: keep the change until the user signs in again
        } else {
          const body = await res.json().catch(() => null);
          const conflict: Conflict = {
            ...item,
            kind: res.status === 412 ? "conflict" : "rejected",
            message: body?.error?.message ?? `the server refused it (${res.status})`,
            current: body?.error?.details?.current ?? null,
          };
          delete conflict.id;
          await tx("conflicts", "readwrite", (s) => s.add(conflict));
        }
        await tx("outbox", "readwrite", (s) => s.delete(item.id!));
      }
    } finally {
      flushing = null;
      changed();
    }
    return applied;
  })();
  return flushing;
}

// resolve settles a conflict: "mine" re-sends the change without the version check (it
// overwrites the other edit), "theirs" drops it.
export async function resolve(c: Conflict, choice: "mine" | "theirs") {
  if (choice === "mine") {
    const res = await send(c, true);
    if (!res.ok && res.status !== 404) {
      const body = await res.json().catch(() => null);
      throw new Error(body?.error?.message ?? `the server refused it (${res.status})`);
    }
  }
  await tx("conflicts", "readwrite", (s) => s.delete(c.id!));
  changed();
}

// clear forgets everything queued on this device (sign-in/sign-out of another account).
export async function clear() {
  try {
    await tx("outbox", "readwrite", (s) => s.clear());
    await tx("conflicts", "readwrite", (s) => s.clear());
  } catch {
    // IndexedDB unavailable (private mode): nothing was stored
  }
  changed();
}
