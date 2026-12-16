"use client";

// Command palette (Ctrl/⌘ K): jump to any zone or flip a switch without the mouse. "g" then a
// letter jumps straight to a zone; "?" lists the shortcuts.

import { usePathname, useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { THEMES, useExperience } from "@/lib/experience";
import { type ZoneKey, zones } from "@/lib/zones";

// "g" + letter.
export const JUMPS: Record<string, ZoneKey> = {
  h: "dashboard",
  t: "tasks",
  c: "calendar",
  a: "assistant",
  p: "projects",
  o: "goals",
  i: "insights",
  b: "habits",
  f: "fitness",
  m: "finance",
  k: "knowledge",
  d: "developer",
  x: "character",
  r: "drop",
  y: "play",
  s: "settings",
};

type Item = { id: string; title: string; hint: string; group: string; rgb?: string; icon?: string; run: () => void };

const typingIn = (t: EventTarget | null) => {
  const el = t as HTMLElement | null;
  return !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
};

export function CommandPalette() {
  const router = useRouter();
  const pathname = usePathname();
  const xp = useExperience();
  const [open, setOpen] = useState(false);
  const [help, setHelp] = useState(false);
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const { discover, sfx } = xp;

  const go = (href: string) => {
    setOpen(false);
    sfx("nav");
    router.push(href);
  };

  const items = useMemo<Item[]>(() => {
    const zoneItems: Item[] = (Object.keys(zones) as ZoneKey[]).map((k) => {
      const z = zones[k];
      const key = Object.entries(JUMPS).find(([, v]) => v === k)?.[0];
      return { id: k, title: z.label, hint: `${z.codename}${key ? ` · g ${key}` : ""}`, group: "Zones", rgb: z.rgb, icon: z.icon, run: () => go(z.href) };
    });
    const actions: Item[] = [
      { id: "game", title: xp.game ? "Leave Game Mode" : "Enter Game Mode", hint: "Or pull the cord", group: "Switches", run: () => (setOpen(false), xp.setGame(!xp.game)) },
      { id: "sound", title: xp.sound ? "Turn sounds off" : "Turn sounds on", hint: "Interface sounds", group: "Switches", run: () => xp.setSound(!xp.sound) },
      ...THEMES.filter((t) => !t.unlock || xp.found.has(t.unlock)).map((t) => ({
        id: `theme-${t.key}`,
        title: `Theme: ${t.label}`,
        hint: xp.theme === t.key ? "Current" : "Switch theme",
        group: "Switches",
        run: () => xp.setTheme(t.key),
      })),
      { id: "help", title: "Keyboard shortcuts", hint: "?", group: "Switches", run: () => (setOpen(false), setHelp(true)) },
    ];
    return [...zoneItems, ...actions];
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `go` only closes over stable values
  }, [xp.game, xp.sound, xp.theme, xp.found, xp.setGame, xp.setSound, xp.setTheme]);

  const shown = useMemo(() => {
    const s = q.trim().toLowerCase();
    if (!s) return items;
    return items.filter((i) => `${i.title} ${i.hint} ${i.group}`.toLowerCase().includes(s));
  }, [items, q]);

  // Global keys.
  useEffect(() => {
    let g = 0;
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setOpen((o) => !o);
        setQ("");
        setSel(0);
        discover("palette");
        sfx("click");
        return;
      }
      if (typingIn(e.target) || e.metaKey || e.ctrlKey || e.altKey) return;
      if (e.key === "?") {
        setHelp((h) => !h);
        return;
      }
      if (e.key === "Escape") {
        setHelp(false);
        return;
      }
      if (e.key === "g") {
        g = Date.now();
        return;
      }
      if (Date.now() - g < 1200 && JUMPS[e.key]) {
        g = 0;
        const z = zones[JUMPS[e.key]];
        sfx("nav");
        router.push(z.href);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router, discover, sfx]);

  useEffect(() => {
    if (open) setTimeout(() => input.current?.focus(), 0);
  }, [open]);

  // Close on navigation.
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the route changed underneath
    setOpen(false);
  }, [pathname]);

  const pick = (i: Item | undefined) => i?.run();

  return (
    <>
      {open && (
        <div className="fixed inset-0 z-[95] flex items-start justify-center px-4 pt-[12vh]" role="dialog" aria-modal="true" aria-label="Command palette">
          <button className="absolute inset-0 animate-fade bg-black/70 backdrop-blur-sm" aria-label="Close" onClick={() => setOpen(false)} />
          <div className="toast-in relative w-full max-w-lg overflow-hidden border border-[rgb(var(--accent-rgb)/0.35)] bg-[#0f0607]/95 shadow-[0_30px_80px_-20px_rgb(var(--accent-rgb)/0.55)]">
            <div className="flex items-center gap-3 border-b border-white/[0.06] px-4">
              <span className="hud-label text-[rgb(var(--accent-hi-rgb))]">⌘K</span>
              <input
                ref={input}
                value={q}
                onChange={(e) => {
                  setQ(e.target.value);
                  setSel(0);
                }}
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown") {
                    e.preventDefault();
                    setSel((s) => Math.min(shown.length - 1, s + 1));
                  } else if (e.key === "ArrowUp") {
                    e.preventDefault();
                    setSel((s) => Math.max(0, s - 1));
                  } else if (e.key === "Enter") {
                    e.preventDefault();
                    pick(shown[sel]);
                  } else if (e.key === "Escape") setOpen(false);
                }}
                placeholder="Where to? Type a zone or a command…"
                className="h-14 flex-1 bg-transparent text-sm text-zinc-100 placeholder:text-zinc-600"
                style={{ outline: "none", boxShadow: "none", border: 0 }}
                role="combobox"
                aria-expanded
                aria-controls="palette-list"
                aria-activedescendant={shown[sel] ? `pal-${shown[sel].id}` : undefined}
              />
            </div>
            <ul id="palette-list" role="listbox" className="max-h-[50vh] overflow-y-auto p-2">
              {shown.length === 0 && <li className="px-3 py-6 text-center text-sm text-zinc-500">Nothing matches “{q}”.</li>}
              {shown.map((i, n) => (
                <li
                  key={i.id}
                  id={`pal-${i.id}`}
                  role="option"
                  aria-selected={n === sel}
                  onMouseEnter={() => setSel(n)}
                  onClick={() => pick(i)}
                  className={`flex cursor-pointer items-center gap-3 px-3 py-2.5 text-sm ${n === sel ? "bg-[rgb(var(--accent-rgb)/0.14)] text-white" : "text-zinc-300"}`}
                >
                  <span className="grid h-7 w-7 shrink-0 place-items-center" style={{ color: i.rgb ? `rgb(${i.rgb})` : "rgb(var(--accent-hi-rgb))" }}>
                    {i.icon ? (
                      <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                        <path d={i.icon} />
                      </svg>
                    ) : (
                      "◆"
                    )}
                  </span>
                  <span className="flex-1">{i.title}</span>
                  <span className="hud-label text-zinc-500">{i.hint}</span>
                </li>
              ))}
            </ul>
          </div>
        </div>
      )}

      {help && (
        <div className="fixed inset-0 z-[95] grid place-items-center px-4" role="dialog" aria-modal="true" aria-label="Keyboard shortcuts">
          <button className="absolute inset-0 animate-fade bg-black/70 backdrop-blur-sm" aria-label="Close" onClick={() => setHelp(false)} />
          <div className="toast-in relative w-full max-w-md border border-[rgb(var(--accent-rgb)/0.35)] bg-[#0f0607]/95 p-5">
            <p className="hud-label text-[rgb(var(--accent-hi-rgb))]">Field manual</p>
            <h2 className="font-display mt-1 text-xl font-semibold">Keyboard shortcuts</h2>
            <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
              <dt className="hud-label pt-1 text-zinc-300">Ctrl/⌘ K</dt>
              <dd className="text-zinc-400">Command palette</dd>
              <dt className="hud-label pt-1 text-zinc-300">?</dt>
              <dd className="text-zinc-400">This list</dd>
              <dt className="hud-label pt-1 text-zinc-300">z</dt>
              <dd className="text-zinc-400">Zone wheel</dd>
              {Object.entries(JUMPS).map(([k, z]) => (
                <div key={k} className="contents">
                  <dt className="hud-label pt-1 text-zinc-300">g {k}</dt>
                  <dd className="text-zinc-400">
                    {zones[z].label} <span className="text-zinc-600">· {zones[z].codename}</span>
                  </dd>
                </div>
              ))}
            </dl>
            <p className="mt-4 text-xs text-zinc-500">There are a few more secrets. They&apos;re not on this list.</p>
          </div>
        </div>
      )}
    </>
  );
}
