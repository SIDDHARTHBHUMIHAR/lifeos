"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { B, Step, Value } from "@/components/fitness/iphone-setup";
import { API_URL, ApiRequestError, api } from "@/lib/api";
import { type Drop, type DropList, dropApi, dropURL, isLink, uploadFiles } from "@/lib/drops";
import { type Token, fitnessApi } from "@/lib/fitness";
import { formatBytes } from "@/lib/knowledge";
import { timeAgo } from "@/lib/format";

const sharedMessage: Record<string, { text: string; ok: boolean }> = {
  sent: { text: "Shared to Drop ✓", ok: true },
  empty: { text: "There was nothing to share.", ok: false },
  signin: { text: "Sign in to LifeOS on this phone first, then share again.", ok: false },
  failed: { text: "Sharing failed (too large, or Drop is full).", ok: false },
  offline: { text: "Couldn't reach LifeOS: is Tailscale connected?", ok: false },
};

export default function DropPage() {
  return (
    <Suspense>
      <DropInbox />
    </Suspense>
  );
}

function icon(d: Drop) {
  const ct = d.content_type ?? "";
  if (d.kind === "text") return isLink(d.text ?? "") ? "🔗" : "📝";
  if (ct.startsWith("image/")) return "🖼️";
  if (ct.startsWith("video/")) return "🎬";
  if (ct.startsWith("audio/")) return "🎵";
  if (ct === "application/pdf") return "📄";
  if (/zip|tar|compressed|rar|7z/.test(ct)) return "🗜️";
  return "📦";
}

function DropInbox() {
  const params = useSearchParams();
  const [data, setData] = useState<DropList | null>(null);
  const [text, setText] = useState("");
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const [fresh, setFresh] = useState<Set<string>>(new Set());
  const [setup, setSetup] = useState(false);
  const [now, setNow] = useState(0); // when the list was loaded, for "days left"
  const known = useRef<Set<string> | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const shared = sharedMessage[params.get("shared") ?? ""];

  const load = useCallback(() => {
    dropApi
      .list()
      .then((d) => {
        // Highlight drops that arrived since the last refresh (e.g. from the phone).
        if (known.current) {
          const added = d.items.filter((x) => !known.current!.has(x.id)).map((x) => x.id);
          if (added.length) setFresh((f) => new Set([...f, ...added]));
        }
        known.current = new Set(d.items.map((x) => x.id));
        setNow(Date.now());
        setData(d);
      })
      .catch(() => {});
  }, []);

  // Live: refresh every 4 s while the page is visible, and when it becomes visible again.
  useEffect(() => {
    load();
    const t = setInterval(() => document.visibilityState === "visible" && load(), 4000);
    const onVisible = () => document.visibilityState === "visible" && load();
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [load]);

  async function sendFiles(files: File[]) {
    if (!files.length || !data) return;
    const tooBig = files.find((f) => f.size > data.max_file_bytes);
    if (tooBig) {
      setError(`${tooBig.name} is larger than ${formatBytes(data.max_file_bytes)}.`);
      return;
    }
    setError(null);
    setProgress(0);
    try {
      await uploadFiles(files, setProgress);
      load();
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "upload failed");
    } finally {
      setProgress(null);
      if (input.current) input.current.value = "";
    }
  }

  async function sendText() {
    if (!text.trim()) return;
    setError(null);
    try {
      await dropApi.sendText(text);
      setText("");
      load();
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "couldn't send");
    }
  }

  // Paste anywhere on the page: files (screenshots) are uploaded, text goes in the box.
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const files = Array.from(e.clipboardData?.files ?? []);
      if (files.length) {
        e.preventDefault();
        sendFiles(files);
      }
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  });

  const used = data ? Math.min(100, (data.used_bytes / data.quota_bytes) * 100) : 0;
  return (
    <div
      className="flex flex-col gap-6"
      onDragOver={(e) => {
        e.preventDefault();
        setDragging(true);
      }}
      onDragLeave={(e) => e.currentTarget === e.target && setDragging(false)}
      onDrop={(e) => {
        e.preventDefault();
        setDragging(false);
        sendFiles(Array.from(e.dataTransfer.files));
      }}
    >
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Drop</h1>
          <p className="mt-1 text-sm text-zinc-500">
            Send files, text and links between your phone and laptop. They stay {data?.ttl_days ?? 7} days unless you keep them.
          </p>
        </div>
        <button onClick={() => setSetup((s) => !s)} aria-expanded={setup} className="rounded-lg border border-zinc-300 px-3 py-1.5 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
          Phone setup
        </button>
      </div>

      {shared && (
        <p role="status" className={`rounded-lg px-4 py-3 text-sm ${shared.ok ? "bg-emerald-500/10 text-emerald-300" : "bg-red-500/10 text-red-300"}`}>
          {shared.text}
        </p>
      )}

      <section className="grid gap-4 lg:grid-cols-[1.2fr_1fr]">
        <label
          className={`relative flex min-h-44 cursor-pointer flex-col items-center justify-center gap-2 overflow-hidden rounded-2xl border-2 border-dashed p-6 text-center transition-colors ${
            dragging ? "border-[rgb(var(--accent-hi-rgb))] bg-[rgb(var(--accent-rgb)/0.1)]" : "border-zinc-700 hover:border-zinc-500"
          }`}
        >
          <svg
            viewBox="0 0 24 24"
            className={`h-10 w-10 text-[rgb(var(--accent-hi-rgb))] transition-transform duration-300 ${dragging ? "-translate-y-1 scale-110" : ""}`}
            fill="none"
            stroke="currentColor"
            strokeWidth={1.6}
            strokeLinecap="round"
            strokeLinejoin="round"
            aria-hidden
          >
            <path d="M12 16V4M7 9l5-5 5 5M4 15v3.5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5V15" />
          </svg>
          <span className="font-medium">{progress !== null ? `Sending… ${Math.round(progress * 100)}%` : dragging ? "Drop to send" : "Drop files here, or tap to choose"}</span>
          <span className="text-xs text-zinc-500">
            Any file up to {data ? formatBytes(data.max_file_bytes) : "…"} · or paste a screenshot (Ctrl+V)
          </span>
          {progress !== null && (
            <span className="absolute inset-x-0 bottom-0 h-1 bg-zinc-800">
              <span className="block h-full bg-gradient-to-r from-[rgb(var(--accent-deep-rgb))] to-[rgb(var(--accent-hi-rgb))] transition-[width]" style={{ width: `${progress * 100}%` }} />
            </span>
          )}
          <input ref={input} type="file" multiple className="sr-only" onChange={(e) => sendFiles(Array.from(e.target.files ?? []))} disabled={progress !== null} />
        </label>
        <div className="flex flex-col gap-2 rounded-2xl border border-zinc-200 p-4 dark:border-zinc-800">
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) sendText();
            }}
            rows={4}
            placeholder="Text or a link to send…"
            className="flex-1 resize-none rounded-lg border border-zinc-300 bg-transparent px-3 py-2 text-sm outline-none dark:border-zinc-700"
            aria-label="Text to send"
          />
          <button onClick={sendText} disabled={!text.trim()} className="self-end rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white disabled:opacity-40 dark:bg-zinc-100 dark:text-zinc-900">
            Send text
          </button>
        </div>
      </section>
      {error && <p className="text-sm text-red-400">{error}</p>}

      {data && (
        <div className="text-xs text-zinc-500">
          <div className="h-1.5 overflow-hidden rounded-full bg-zinc-800">
            <div className="h-full rounded-full bg-gradient-to-r from-[rgb(var(--accent-deep-rgb))] to-[rgb(var(--accent-hi-rgb))]" style={{ width: `${used}%` }} />
          </div>
          <span className="mt-1 block tabular-nums">
            {formatBytes(data.used_bytes)} of {formatBytes(data.quota_bytes)} used
          </span>
        </div>
      )}

      <section aria-label="Drops" className="flex flex-col gap-2">
        {data?.items.length === 0 && <p className="py-10 text-center text-sm text-zinc-500">Nothing here yet. Send something from your phone or drop a file above.</p>}
        {data?.items.map((d) => (
          <DropRow key={d.id} drop={d} now={now} fresh={fresh.has(d.id)} onChanged={load} />
        ))}
      </section>

      {setup && <PhoneSetup />}
    </div>
  );
}

