"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { DISCOVERIES, type DiscoveryKey, THEMES, useExperience } from "@/lib/experience";
import { type Progress, type Skill, levelRatio, progressApi } from "@/lib/progress";
import { zoneList } from "@/lib/zones";

const NEXT_TITLES = [
  [3, "Scout"],
  [6, "Operative"],
  [10, "Specialist"],
  [15, "Commander"],
  [22, "Vanguard"],
  [30, "Legend"],
] as const;

const tintOf = (zone: string) => zoneList.find((z) => z.href === zone)?.rgb ?? "220 31 58";

export default function CharacterPage() {
  const [p, setP] = useState<Progress | null>(null);
  const [error, setError] = useState(false);
  const xp = useExperience();

  useEffect(() => {
    progressApi
      .get()
      .then(setP)
      .catch(() => setError(true));
  }, []);

  const next = p ? NEXT_TITLES.find(([l]) => l > p.level.level) : undefined;
  const unlocked = p?.achievements.filter((a) => a.unlocked).length ?? 0;

  return (
    <div className="flex flex-col gap-8">
      {/* Identity */}
      <section className="grid gap-6 md:grid-cols-[auto_1fr] md:items-center">
        <div className="relative mx-auto grid h-36 w-32 place-items-center md:mx-0">
          <svg viewBox="0 0 56 64" className="absolute inset-0 h-full w-full drop-shadow-[0_0_30px_rgb(var(--accent-rgb)/0.55)]" aria-hidden>
            <path d="M28 2 54 17v30L28 62 2 47V17Z" fill="rgb(var(--accent-deep-rgb) / 0.5)" stroke="rgb(var(--accent-hi-rgb))" strokeWidth="1" />
            <path d="M28 8 49 20v24L28 56 7 44V20Z" fill="none" stroke="rgb(var(--accent-hi-rgb) / 0.3)" strokeWidth="0.6" strokeDasharray="2 2" />
          </svg>
          <div className="relative text-center">
            <p className="hud-label text-zinc-400">Level</p>
            <p className="font-display text-5xl font-bold leading-none text-white">{p?.level.level ?? "·"}</p>
          </div>
        </div>
        <div>
          <p className="hud-label text-[rgb(var(--accent-hi-rgb))]">Rank</p>
          <h1 className="text-3xl tracking-tight sm:text-4xl">{p?.title ?? (error ? "Unknown" : "…")}</h1>
          <div className="mt-4 h-2 max-w-xl overflow-hidden bg-white/[0.06]">
            {p && (
              <div
                className="xp-fill h-full bg-gradient-to-r from-[rgb(var(--accent-deep-rgb))] via-[rgb(var(--accent-rgb))] to-[rgb(var(--accent-hi-rgb))] shadow-[0_0_14px_rgb(var(--accent-rgb))]"
                style={{ width: `${Math.max(1, levelRatio(p.level) * 100)}%` }}
              />
            )}
          </div>
          <p className="hud-label mt-2 text-zinc-500">
            {p ? (
              <>
                {p.level.xp.toLocaleString()} XP total · {(p.level.to - p.level.xp).toLocaleString()} to level {p.level.level + 1}
                {next && ` · ${next[1]} at level ${next[0]}`}
              </>
            ) : error ? (
              "Couldn't load your progression."
            ) : (
              "Loading…"
            )}
          </p>
          <p className="mt-3 max-w-xl text-sm text-zinc-500">
            Experience comes from what you already do in LifeOS: finished tasks, habit check-ins, step goals, milestones, notes, commits and more. Nothing to fill in; just keep going.
          </p>
        </div>
      </section>

      {/* Skills */}
      {p && (
        <section className="grid gap-6 rounded-xl border border-zinc-800 p-5 lg:grid-cols-[320px_1fr]" aria-labelledby="skills-title">
          <div>
            <h2 id="skills-title" className="hud-label text-zinc-400">
              Skill map
            </h2>
            <Radar skills={p.skills} />
          </div>
          <ul className="grid content-start gap-3 sm:grid-cols-2">
            {p.skills.map((s) => (
              <li key={s.key}>
                <Link href={s.zone} className="group block" style={{ "--s": tintOf(s.zone) } as React.CSSProperties}>
                  <div className="flex items-baseline justify-between gap-2">
                    <span className="font-display font-semibold text-zinc-100 group-hover:text-white">{s.label}</span>
                    <span className="hud-label text-zinc-500">
                      Lv {s.level} · {s.xp.toLocaleString()} XP
                    </span>
                  </div>
                  <div className="mt-1.5 h-1.5 overflow-hidden bg-white/[0.06]">
                    <div className="xp-fill h-full" style={{ width: `${Math.max(2, levelRatio(s.progress) * 100)}%`, background: "rgb(var(--s))", boxShadow: "0 0 10px rgb(var(--s) / 0.8)" }} />
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}

      {/* Achievements */}
      {p && (
        <section aria-labelledby="ach-title">
          <div className="mb-3 flex items-center gap-3">
            <h2 id="ach-title" className="hud-label text-zinc-400">
              Achievements · {unlocked}/{p.achievements.length}
            </h2>
            <span className="h-px flex-1 bg-gradient-to-r from-[rgb(var(--accent-rgb)/0.35)] to-transparent" />
          </div>
          <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {p.achievements.map((a, i) => (
              <li
                key={a.key}
                style={{ animationDelay: `${i * 30}ms` }}
                className={`animate-rise flex items-center gap-3 border p-3 ${a.unlocked ? "border-[rgb(var(--accent-rgb)/0.4)] bg-[rgb(var(--accent-rgb)/0.07)]" : "border-white/[0.06] bg-black/20"}`}
              >
                <span
                  className={`grid h-11 w-11 shrink-0 place-items-center text-lg ${a.unlocked ? "text-[rgb(var(--accent-hi-rgb))] drop-shadow-[0_0_10px_rgb(var(--accent-rgb))]" : "text-zinc-700"}`}
                  aria-hidden
                >
                  <svg viewBox="0 0 24 24" className="h-8 w-8" fill="none" stroke="currentColor" strokeWidth={1.5}>
                    <path d="M12 2 20 6.5v8L12 22 4 14.5v-8Z" fill={a.unlocked ? "currentColor" : "none"} fillOpacity={0.15} />
                    {a.unlocked ? <path d="m8.5 12 2.5 2.5 4.5-5" strokeWidth={2} strokeLinecap="round" strokeLinejoin="round" /> : <path d="M9.5 11.5V10a2.5 2.5 0 0 1 5 0v1.5M9 11.5h6v4H9Z" />}
                  </svg>
                </span>
                <span className="min-w-0 flex-1">
                  <span className={`block text-sm font-semibold ${a.unlocked ? "text-zinc-100" : "text-zinc-400"}`}>{a.title}</span>
                  <span className="block text-xs text-zinc-500">{a.description}</span>
                  {!a.unlocked && (
                    <span className="mt-1.5 flex items-center gap-2">
                      <span className="h-1 flex-1 overflow-hidden bg-white/[0.06]">
                        <span className="block h-full bg-zinc-500" style={{ width: `${(a.value / a.target) * 100}%` }} />
                      </span>
                      <span className="hud-label text-[9px] text-zinc-600">
                        {Math.floor(a.value).toLocaleString()}/{a.target.toLocaleString()}
                      </span>
                    </span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {/* Discoveries */}
      <section id="discoveries" aria-labelledby="disc-title" className="scroll-mt-24">
        <div className="mb-3 flex items-center gap-3">
          <h2 id="disc-title" className="hud-label text-zinc-400">
            Discoveries · {xp.found.size}/{Object.keys(DISCOVERIES).length}
          </h2>
          <span className="h-px flex-1 bg-gradient-to-r from-[rgb(var(--accent-rgb)/0.35)] to-transparent" />
        </div>
        <ul className="grid gap-2 sm:grid-cols-2">
          {(Object.keys(DISCOVERIES) as DiscoveryKey[]).map((k) => {
            const d = DISCOVERIES[k];
            const found = xp.found.has(k);
            return (
              <li key={k} className={`flex items-start gap-3 border px-3 py-2.5 ${found ? "border-[rgb(var(--accent-rgb)/0.3)]" : "border-dashed border-white/[0.08]"}`}>
                <span className={`mt-0.5 ${found ? "text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-700"}`} aria-hidden>
                  ◆
                </span>
                <span>
                  <span className={`block text-sm font-medium ${found ? "text-zinc-100" : "text-zinc-500"}`}>{found ? d.title : "Undiscovered"}</span>
                  <span className="block text-xs text-zinc-500">{found ? d.description : `Hint: ${d.hint}`}</span>
                </span>
              </li>
            );
          })}
        </ul>
        <p className="mt-2 text-xs text-zinc-600">Discoveries and themes are saved on this device.</p>
      </section>

      {/* Themes and switches */}
      <section aria-labelledby="themes-title" className="grid gap-6 lg:grid-cols-2">
        <div>
          <h2 id="themes-title" className="hud-label mb-3 text-zinc-400">
            Themes
          </h2>
          <div className="grid grid-cols-2 gap-2">
            {THEMES.map((t) => {
              const open = !t.unlock || xp.found.has(t.unlock);
              const current = xp.theme === t.key;
              return (
                <button
                  key={t.key}
                  onClick={() => open && xp.setTheme(t.key)}
                  disabled={!open}
                  aria-pressed={current}
                  className={`flex items-center gap-3 border px-3 py-2.5 text-left text-sm disabled:cursor-not-allowed ${current ? "border-[rgb(var(--accent-hi-rgb)/0.7)] bg-[rgb(var(--accent-rgb)/0.1)]" : "border-white/[0.08] hover:border-white/20"}`}
                >
                  <span className="flex h-6 w-10 shrink-0 overflow-hidden" aria-hidden style={{ filter: open ? "none" : "grayscale(1) brightness(0.5)" }}>
                    {t.swatch.map((c) => (
                      <span key={c} className="flex-1" style={{ background: c }} />
                    ))}
                  </span>
                  <span className="min-w-0">
                    <span className={`block font-medium ${open ? "text-zinc-100" : "text-zinc-500"}`}>{t.label}</span>
                    <span className="hud-label block text-[9px] text-zinc-600">{current ? "Active" : open ? "Unlocked" : `Locked · ${DISCOVERIES[t.unlock!].title}`}</span>
                  </span>
                </button>
              );
            })}
          </div>
        </div>
        <div>
          <h2 className="hud-label mb-3 text-zinc-400">Switches</h2>
          <div className="flex flex-col gap-2">
            <Switch label="Game Mode" hint="Red light, scanlines, HUD. Or pull the cord at the top of the screen." on={xp.game} onChange={(v) => xp.setGame(v)} />
            <Switch label="Interface sounds" hint="Quiet clicks and cues. Off by default." on={xp.sound} onChange={(v) => xp.setSound(v)} />
          </div>
        </div>
      </section>
    </div>
  );
}

function Switch({ label, hint, on, onChange }: { label: string; hint: string; on: boolean; onChange: (v: boolean) => void }) {
  return (
    <button role="switch" aria-checked={on} onClick={() => onChange(!on)} className="flex items-center gap-3 border border-white/[0.08] px-3 py-2.5 text-left hover:border-white/20">
      <span className={`relative h-5 w-9 shrink-0 rounded-full transition-colors ${on ? "bg-[rgb(var(--accent-rgb))]" : "bg-zinc-700"}`}>
        <span className={`absolute top-0.5 h-4 w-4 rounded-full bg-white transition-[left] ${on ? "left-[18px]" : "left-0.5"}`} />
      </span>
      <span>
        <span className="block text-sm font-medium text-zinc-100">{label}</span>
        <span className="block text-xs text-zinc-500">{hint}</span>
      </span>
    </button>
  );
}

/** An eight-axis skill radar: each spoke is a skill, scaled to the highest skill level. */
function Radar({ skills }: { skills: Skill[] }) {
  const max = Math.max(5, ...skills.map((s) => s.level));
  const R = 88;
  const c = 140;
  const pt = (i: number, r: number) => {
    const a = (i / skills.length) * Math.PI * 2 - Math.PI / 2;
    return [c + Math.cos(a) * r, c + Math.sin(a) * r];
  };
  const value = (s: Skill) => (s.level - 1 + levelRatio(s.progress)) / max;
  const shape = skills.map((s, i) => pt(i, Math.max(0.04, value(s)) * R).join(",")).join(" ");
  return (
    <svg viewBox="0 0 280 280" className="mx-auto mt-2 w-full max-w-[300px]" role="img" aria-label={skills.map((s) => `${s.label} level ${s.level}`).join(", ")}>
      {[0.25, 0.5, 0.75, 1].map((k) => (
        <polygon key={k} points={skills.map((_, i) => pt(i, k * R).join(",")).join(" ")} fill="none" stroke="rgb(255 255 255 / 0.07)" />
      ))}
      {skills.map((s, i) => {
        const [x, y] = pt(i, R);
        const [lx, ly] = pt(i, R + 22);
        return (
          <g key={s.key}>
            <line x1={c} y1={c} x2={x} y2={y} stroke="rgb(255 255 255 / 0.06)" />
            <text x={lx} y={ly} textAnchor="middle" dominantBaseline="middle" className="fill-zinc-400" style={{ font: "600 9px var(--font-geist-mono), monospace", letterSpacing: "0.1em" }}>
              {s.label.toUpperCase()}
            </text>
          </g>
        );
      })}
      <polygon points={shape} fill="rgb(var(--accent-rgb) / 0.25)" stroke="rgb(var(--accent-hi-rgb))" strokeWidth="1.5" strokeLinejoin="round" className="origin-center animate-[rise_0.9s_ease_both]" />
      {skills.map((s, i) => {
        const [x, y] = pt(i, Math.max(0.04, value(s)) * R);
        return <circle key={s.key} cx={x} cy={y} r="3" fill="rgb(var(--accent-hi-rgb))" />;
      })}
    </svg>
  );
}
