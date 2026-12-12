"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { Markdown } from "@/components/knowledge/markdown";
import { ApiRequestError } from "@/lib/api";
import {
  type Action,
  type AIStatus,
  type ChatMessage,
  type Conversation,
  type QuickAction,
  type Report,
  assistantApi,
  quickActions,
  toolLabels,
} from "@/lib/assistant";
import { timeAgo } from "@/lib/format";

const quickPrompts = [
  "What's overdue, and what should I do first?",
  "Summarise my coding activity this week",
  "Remind me to review my budget on Sunday at 10am",
];

// Merge by id: a conversation reload can race with an in-flight turn and return the same rows.
function merge(prev: ChatMessage[], next: ChatMessage[]) {
  const seen = new Set(prev.map((m) => m.id));
  return [...prev, ...next.filter((m) => !seen.has(m.id))];
}

export default function AssistantPage() {
  return (
    <Suspense>
      <Assistant />
    </Suspense>
  );
}

function Assistant() {
  const router = useRouter();
  const params = useSearchParams();
  const activeId = params.get("c");
  const ask = params.get("ask") as QuickAction | null;
  const [status, setStatus] = useState<AIStatus | null>(null);
  const [convs, setConvs] = useState<Conversation[]>([]);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [pending, setPending] = useState<Action[]>([]);
  const [input, setInput] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const bottom = useRef<HTMLDivElement>(null);
  const asked = useRef(false);
  const [reports, setReports] = useState<Report[]>([]);
  const [reporting, setReporting] = useState(false);

  const loadList = useCallback(() => {
    assistantApi.conversations().then(setConvs).catch(() => {});
  }, []);
  useEffect(() => {
    assistantApi.status().then(setStatus).catch(() => {});
    assistantApi.reports().then(setReports).catch(() => {});
    loadList();
  }, [loadList]);
  useEffect(() => {
    if (!activeId) return;
    assistantApi
      .get(activeId)
      .then((d) => {
        setMessages(d.messages);
        setPending(d.pending_actions);
      })
      .catch(() => router.replace("/assistant"));
  }, [activeId, router]);
  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages, pending, sending]);

  async function send(text: string) {
    const content = text.trim();
    if (!content || sending) return;
    setError(null);
    setSending(true);
    setInput("");
    let id = activeId;
    try {
      if (!id) {
        id = (await assistantApi.create()).id;
        setMessages([]);
        setPending([]);
        router.replace(`/assistant?c=${id}`);
      }
      // Show the user's message right away.
      setMessages((m) => [...m, { id: "local", role: "user", content, created_at: new Date().toISOString() }]);
      const res = await assistantApi.send(id, content);
      setMessages((m) => merge(m.filter((x) => x.id !== "local"), res.messages));
      setPending((p) => [...p, ...res.pending_actions.filter((a) => !p.some((x) => x.id === a.id))]);
      loadList();
    } catch (e) {
      setMessages((m) => m.filter((x) => x.id !== "local"));
      setInput(content);
      setError(e instanceof ApiRequestError ? e.error.message : "Something went wrong");
    } finally {
      setSending(false);
    }
  }

  async function decide(a: Action, approve: boolean) {
    try {
      const res = await assistantApi.decide(a.id, approve);
      setPending((p) => p.filter((x) => x.id !== a.id));
      if (res.message) setMessages((m) => merge(m, [res.message!]));
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "Could not complete the action");
    }
  }

  // ?ask=plan|spending (from the dashboard) starts that request once, in a new chat.
  useEffect(() => {
    if (!ask || asked.current || !(ask in quickActions)) return;
    asked.current = true;
    const t = setTimeout(() => send(quickActions[ask].prompt), 0);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- run once for the ask param
  }, [ask]);

  async function generateReport() {
    setReporting(true);
    setError(null);
    try {
      const rep = await assistantApi.generateReport();
      setReports((list) => [rep, ...list.filter((x) => x.id !== rep.id)]);
      if (rep.note_id) router.push(`/knowledge?tab=notes&note=${rep.note_id}`);
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "Could not create the report");
    } finally {
      setReporting(false);
    }
  }

  const visible = messages.filter((m) => m.role !== "tool" && (m.content.trim() || m.tool_calls?.length));

  return (
    <div className="grid grid-cols-1 gap-6 lg:grid-cols-[16rem_minmax(0,1fr)]">
      <aside className="order-last flex min-w-0 flex-col gap-2 lg:order-none">
        <button
          onClick={() => {
            router.replace("/assistant");
            setMessages([]);
            setPending([]);
          }}
          className="rounded-lg bg-zinc-900 px-3 py-2 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900"
        >
          New chat
        </button>
        <ul className="flex max-h-60 flex-col overflow-y-auto lg:max-h-[60vh]">
          {convs.map((c) => (
            <li key={c.id} className="group flex items-center">
              <button
                onClick={() => router.replace(`/assistant?c=${c.id}`)}
                className={`min-w-0 flex-1 rounded-lg px-3 py-2 text-left ${c.id === activeId ? "bg-zinc-100 dark:bg-zinc-900" : "hover:bg-zinc-50 dark:hover:bg-zinc-900/60"}`}
              >
                <span className="block truncate text-sm">{c.title}</span>
                <span className="block text-xs text-zinc-500">{timeAgo(c.updated_at)}</span>
              </button>
              <button
                aria-label={`Delete ${c.title}`}
                onClick={() =>
                  assistantApi.remove(c.id).then(() => {
                    if (c.id === activeId) router.replace("/assistant");
                    loadList();
                  })
                }
                className="px-2 text-xs text-zinc-400 opacity-0 hover:text-red-600 focus:opacity-100 group-hover:opacity-100"
              >
                ✕
              </button>
            </li>
          ))}
        </ul>
        <div className="mt-4 border-t border-zinc-200 pt-4 dark:border-zinc-800">
          <div className="flex items-baseline justify-between">
            <h2 className="text-xs font-medium uppercase tracking-wide text-zinc-500">Weekly reports</h2>
          </div>
          <button
            onClick={generateReport}
            disabled={reporting}
            className="mt-2 w-full rounded-lg border border-zinc-300 px-3 py-1.5 text-sm hover:bg-zinc-50 disabled:opacity-50 dark:border-zinc-700 dark:hover:bg-zinc-900"
          >
            {reporting ? "Writing report…" : "Report on this week so far"}
          </button>
          <ul className="mt-2 flex flex-col">
            {reports.slice(0, 8).map((r) => (
              <li key={r.id}>
                {r.note_id ? (
                  <Link href={`/knowledge?tab=notes&note=${r.note_id}`} className="block rounded-lg px-3 py-1.5 text-sm hover:bg-zinc-50 dark:hover:bg-zinc-900/60">
                    Week of {weekLabel(r.period_start, r.period_end)}
                    {!r.complete && <span className="text-xs text-zinc-500"> · so far</span>}
                  </Link>
                ) : (
                  <span className="block px-3 py-1.5 text-sm text-zinc-500">Week of {weekLabel(r.period_start, r.period_end)} (note deleted)</span>
                )}
              </li>
            ))}
          </ul>
          <p className="mt-1 px-1 text-xs text-zinc-500">A report is written every Sunday evening and saved to your notes.</p>
        </div>
        <Link href="/settings/ai" className="mt-2 text-xs text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
          AI settings & activity →
        </Link>
      </aside>

      <section className="flex min-h-[70vh] min-w-0 flex-col">
        {status && !status.configured && (
          <p className="mb-4 rounded-lg bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-300">
            The assistant isn&apos;t connected to an AI provider yet. Add <code>AI_API_KEY</code> to the server&apos;s <code>.env</code> (a free Groq key works) and restart the API.
          </p>
        )}

        <div className="flex flex-1 flex-col gap-4">
          {visible.length === 0 && !sending && (
            <div className="flex flex-1 flex-col items-center justify-center gap-4 py-12 text-center">
              <h1 className="text-2xl font-semibold tracking-tight">How can I help?</h1>
              <p className="max-w-md text-sm text-zinc-500">
                I can read your tasks, calendar, goals, habits, coding stats, finances and notes, and prepare changes for you to approve.
              </p>
              <div className="flex gap-2">
                {(Object.keys(quickActions) as QuickAction[]).map((k) => (
                  <button
                    key={k}
                    onClick={() => send(quickActions[k].prompt)}
                    className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900"
                  >
                    {quickActions[k].label}
                  </button>
                ))}
              </div>
              <div className="flex max-w-xl flex-wrap justify-center gap-2">
                {quickPrompts.map((p) => (
                  <button key={p} onClick={() => send(p)} className="rounded-full border border-zinc-300 px-3 py-1.5 text-sm hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900">
                    {p}
                  </button>
                ))}
              </div>
            </div>
          )}
          {visible.map((m) => (
            <MessageView key={m.id} m={m} />
          ))}
          {pending.map((a) => (
            <div key={a.id} className="rounded-xl border border-amber-300 bg-amber-50 p-4 dark:border-amber-800 dark:bg-amber-950/40">
              <div className="text-xs font-medium uppercase tracking-wide text-amber-800 dark:text-amber-300">Needs your approval</div>
              <div className="mt-1 text-sm">{a.summary}</div>
              <div className="mt-3 flex gap-2">
                <button onClick={() => decide(a, true)} className="rounded-lg bg-zinc-900 px-3 py-1.5 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
                  Approve
                </button>
                <button onClick={() => decide(a, false)} className="rounded-lg border border-zinc-300 px-3 py-1.5 text-sm dark:border-zinc-700">
                  Reject
                </button>
              </div>
            </div>
          ))}
          {sending && <div className="text-sm text-zinc-500">Thinking…</div>}
          <div ref={bottom} />
        </div>

        {error && <p className="mt-3 text-sm text-red-600 dark:text-red-400">{error}</p>}
        <form
          onSubmit={(e) => {
            e.preventDefault();
            send(input);
          }}
          className="sticky bottom-0 mt-4 flex gap-2 bg-[var(--background)] py-2"
        >
          <textarea
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey) {
                e.preventDefault();
                send(input);
              }
            }}
            rows={1}
            placeholder="Ask anything… (Enter to send)"
            disabled={sending || (status !== null && !status.configured)}
            className="min-h-11 flex-1 resize-none rounded-xl border border-zinc-300 bg-transparent px-4 py-2.5 text-sm outline-none focus:border-zinc-900 disabled:opacity-50 dark:border-zinc-700 dark:focus:border-zinc-100"
            aria-label="Message"
          />
          <button disabled={sending || !input.trim()} className="rounded-xl bg-zinc-900 px-4 text-sm font-medium text-white disabled:opacity-40 dark:bg-zinc-100 dark:text-zinc-900">
            Send
          </button>
        </form>
      </section>
    </div>
  );
}

