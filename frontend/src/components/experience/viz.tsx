"use client";

// Small interactive building blocks shared by the zones: a progress ring, an interactive donut,
// a reveal-on-scroll wrapper, "decrypting" text and an animated flame. All respect reduced
// motion (globals.css turns the animations off; the scramble shows the text straight away).

import { useEffect, useId, useRef, useState } from "react";

const reduced = () => typeof window !== "undefined" && matchMedia("(prefers-reduced-motion: reduce)").matches;

/** A circular progress ring that sweeps to its value. */
export function ProgressRing({
  ratio,
  size = 56,
  stroke = 5,
  color = "rgb(var(--accent-hi-rgb))",
  track = "rgb(255 255 255 / 0.07)",
  label,
  children,
}: {
  ratio: number;
  size?: number;
  stroke?: number;
  color?: string;
  track?: string;
  label?: string;
  children?: React.ReactNode;
}) {
  const r = (size - stroke) / 2;
  const c = 2 * Math.PI * r;
  const [shown, setShown] = useState(0);
  useEffect(() => {
    const t = setTimeout(() => setShown(Math.max(0, Math.min(1, ratio))), 30);
    return () => clearTimeout(t);
  }, [ratio]);
  return (
    <span className="relative inline-grid shrink-0 place-items-center" style={{ width: size, height: size }} role={label ? "img" : undefined} aria-label={label}>
      <svg width={size} height={size} className="absolute inset-0 -rotate-90" aria-hidden>
        <circle cx={size / 2} cy={size / 2} r={r} fill="none" stroke={track} strokeWidth={stroke} />
        <circle
          cx={size / 2}
          cy={size / 2}
          r={r}
          fill="none"
          stroke={color}
          strokeWidth={stroke}
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={c * (1 - shown)}
          style={{ transition: "stroke-dashoffset 1.2s cubic-bezier(0.22, 1, 0.36, 1)", filter: `drop-shadow(0 0 4px ${color})` }}
        />
      </svg>
      <span className="relative">{children}</span>
    </span>
  );
}

export type Segment = { key: string; label: string; value: number; color: string };

