"use client";

// The experience layer: Game Mode, interface sounds, unlockable themes, hidden discoveries and
// celebration effects. All of it is presentation; it never touches the owner's data. Settings
// live in this browser (localStorage) because they're per-device preferences.

import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";

export type ThemeName = "crimson" | "ember" | "bloodmoon" | "obsidian";
export type DiscoveryKey = "cord" | "konami" | "knock" | "cartographer" | "nightowl" | "palette" | "incantation" | "roadtrip";
export type Sfx = "click" | "on" | "off" | "complete" | "unlock" | "nav" | "tick";
export type CelebrateKind = "burst" | "flame" | "big";

export const THEMES: { key: ThemeName; label: string; swatch: [string, string, string]; unlock?: DiscoveryKey }[] = [
  { key: "crimson", label: "Crimson", swatch: ["#7a0c1c", "#dc1f3a", "#ff4d4d"] },
  { key: "ember", label: "Ember", swatch: ["#7c2008", "#ea580c", "#ffaa3c"], unlock: "konami" },
  { key: "bloodmoon", label: "Blood Moon", swatch: ["#5c0a2e", "#d6246e", "#ff6fa1"], unlock: "knock" },
  { key: "obsidian", label: "Obsidian", swatch: ["#3c3c46", "#c8c8d2", "#ff4848"], unlock: "cartographer" },
];

export const DISCOVERIES: Record<DiscoveryKey, { title: string; hint: string; description: string }> = {
  cord: { title: "Pulled the cord", hint: "Something hangs from the top of the screen.", description: "You found Game Mode." },
  palette: { title: "Speed dial", hint: "Power users never reach for the mouse.", description: "Opened the command palette." },
  konami: { title: "Old school", hint: "↑ ↑ ↓ ↓ …", description: "Entered the classic code. Ember theme unlocked." },
  knock: { title: "Seven knocks", hint: "Knock on the logo. Keep knocking.", description: "Knocked seven times. Blood Moon theme unlocked." },
  cartographer: { title: "Cartographer", hint: "See every corner of the map.", description: "Visited every zone. Obsidian theme unlocked." },
  nightowl: { title: "Night owl", hint: "Some things only show up late.", description: "Opened LifeOS between midnight and 4 AM." },
  incantation: { title: "Incantation", hint: "Say the system's name.", description: "Typed the magic word." },
  roadtrip: { title: "Road trip", hint: "The Arcade rewards distance.", description: "Drove 500 m in one Ridgeline run." },
};

type Saved = { game: boolean; sound: boolean; theme: ThemeName; found: DiscoveryKey[]; visited: string[] };
const KEY = "lifeos.experience.v1";
const DEFAULTS: Saved = { game: false, sound: false, theme: "crimson", found: [], visited: [] };

function load(): Saved {
  try {
    const raw = localStorage.getItem(KEY);
    return raw ? { ...DEFAULTS, ...(JSON.parse(raw) as Partial<Saved>) } : DEFAULTS;
  } catch {
    return DEFAULTS;
  }
}

function store(s: Saved) {
  try {
    localStorage.setItem(KEY, JSON.stringify(s));
  } catch {
    // Private mode or blocked storage: settings just won't persist.
  }
}

/** Runs before first paint (inline in <head>) so a saved theme and Game Mode don't flash. */
export const prePaintScript = `try{var s=JSON.parse(localStorage.getItem("${KEY}")||"{}");var d=document.documentElement;if(s.theme&&s.theme!=="crimson")d.dataset.theme=s.theme;if(s.game)d.dataset.mode="game"}catch(e){}`;

// --- Sound: synthesized with Web Audio, so there are no files to load. ---

class Sound {
  private ctx: AudioContext | null = null;
  private master: GainNode | null = null;

  private ensure() {
    if (!this.ctx) {
      const AC = window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (!AC) return null;
      this.ctx = new AC();
      this.master = this.ctx.createGain();
      this.master.gain.value = 0.22;
      this.master.connect(this.ctx.destination);
    }
    if (this.ctx.state === "suspended") void this.ctx.resume();
    return this.ctx;
  }

  private tone(freq: number, at: number, dur: number, type: OscillatorType, gain: number, to?: number) {
    const ctx = this.ctx!;
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.type = type;
    o.frequency.setValueAtTime(freq, at);
    if (to) o.frequency.exponentialRampToValueAtTime(to, at + dur);
    g.gain.setValueAtTime(0.0001, at);
    g.gain.exponentialRampToValueAtTime(gain, at + 0.01);
    g.gain.exponentialRampToValueAtTime(0.0001, at + dur);
    o.connect(g).connect(this.master!);
    o.start(at);
    o.stop(at + dur + 0.02);
  }