function DropRow({ drop: d, now, fresh, onChanged }: { drop: Drop; now: number; fresh: boolean; onChanged: () => void }) {
  const [copied, setCopied] = useState(false);
  const image = d.kind === "file" && d.content_type?.startsWith("image/") && d.content_type !== "image/svg+xml";
  const daysLeft = d.expires_at ? Math.max(0, Math.ceil((new Date(d.expires_at).getTime() - now) / 86_400_000)) : null;
  const btn = "rounded-md px-2 py-1 text-xs text-zinc-400 hover:bg-white/5 hover:text-zinc-100";
  return (
    <article className={`flex items-center gap-3 rounded-xl border border-zinc-200 p-3 dark:border-zinc-800 ${fresh ? "animate-rise ring-1 ring-[rgb(var(--accent-hi-rgb)/0.5)]" : ""}`}>
      {image ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={dropURL(d.id, true)} alt="" loading="lazy" className="h-12 w-12 shrink-0 rounded-lg object-cover" />
      ) : (
        <span className="grid h-12 w-12 shrink-0 place-items-center rounded-lg bg-white/[0.04] text-2xl" aria-hidden>
          {icon(d)}
        </span>
      )}
      <div className="min-w-0 flex-1">
        {d.kind === "file" ? (
          <a href={dropURL(d.id)} className="block truncate text-sm font-medium hover:underline">
            {d.filename}
          </a>
        ) : isLink(d.text ?? "") ? (
          <a href={d.text!.trim()} target="_blank" rel="noopener noreferrer" className="block truncate text-sm font-medium text-[rgb(var(--accent-hi-rgb))] hover:underline">
            {d.text}
          </a>
        ) : (
          <p className="line-clamp-3 whitespace-pre-wrap break-words text-sm">{d.text}</p>
        )}
        <p className="mt-0.5 text-xs text-zinc-500">
          {d.kind === "file" && `${formatBytes(d.size_bytes)} · `}
          {d.device} · {timeAgo(d.created_at)} · {daysLeft === null ? <span className="text-emerald-400">kept</span> : `${daysLeft}d left`}
        </p>
      </div>
      <div className="flex shrink-0 flex-wrap justify-end gap-1">
        {d.kind === "file" ? (
          <a href={dropURL(d.id)} className={btn}>
            Download
          </a>
        ) : (
          <button
            className={btn}
            onClick={() =>
              navigator.clipboard?.writeText(d.text ?? "").then(() => {
                setCopied(true);
                setTimeout(() => setCopied(false), 1500);
              })
            }
          >
            {copied ? "Copied ✓" : "Copy"}
          </button>
        )}
        <button className={btn} onClick={() => dropApi.keep(d.id, d.expires_at !== null).then(onChanged)}>
          {d.expires_at ? "Keep" : "Unkeep"}
        </button>
        <button className={`${btn} hover:text-red-400`} onClick={() => dropApi.remove(d.id).then(onChanged)} aria-label="Delete">
          ✕
        </button>
      </div>
    </article>
  );
}

