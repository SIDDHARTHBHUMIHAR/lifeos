"use client";

// Everything the experience layer draws over the app: Game Mode's scanlines and frame, the
// flash when the mode switches, the celebration canvas, discovery toasts and the HUD badge.

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useExperience } from "@/lib/experience";

export function SoundIcon({ on, className = "h-4 w-4" }: { on: boolean; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
      <path d="M4 9.5h3.5L12 5.5v13l-4.5-4H4Z" />
      {on ? <path d="M15.5 9a4 4 0 0 1 0 6M18 6.5a7.5 7.5 0 0 1 0 11" /> : <path d="m16 9.5 5 5M21 9.5l-5 5" />}
    </svg>
  );
}

export function SoundToggle({ className = "" }: { className?: string }) {
  const { sound, setSound } = useExperience();
  return (
    <button
      type="button"
      onClick={() => setSound(!sound)}
      aria-pressed={sound}
      aria-label={sound ? "Turn interface sounds off" : "Turn interface sounds on"}
      title={sound ? "Sounds on" : "Sounds off"}
      className={className}
    >
      <SoundIcon on={sound} />
    </button>
  );
}

function Clock() {
  const [now, setNow] = useState<Date | null>(null);
  useEffect(() => {
    const tick = () => setNow(new Date());
    const first = setTimeout(tick, 0);
    const t = setInterval(tick, 1000);
    return () => {
      clearTimeout(first);
      clearInterval(t);
    };
  }, []);
  return <span className="tabular-nums">{now ? now.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }) : "--:--:--"}</span>;
}

export function ExperienceLayer() {
  const { game, setGame, flash, toasts, attachFx } = useExperience();
  const fx = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    attachFx(fx.current);
    return () => attachFx(null);
  }, [attachFx]);

  return (
    <>
      <div className="game-layer" aria-hidden>
        <div className="scanlines" />
        <div className="frame" />
      </div>

      {flash && (
        <div key={flash.id} className={`mode-flash ${flash.on ? "" : "off"}`} style={{ "--fx": `${flash.x}px`, "--fy": `${flash.y}px` } as React.CSSProperties} aria-hidden>
          <div className="wash" />
          {flash.on && <div className="wipe" />}
        </div>
      )}

      <canvas ref={fx} className="pointer-events-none fixed inset-0 z-[80] h-full w-full" aria-hidden />

      {game && (
        <div className="toast-in fixed top-[calc(env(safe-area-inset-top)+0.75rem)] left-[57%] z-[57] -translate-x-1/2 lg:top-auto lg:right-24 lg:bottom-7 lg:left-auto lg:translate-x-0">
          <div className="flex items-center gap-2.5 border border-[rgb(var(--accent-rgb)/0.45)] bg-black/80 px-2.5 py-1.5 lg:gap-3 lg:px-3 text-[rgb(var(--accent-hi-rgb))] shadow-[0_0_30px_-6px_rgb(var(--accent-rgb)/0.7)] backdrop-blur">
            <span className="pulse-ring h-2 w-2 rounded-full bg-[rgb(var(--accent-hi-rgb))]" />
            <span className="hud-label font-semibold">Game mode</span>
            <span className="hud-label hidden text-zinc-400 sm:inline">
              <Clock />
            </span>
            <SoundToggle className="hidden text-zinc-300 hover:text-white lg:block" />
            <button onClick={() => setGame(false)} className="hud-label text-zinc-400 hover:text-white" aria-label="Leave Game Mode">
              Exit
            </button>
          </div>
        </div>
      )}

      <div className="pointer-events-none fixed inset-x-0 bottom-[calc(5.5rem+env(safe-area-inset-bottom))] z-[85] flex flex-col items-center gap-2 px-4 lg:bottom-8" aria-live="polite">
        {toasts.map((t) => (
          <Link
            key={t.id}
            href="/character#discoveries"
            className="toast-in pointer-events-auto flex max-w-sm items-center gap-3 border border-[rgb(var(--accent-rgb)/0.4)] bg-[#120709]/95 px-4 py-3 shadow-[0_20px_50px_-20px_rgb(var(--accent-rgb)/0.8)] backdrop-blur"
          >
            <span className="grid h-9 w-9 shrink-0 place-items-center bg-[rgb(var(--accent-rgb)/0.15)] text-lg text-[rgb(var(--accent-hi-rgb))]">◆</span>
            <span className="min-w-0">
              <span className="hud-label block text-[rgb(var(--accent-hi-rgb))]">{t.kind === "discovery" ? "Discovery unlocked" : "Notice"}</span>
              <span className="block text-sm font-semibold text-zinc-100">{t.title}</span>
              {t.body && <span className="block text-xs text-zinc-400">{t.body}</span>}
            </span>
          </Link>
        ))}
      </div>
    </>
  );
}