function weekLabel(start: string, end: string) {
  const fmt = (d: string, opts: Intl.DateTimeFormatOptions) => new Date(d + "T00:00:00").toLocaleDateString(undefined, opts);
  return `${fmt(start, { day: "numeric", month: "short" })} – ${fmt(end, { day: "numeric", month: "short" })}`;
}

function MessageView({ m }: { m: ChatMessage }) {
  if (m.role === "user") {
    return (
      <div className="ml-auto max-w-[85%] whitespace-pre-wrap rounded-2xl rounded-br-sm bg-zinc-900 px-4 py-2.5 text-sm text-white dark:bg-zinc-100 dark:text-zinc-900">{m.content}</div>
    );
  }
  return (
    <div className="max-w-[90%]">
      {m.tool_calls && m.tool_calls.length > 0 && (
        <div className="mb-1 flex flex-wrap gap-1.5">
          {m.tool_calls
            .filter((c) => toolLabels[c.function.name])
            .map((c) => (
              <span key={c.id} className="rounded-full border border-zinc-200 px-2 py-0.5 text-xs text-zinc-500 dark:border-zinc-800">
                {toolLabels[c.function.name]}
              </span>
            ))}
        </div>
      )}
      {m.content.trim() && (
        <div className="rounded-2xl rounded-bl-sm border border-zinc-200 px-4 py-2.5 dark:border-zinc-800">
          <Markdown>{m.content}</Markdown>
        </div>
      )}
    </div>
  );
}