  private sweep(from: number, to: number, at: number, dur: number, gain: number) {
    const ctx = this.ctx!;
    const o = ctx.createOscillator();
    const f = ctx.createBiquadFilter();
    const g = ctx.createGain();
    o.type = "sawtooth";
    o.frequency.setValueAtTime(from, at);
    o.frequency.exponentialRampToValueAtTime(to, at + dur);
    f.type = "lowpass";
    f.frequency.setValueAtTime(300, at);
    f.frequency.exponentialRampToValueAtTime(from < to ? 2400 : 200, at + dur);
    g.gain.setValueAtTime(0.0001, at);
    g.gain.exponentialRampToValueAtTime(gain, at + 0.08);
    g.gain.exponentialRampToValueAtTime(0.0001, at + dur);
    o.connect(f).connect(g).connect(this.master!);
    o.start(at);
    o.stop(at + dur + 0.05);
  }

  play(name: Sfx) {
    const ctx = this.ensure();
    if (!ctx) return;
    const t = ctx.currentTime + 0.005;
    switch (name) {
      case "click":
        this.tone(1800, t, 0.04, "square", 0.05, 1100);
        break;
      case "nav":
        this.tone(2400, t, 0.03, "sine", 0.04);
        break;
      case "tick":
        this.tone(140, t, 0.06, "triangle", 0.12, 90);
        break;
      case "on":
        this.tone(55, t, 0.5, "sine", 0.5, 40);
        this.sweep(70, 280, t, 0.7, 0.18);
        [330, 440, 660, 880].forEach((f, i) => this.tone(f, t + 0.32 + i * 0.07, 0.25, "triangle", 0.09));
        break;
      case "off":
        this.sweep(280, 60, t, 0.5, 0.14);
        this.tone(220, t + 0.05, 0.2, "triangle", 0.06, 110);
        break;
      case "complete":
        this.tone(660, t, 0.12, "triangle", 0.12);
        this.tone(990, t + 0.09, 0.18, "triangle", 0.12);
        break;
      case "unlock":
        [523, 659, 784, 1046, 1318].forEach((f, i) => this.tone(f, t + i * 0.08, 0.35, "triangle", 0.1));
        this.tone(130, t, 0.6, "sine", 0.25, 65);
        break;
    }
  }
}

// --- Celebration particles: one shared full-screen canvas, idle unless something is popping. ---

type Particle = { x: number; y: number; vx: number; vy: number; life: number; max: number; size: number; color: string; g: number; drag: number };

class Fx {
  private canvas: HTMLCanvasElement | null = null;
  private parts: Particle[] = [];
  private raf = 0;
  private last = 0;

  attach(c: HTMLCanvasElement | null) {
    this.canvas = c;
  }