function PhoneSetup() {
  const [secret, setSecret] = useState<string | null>(null);
  const [tokens, setTokens] = useState<Token[]>([]);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    fitnessApi.tokens().then((t) => setTokens(t.filter((x) => x.scopes.includes("drop:write")))).catch(() => {});
  }, []);
  useEffect(load, [load]);
  async function create() {
    try {
      const r = await api<{ secret: string }>("/tokens", { method: "POST", body: JSON.stringify({ name: "iPhone", scopes: ["drop:write"] }) });
      setSecret(r.secret);
      load();
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "couldn't create a token");
    }
  }
  const url = new URL(`${API_URL}/drops`, window.location.origin).toString();
  return (
    <section className="rounded-xl border border-zinc-200 p-5 dark:border-zinc-800" aria-labelledby="drop-setup">
      <h2 id="drop-setup" className="text-lg font-semibold">
        Send from your phones
      </h2>

      <h3 className="mt-5 text-sm font-semibold">Android</h3>
      <p className="mt-1 text-sm text-zinc-500">
        Install LifeOS from Chrome (menu → <B>Install app</B>; already done if you use it from the home screen). Then, in any app, tap <B>Share</B> →{" "}
        <B>LifeOS</B>. Files, photos, text and links land here. If LifeOS isn&apos;t in the Share menu yet, reopen the app once so it picks up the update.
      </p>

      <h3 className="mt-6 text-sm font-semibold">iPhone</h3>
      <p className="mt-1 text-sm text-zinc-500">iPhones don&apos;t let web apps join the Share menu, so a free Shortcut does it (once, about 5 minutes).</p>
      <ol className="mt-4 flex flex-col gap-5">
        <Step n={1} title="Create a token for the Shortcut">
          {secret ? (
            <>
              <p>Copy it now: it&apos;s shown only once.</p>
              <Value text={secret} label="token" />
            </>
          ) : (
            <button onClick={create} className="rounded-lg bg-zinc-900 px-3 py-1.5 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
              Create token
            </button>
          )}
          {error && <p className="text-red-400">{error}</p>}
          {tokens.length > 0 && (
            <ul className="mt-2 flex flex-col gap-1 text-xs">
              {tokens.map((t) => (
                <li key={t.id} className="flex items-center gap-2">
                  <code className="font-mono">{t.prefix}…</code>
                  <span>{t.last_used_at ? `used ${timeAgo(t.last_used_at)}` : "never used"}</span>
                  <button onClick={() => confirm("Delete this token? The Shortcut stops working.") && fitnessApi.deleteToken(t.id).then(load)} className="ml-auto text-zinc-500 hover:text-red-400">
                    Delete
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Step>
        <Step n={2} title="Make the Shortcut">
          <p>
            Open <B>Shortcuts</B> → <B>+</B>, name it <B>Send to LifeOS</B>. Tap the <B>ⓘ</B> (details) and turn on <B>Show in Share Sheet</B>; for types allow{" "}
            <B>Images</B>, <B>Media</B>, <B>Files</B>, <B>Text</B> and <B>URLs</B>.
          </p>
        </Step>
        <Step n={3} title="Add one action: Get Contents of URL">
          <p>Address:</p>
          <Value text={url} label="address" />
          <p>
            <B>Show More</B>: Method <B>POST</B>; Header <B>Authorization</B> = <B>Bearer</B>, a space, then your token; Request Body <B>Form</B> with a field of type{" "}
            <B>File</B> named <B>file</B> whose value is <B>Shortcut Input</B>.
          </p>
          <p>
            Optional: add <B>Show Notification</B> &quot;Sent to LifeOS&quot; after it.
          </p>
        </Step>
        <Step n={4} title="Use it">
          <p>
            In Photos, Files, Safari or any app: <B>Share</B> → <B>Send to LifeOS</B>. It appears here within seconds, and your other devices get a notification.
            Tailscale must be connected on the iPhone.
          </p>
        </Step>
      </ol>
    </section>
  );
}