/** A donut whose segments respond to hover and focus; the centre names the active one. */
export function Donut({ segments, format, total: totalLabel = "Total", size = 200 }: { segments: Segment[]; format: (n: number) => string; total?: string; size?: number }) {
  const [active, setActive] = useState<string | null>(null);
  const [drawn, setDrawn] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setDrawn(true), 30);
    return () => clearTimeout(t);
  }, []);
  const total = segments.reduce((s, x) => s + x.value, 0);
  const R = 80;
  const W = 22;
  const C = 2 * Math.PI * R;
  const gap = segments.length > 1 ? 3 : 0; // px of track between segments
  let offset = 0;
  const cur = segments.find((s) => s.key === active);
  return (
    <div className="flex flex-col items-center gap-4 sm:flex-row sm:items-center">
      <svg viewBox="0 0 200 200" width={size} height={size} className="shrink-0 -rotate-90" role="img" aria-label={segments.map((s) => `${s.label} ${format(s.value)}`).join(", ")}>
        <circle cx="100" cy="100" r={R} fill="none" stroke="rgb(255 255 255 / 0.05)" strokeWidth={W} />
        {total > 0 &&
          segments.map((s) => {
            const len = (s.value / total) * C;
            const dash = Math.max(0.5, len - gap);
            const el = (
              <circle
                key={s.key}
                cx="100"
                cy="100"
                r={R}
                fill="none"
                stroke={s.color}
                strokeWidth={active === s.key ? W + 8 : W}
                strokeDasharray={`${drawn ? dash : 0} ${C}`}
                strokeDashoffset={-offset}
                opacity={active && active !== s.key ? 0.3 : 1}
                onMouseEnter={() => setActive(s.key)}
                onMouseLeave={() => setActive(null)}
                style={{ transition: "stroke-dasharray 1.1s cubic-bezier(0.22,1,0.36,1), stroke-width .2s ease, opacity .2s ease", cursor: "pointer" }}
              />
            );
            offset += len;
            return el;
          })}
        <g className="rotate-90" style={{ transformOrigin: "100px 100px" }}>
          <text x="100" y="94" textAnchor="middle" className="fill-zinc-400" style={{ font: "600 9px var(--font-geist-mono), monospace", letterSpacing: "0.15em" }}>
            {(cur?.label ?? totalLabel).toUpperCase().slice(0, 22)}
          </text>
          <text x="100" y="116" textAnchor="middle" className="fill-zinc-100" style={{ font: "600 20px var(--font-chakra), sans-serif" }}>
            {format(cur?.value ?? total)}
          </text>
          {cur && total > 0 && (
            <text x="100" y="134" textAnchor="middle" className="fill-zinc-500" style={{ font: "500 10px var(--font-geist-mono), monospace" }}>
              {Math.round((cur.value / total) * 100)}%
            </text>
          )}
        </g>
      </svg>
      <ul className="flex w-full flex-col gap-1 text-sm">
        {segments.map((s) => (
          <li key={s.key}>
            <button
              type="button"
              onMouseEnter={() => setActive(s.key)}
              onMouseLeave={() => setActive(null)}
              onFocus={() => setActive(s.key)}
              onBlur={() => setActive(null)}
              className={`flex w-full items-center gap-2 px-2 py-1 text-left transition-colors ${active === s.key ? "bg-white/[0.05]" : ""}`}
            >
              <span className="h-2.5 w-2.5 shrink-0" style={{ background: s.color }} />
              <span className="min-w-0 flex-1 truncate text-zinc-300">{s.label}</span>
              <span className="tabular-nums text-zinc-100">{format(s.value)}</span>
              <span className="hud-label w-10 text-right text-zinc-500">{total ? Math.round((s.value / total) * 100) : 0}%</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Fades and lifts its children in the first time they scroll into view. */
export function Reveal({ children, delay = 0, className = "", as: Tag = "div" }: { children: React.ReactNode; delay?: number; className?: string; as?: "div" | "li" | "section" }) {
  const ref = useRef<HTMLElement>(null);
  const [inView, setInView] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (reduced() || !("IntersectionObserver" in window)) {
      const t = setTimeout(() => setInView(true), 0);
      return () => clearTimeout(t);
    }
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setInView(true);
          io.disconnect();
        }
      },
      { rootMargin: "0px 0px -8% 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);
  const Comp = Tag as "div";
  return (
    <Comp ref={ref as React.Ref<HTMLDivElement>} className={`reveal ${inView ? "in" : ""} ${className}`} style={{ transitionDelay: `${delay}ms` }}>
      {children}
    </Comp>
  );
}

const GLYPHS = "▓▒░█<>/\\|=+*#%01";

/** Text that "decrypts" itself when it first appears. Screen readers get the plain text. */
export function Scramble({ text, className = "", ms = 900 }: { text: string; className?: string; ms?: number }) {
  const [out, setOut] = useState(text);
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (reduced()) return;
    const el = ref.current;
    if (!el) return;
    let raf = 0;
    let started = false;
    const run = () => {
      const t0 = performance.now();
      const tick = (now: number) => {
        const k = Math.min(1, (now - t0) / ms);
        const fixed = Math.floor(k * text.length);
        let s = text.slice(0, fixed);
        for (let i = fixed; i < text.length; i++) s += text[i] === " " ? " " : GLYPHS[(Math.random() * GLYPHS.length) | 0];
        setOut(s);
        if (k < 1) raf = requestAnimationFrame(tick);
      };
      raf = requestAnimationFrame(tick);
    };
    const io = new IntersectionObserver((entries) => {
      if (!started && entries.some((e) => e.isIntersecting)) {
        started = true;
        run();
        io.disconnect();
      }
    });
    io.observe(el);
    return () => {
      io.disconnect();
      cancelAnimationFrame(raf);
    };
  }, [text, ms]);
  return (
    <span ref={ref} className={className} aria-label={text}>
      <span aria-hidden>{out}</span>
    </span>
  );
}

/** An animated flame; `heat` (0–1) sets its size and brightness. */
export function Flame({ heat = 0.5, size = 22, title }: { heat?: number; size?: number; title?: string }) {
  const id = useId().replace(/:/g, "");
  const h = Math.max(0, Math.min(1, heat));
  const s = size * (0.75 + h * 0.5);
  return (
    <svg viewBox="0 0 24 24" width={s} height={s} className="flame shrink-0" role={title ? "img" : undefined} aria-label={title} aria-hidden={!title} style={{ "--heat": h } as React.CSSProperties}>
      <defs>
        <linearGradient id={`f${id}`} x1="0" y1="1" x2="0" y2="0">
          <stop offset="0" stopColor="rgb(var(--accent-rgb))" />
          <stop offset="0.6" stopColor="#ff8a3d" />
          <stop offset="1" stopColor="#ffd27a" />
        </linearGradient>
      </defs>
      <path className="flame-outer" d="M12 22c4.4 0 7-2.9 7-6.8 0-3.6-2.4-5.6-3.6-8.7-.4 1.9-1.3 3-2.4 3.6C13 7 12.2 4.2 9.5 2c.3 3.6-1.7 5.4-3.3 7.6A7.6 7.6 0 0 0 5 15.2C5 19.1 7.6 22 12 22Z" fill={`url(#f${id})`} />
      <path className="flame-inner" d="M12 21c2 0 3.3-1.3 3.3-3.2 0-1.7-1.1-2.7-1.7-4.1-.3.9-.7 1.4-1.2 1.7-.2-1.5-.6-2.8-1.9-3.9.1 1.7-.8 2.6-1.6 3.6-.4.6-.6 1.3-.6 2.1C8.3 19.6 9.9 21 12 21Z" fill="#ffe7b0" opacity={0.5 + h * 0.5} />
    </svg>
  );
}
