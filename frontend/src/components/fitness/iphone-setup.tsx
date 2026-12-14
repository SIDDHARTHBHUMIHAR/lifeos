"use client";

import { useCallback, useEffect, useState } from "react";
import { ApiRequestError } from "@/lib/api";
import { type Token, fitnessApi, importURL } from "@/lib/fitness";
import { timeAgo } from "@/lib/format";

function Copy({ text, label }: { text: string; label: string }) {
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      onClick={() => navigator.clipboard?.writeText(text).then(() => {
        setDone(true);
        setTimeout(() => setDone(false), 1500);
      })}
      className="shrink-0 rounded-md border border-zinc-300 px-2 py-1 text-xs hover:bg-zinc-50 dark:border-zinc-700 dark:hover:bg-zinc-900"
      aria-label={`Copy ${label}`}
    >
      {done ? "Copied ✓" : "Copy"}
    </button>
  );
}

export function Value({ text, label }: { text: string; label: string }) {
  return (
    <div className="flex items-center gap-2 rounded-lg bg-zinc-100 px-3 py-2 dark:bg-zinc-900">
      <code className="min-w-0 flex-1 break-all font-mono text-xs">{text}</code>
      <Copy text={text} label={label} />
    </div>
  );
}

export const Step = ({ n, title, children }: { n: number; title: string; children: React.ReactNode }) => (
  <li className="flex gap-3">
    <span className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-zinc-100 text-xs font-semibold dark:bg-zinc-900">{n}</span>
    <div className="min-w-0 flex-1 text-sm">
      <p className="font-medium">{title}</p>
      <div className="mt-1 space-y-1.5 text-zinc-500">{children}</div>
    </div>
  </li>
);

export const B = ({ children }: { children: React.ReactNode }) => <span className="font-medium text-zinc-200">{children}</span>;

/** Connect-your-iPhone guide: a token for the Shortcut, the address, and the exact steps. */
export function IphoneSetup({ lastImport }: { lastImport: string | null }) {
  const [tokens, setTokens] = useState<Token[]>([]);
  const [secret, setSecret] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    fitnessApi.tokens().then((t) => setTokens(t.filter((x) => x.scopes.includes("health:write")))).catch(() => {});
  }, []);
  useEffect(load, [load]);

  async function create() {
    setError(null);
    try {
      const r = await fitnessApi.createToken("iPhone Shortcut");
      setSecret(r.secret);
      load();
    } catch (e) {
      setError(e instanceof ApiRequestError ? e.error.message : "couldn't create a token");
    }
  }

  const url = importURL();
  return (
    <section className="rounded-xl border border-zinc-200 p-5 dark:border-zinc-800" aria-labelledby="setup-title">
      <h2 id="setup-title" className="text-lg font-semibold">
        Connect your iPhone
      </h2>
      <p className="mt-1 text-sm text-zinc-500">
        Apple Health can&apos;t be read by websites, so a Shortcut on your iPhone sends the day&apos;s totals here. It&apos;s free and takes about 10 minutes once.{" "}
        {lastImport ? <span className="text-emerald-400">Last data received {timeAgo(lastImport)}.</span> : <span>No data received yet.</span>}
      </p>

      <ol className="mt-5 flex flex-col gap-5">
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
                  <button
                    onClick={() => confirm("Delete this token? A Shortcut using it stops working.") && fitnessApi.deleteToken(t.id).then(load)}
                    className="ml-auto text-zinc-500 hover:text-red-400"
                  >
                    Delete
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Step>

        <Step n={2} title="Make the Shortcut">
          <p>
            On your iPhone open <B>Shortcuts</B>, tap <B>+</B>, and name it <B>LifeOS Health</B>. Then add these actions, once per number you want:
          </p>
          <ol className="list-decimal space-y-1 pl-5">
            <li>
              <B>Find Health Samples</B>: Type <B>Steps</B>, Start Date <B>is today</B>.
            </li>
            <li>
              <B>Calculate Statistics</B>: <B>Sum</B> of the Health Samples.
            </li>
            <li>
              <B>Set Variable</B>: name it <B>steps</B>.
            </li>
          </ol>
          <p>
            Repeat for <B>Walking + Running Distance</B> (variable <B>distance_km</B>), <B>Active Energy</B> (<B>active_kcal</B>) and <B>Exercise Minutes</B> (
            <B>exercise_min</B>). Optional, the same way: <B>Flights Climbed</B> (<B>flights</B>, Sum), <B>Resting Heart Rate</B> (<B>resting_hr</B>, Average),{" "}
            <B>Weight</B> (<B>weight_kg</B>, Average).
          </p>
        </Step>

        <Step n={3} title="Send it to LifeOS">
          <p>
            Add <B>Get Contents of URL</B> with this address:
          </p>
          <Value text={url} label="address" />
          <p>
            Tap <B>Show More</B>: Method <B>POST</B>; add a Header <B>Authorization</B> with the value <B>Bearer</B>, a space, then your token; Request Body{" "}
            <B>JSON</B> with a field <B>date</B> (Text) = <B>today</B>, and one <B>Number</B> field per variable, named exactly like it (<B>steps</B>,{" "}
            <B>distance_km</B>, …) with the variable as its value.
          </p>
          <p>Units don&apos;t matter: miles, pounds and kJ are converted.</p>
        </Step>

        <Step n={4} title="Test it">
          <p>
            Add <B>Show Result</B> after it and tap ▶. You should see <B>&quot;saved&quot;</B> with your numbers, and this page updates. Anything under{" "}
            <B>&quot;problems&quot;</B> or <B>&quot;ignored&quot;</B> tells you which field to fix. Remove Show Result once it works.
          </p>
          <p>Tailscale must be connected on the iPhone, like when you open LifeOS.</p>
        </Step>

        <Step n={5} title="Run it automatically">
          <p>
            In Shortcuts open <B>Automation</B> → <B>+</B> → <B>Time of Day</B>. Pick a time (for example 21:00), <B>Daily</B>, and <B>Run Immediately</B>, then
            choose <B>LifeOS Health</B>. Add a few times (13:00, 18:00, 23:30) for fresher numbers: each run updates the same day.
          </p>
          <p>
            To also catch the last steps of the day, duplicate the Shortcut with Start Date <B>is yesterday</B> and date <B>yesterday</B>, and run it each
            morning.
          </p>
        </Step>
      </ol>
    </section>
  );
}