  burst(x: number, y: number, kind: CelebrateKind, colors: string[]) {
    if (!this.canvas || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const n = kind === "big" ? 110 : kind === "flame" ? 34 : 42;
    for (let i = 0; i < n; i++) {
      const a = kind === "flame" ? -Math.PI / 2 + (Math.random() - 0.5) * 1.1 : Math.random() * Math.PI * 2;
      const v = (kind === "big" ? 520 : 300) * (0.35 + Math.random() * 0.65);
      this.parts.push({
        x,
        y,
        vx: Math.cos(a) * v,
        vy: Math.sin(a) * v - (kind === "big" ? 160 : 60),
        life: 0,
        max: 0.6 + Math.random() * (kind === "big" ? 1.1 : 0.6),
        size: 1.5 + Math.random() * (kind === "big" ? 3.5 : 2.5),
        color: colors[i % colors.length],
        g: kind === "flame" ? -120 : 700,
        drag: kind === "flame" ? 2.2 : 1.4,
      });
    }
    this.start();
  }

  /** A curtain of falling glyphs: the incantation easter egg. */
  rain(colors: string[]) {
    if (!this.canvas || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const w = window.innerWidth;
    for (let i = 0; i < 160; i++) {
      this.parts.push({ x: Math.random() * w, y: -Math.random() * 600, vx: 0, vy: 380 + Math.random() * 420, life: 0, max: 3 + Math.random(), size: 2 + Math.random() * 2, color: colors[i % colors.length], g: 0, drag: 0 });
    }
    this.start();
  }

  private start() {
    if (this.raf) return;
    this.last = performance.now();
    const loop = (now: number) => {
      const c = this.canvas;
      if (!c) return;
      const dt = Math.min(0.05, (now - this.last) / 1000);
      this.last = now;
      const dpr = Math.min(devicePixelRatio || 1, 2);
      if (c.width !== Math.round(innerWidth * dpr) || c.height !== Math.round(innerHeight * dpr)) {
        c.width = Math.round(innerWidth * dpr);
        c.height = Math.round(innerHeight * dpr);
      }
      const ctx = c.getContext("2d")!;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, innerWidth, innerHeight);
      ctx.globalCompositeOperation = "lighter";
      for (const p of this.parts) {
        p.life += dt;
        p.vx -= p.vx * p.drag * dt;
        p.vy += p.g * dt - p.vy * p.drag * dt;
        p.x += p.vx * dt;
        p.y += p.vy * dt;
        const k = 1 - p.life / p.max;
        if (k <= 0) continue;
        ctx.globalAlpha = k;
        ctx.fillStyle = p.color;
        if (p.g === 0 && p.drag === 0) ctx.fillRect(p.x, p.y, p.size, p.size * 5);
        else {
          ctx.beginPath();
          ctx.arc(p.x, p.y, p.size * (0.5 + k * 0.5), 0, Math.PI * 2);
          ctx.fill();
        }
      }
      ctx.globalAlpha = 1;
      this.parts = this.parts.filter((p) => p.life < p.max);
      if (this.parts.length) this.raf = requestAnimationFrame(loop);
      else {
        ctx.clearRect(0, 0, innerWidth, innerHeight);
        this.raf = 0;
      }
    };
    this.raf = requestAnimationFrame(loop);
  }
}

// --- Context ---

type Toast = { id: number; title: string; body?: string; kind: "discovery" | "info" };

type Experience = {
  game: boolean;
  setGame: (on: boolean, origin?: { x: number; y: number }) => void;
  sound: boolean;
  setSound: (on: boolean) => void;
  theme: ThemeName;
  setTheme: (t: ThemeName) => boolean;
  found: Set<DiscoveryKey>;
  discover: (k: DiscoveryKey) => void;
  visit: (href: string, all: string[]) => void;
  knock: () => number;
  sfx: (s: Sfx) => void;
  celebrate: (x: number, y: number, kind?: CelebrateKind) => void;
  /** Celebrate from an element's centre (e.g. the checkbox that was just ticked). */
  celebrateAt: (el: Element | null, kind?: CelebrateKind) => void;
  flash: { id: number; on: boolean; x: number; y: number } | null;
  toasts: Toast[];
  attachFx: (c: HTMLCanvasElement | null) => void;
};

const Ctx = createContext<Experience | null>(null);

export function useExperience(): Experience {
  const v = useContext(Ctx);
  if (!v) throw new Error("useExperience outside ExperienceProvider");
  return v;
}

const KONAMI = ["ArrowUp", "ArrowUp", "ArrowDown", "ArrowDown", "ArrowLeft", "ArrowRight", "ArrowLeft", "ArrowRight", "b", "a"];
const WORD = "lifeos";

function accentColors(): string[] {
  const cs = getComputedStyle(document.documentElement);
  const rgb = (v: string) => `rgb(${cs.getPropertyValue(v).trim().split(/\s+/).join(",")})`;
  return [rgb("--accent-rgb"), rgb("--accent-hi-rgb"), "#ffd2c2", "#ffb347"];
}

export function ExperienceProvider({ children }: { children: React.ReactNode }) {
  const [saved, setSaved] = useState<Saved>(DEFAULTS);
  const [ready, setReady] = useState(false);
  const [flash, setFlash] = useState<Experience["flash"]>(null);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const sound = useRef<Sound | null>(null);
  const fx = useRef(new Fx());
  const knocks = useRef<number[]>([]);
  const savedRef = useRef(saved);

  // Read settings once on the client.
  useEffect(() => {
    const s = load();
    savedRef.current = s;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- one-time hydration from storage
    setSaved(s);
    setReady(true);
  }, []);

  const update = useCallback((fn: (s: Saved) => Saved) => {
    const next = fn(savedRef.current);
    savedRef.current = next;
    store(next);
    setSaved(next);
  }, []);

  // Reflect mode and theme on <html>, where the CSS reads them.
  useEffect(() => {
    if (!ready) return;
    const d = document.documentElement;
    if (saved.game) d.dataset.mode = "game";
    else delete d.dataset.mode;
    if (saved.theme !== "crimson") d.dataset.theme = saved.theme;
    else delete d.dataset.theme;
  }, [ready, saved.game, saved.theme]);

  const sfx = useCallback((s: Sfx) => {
    if (!savedRef.current.sound) return;
    sound.current ??= new Sound();
    sound.current.play(s);
  }, []);

  const toast = useCallback((t: Omit<Toast, "id">) => {
    const id = Date.now() + Math.random();
    setToasts((ts) => [...ts.slice(-2), { ...t, id }]);
    setTimeout(() => setToasts((ts) => ts.filter((x) => x.id !== id)), 4800);
  }, []);

  const celebrate = useCallback((x: number, y: number, kind: CelebrateKind = "burst") => {
    fx.current.burst(x, y, kind, accentColors());
  }, []);

  const celebrateAt = useCallback(
    (el: Element | null, kind: CelebrateKind = "burst") => {
      if (!el) return;
      const r = el.getBoundingClientRect();
      celebrate(r.left + r.width / 2, r.top + r.height / 2, kind);
    },
    [celebrate],
  );

  const discover = useCallback(
    (k: DiscoveryKey) => {
      if (savedRef.current.found.includes(k)) return;
      update((s) => ({ ...s, found: [...s.found, k] }));
      const d = DISCOVERIES[k];
      toast({ kind: "discovery", title: d.title, body: d.description });
      sfx("unlock");
      celebrate(innerWidth / 2, innerHeight - 90, "big");
    },
    [update, toast, sfx, celebrate],
  );

  const setGame = useCallback(
    (on: boolean, origin?: { x: number; y: number }) => {
      if (savedRef.current.game === on) return;
      update((s) => ({ ...s, game: on }));
      setFlash({ id: Date.now(), on, x: origin?.x ?? innerWidth - 80, y: origin?.y ?? 0 });
      setTimeout(() => setFlash(null), 950);
      const main = document.querySelector("main");
      if (main && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
        main.classList.remove("tear");
        void (main as HTMLElement).offsetWidth;
        main.classList.add("tear");
        setTimeout(() => main.classList.remove("tear"), 600);
      }
      sfx(on ? "on" : "off");
      if (on) discover("cord");
    },
    [update, sfx, discover],
  );

  const setSound = useCallback(
    (on: boolean) => {
      update((s) => ({ ...s, sound: on }));
      if (on) {
        sound.current ??= new Sound();
        sound.current.play("click");
      }
    },
    [update],
  );

  const setTheme = useCallback(
    (t: ThemeName) => {
      const def = THEMES.find((x) => x.key === t);
      if (!def || (def.unlock && !savedRef.current.found.includes(def.unlock))) return false;
      update((s) => ({ ...s, theme: t }));
      sfx("click");
      return true;
    },
    [update, sfx],
  );

  const visit = useCallback(
    (href: string, all: string[]) => {
      if (savedRef.current.visited.includes(href)) return;
      const visited = [...savedRef.current.visited, href];
      update((s) => ({ ...s, visited }));
      if (all.every((h) => visited.includes(h))) discover("cartographer");
    },
    [update, discover],
  );

  const knock = useCallback(() => {
    const now = Date.now();
    knocks.current = [...knocks.current.filter((t) => now - t < 4000), now];
    sfx("tick");
    if (knocks.current.length >= 7) {
      knocks.current = [];
      discover("knock");
    }
    return knocks.current.length;
  }, [sfx, discover]);

  // Keyboard secrets: the classic code, and typing the system's name.
  useEffect(() => {
    let seq: string[] = [];
    let word = "";
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.tagName === "SELECT" || t.isContentEditable);
      seq = [...seq, e.key.length === 1 ? e.key.toLowerCase() : e.key].slice(-KONAMI.length);
      if (seq.join() === KONAMI.join()) discover("konami");
      if (typing || e.metaKey || e.ctrlKey || e.altKey) return;
      word = (word + e.key.toLowerCase()).slice(-WORD.length);
      if (word === WORD) {
        word = "";
        fx.current.rain(accentColors());
        sfx("unlock");
        discover("incantation");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [discover, sfx]);

  // Night owl.
  useEffect(() => {
    if (!ready) return;
    const h = new Date().getHours();
    if (h >= 0 && h < 4) {
      const t = setTimeout(() => discover("nightowl"), 2500);
      return () => clearTimeout(t);
    }
  }, [ready, discover]);

  const value = useMemo<Experience>(
    () => ({
      game: saved.game,
      setGame,
      sound: saved.sound,
      setSound,
      theme: saved.theme,
      setTheme,
      found: new Set(saved.found),
      discover,
      visit,
      knock,
      sfx,
      celebrate,
      celebrateAt,
      flash,
      toasts,
      attachFx: (c) => fx.current.attach(c),
    }),
    [saved, setGame, setSound, setTheme, discover, visit, knock, sfx, celebrate, celebrateAt, flash, toasts],
  );

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
