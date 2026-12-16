"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { type EndReason, type Hud, Ridgeline, type Toast } from "@/components/games/ridgeline/engine";
import { useExperience } from "@/lib/experience";
import { type GameStats, gamesApi } from "@/lib/games";

const GAME = "ridgeline";

type Phase = "ready" | "running" | "paused" | "over";
type Result = { reason: EndReason; distance: number; coins: number; newBest: boolean; saved: boolean | null };
type ShownToast = Toast & { id: number };

const toneClass: Record<Toast["tone"], string> = {
  coin: "text-cyan-300",
  fuel: "text-orange-300",
  trick: "text-rose-200",
};

export default function PlayPage() {
  const wrap = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const game = useRef<Ridgeline | null>(null);
  const phaseRef = useRef<Phase>("ready");
  const [phase, setPhaseState] = useState<Phase>("ready");
  const [hud, setHud] = useState<Hud>({ distance: 0, fuel: 100, coins: 0, speed: 0, airborne: false });
  const [stats, setStats] = useState<GameStats | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [toasts, setToasts] = useState<ShownToast[]>([]);
  const [fullscreen, setFullscreen] = useState(false);
  // The app shell renders pages only after sign-in loads, so this never runs on the server.
  const { discover, sfx } = useExperience();
  const [canFullscreen] = useState(() => typeof document !== "undefined" && !!document.fullscreenEnabled);

  const setPhase = useCallback((p: Phase) => {
    phaseRef.current = p;
    setPhaseState(p);
  }, []);

  // The engine lives outside React; callbacks feed results and toasts back in.
  useEffect(() => {
    let toastId = 0;
    const g = new Ridgeline({
      toast: (t) => {
        const id = ++toastId;
        setToasts((ts) => [...ts.slice(-3), { ...t, id }]);
        setTimeout(() => setToasts((ts) => ts.filter((x) => x.id !== id)), 1600);
      },
      end: (reason, distance, coins) => {
        setResult({ reason, distance, coins, newBest: false, saved: null });
        if (distance >= 500) discover("roadtrip");
        sfx(reason === "crash" ? "off" : "tick");
        // A beat to watch the crash before the card appears.
        setTimeout(() => setPhase("over"), reason === "crash" ? 900 : 300);
        gamesApi
          .record(GAME, distance, coins)
          .then((r) => {
            setStats(r);
            g.best = r.best;
            setResult((x) => x && { ...x, newBest: r.new_best, saved: true });
          })
          .catch(() => setResult((x) => x && { ...x, saved: false }));
      },
    });
    game.current = g;
    gamesApi
      .stats(GAME)
      .then((s) => {
        setStats(s);
        g.best = s.best;
      })
      .catch(() => {});
    return () => {
      game.current = null;
    };
  }, [setPhase, discover, sfx]);

  // Render loop and canvas sizing.
  useEffect(() => {
    const el = canvas.current;
    const box = wrap.current;
    if (!el || !box) return;
    const ctx = el.getContext("2d");
    if (!ctx) return;
    let w = 0;
    let h = 0;
    const resize = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      w = box.clientWidth;
      h = box.clientHeight;
      el.width = Math.round(w * dpr);
      el.height = Math.round(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };
    resize();
    const ro = new ResizeObserver(resize);
    ro.observe(box);
    let raf = 0;
    let last = performance.now();
    let hudAt = 0;
    const frame = (now: number) => {
      const g = game.current;
      const dt = (now - last) / 1000;
      last = now;
      if (g) {
        if (phaseRef.current !== "paused") g.update(dt);
        g.render(ctx, w, h);
        if (now - hudAt > 100) {
          hudAt = now;
          setHud(g.hud());
        }
      }
      raf = requestAnimationFrame(frame);
    };
    raf = requestAnimationFrame(frame);
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
    };
  }, []);

  const start = useCallback(() => {
    const g = game.current;
    if (!g) return;
    if (phaseRef.current === "paused") {
      setPhase("running");
      return;
    }
    if (phaseRef.current === "running") return;
    if (g.over) g.reset();
    g.start();
    setResult(null);
    setToasts([]);
    setPhase("running");
  }, [setPhase]);

  const pause = useCallback(() => {
    if (phaseRef.current !== "running" || !game.current || game.current.over) return;
    game.current.input = { gas: false, brake: false };
    setPhase("paused");
  }, [setPhase]);

  const press = useCallback(
    (key: "gas" | "brake", down: boolean) => {
      const g = game.current;
      if (!g) return;
      if (down && (phaseRef.current === "ready" || phaseRef.current === "paused")) start();
      if (phaseRef.current === "over" && down) return;
      g.input = { ...g.input, [key]: down };
    },
    [start],
  );

  // Keyboard: arrows or A/D drive, Space/Enter starts, P/Esc pauses.
  useEffect(() => {
    const keyOf = (e: KeyboardEvent) => {
      if (e.key === "ArrowRight" || e.key === "d" || e.key === "D" || e.key === "ArrowUp" || e.key === "w" || e.key === "W") return "gas";
      if (e.key === "ArrowLeft" || e.key === "a" || e.key === "A" || e.key === "ArrowDown" || e.key === "s" || e.key === "S") return "brake";
      return null;
    };
    const down = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      if (t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable)) return;
      const k = keyOf(e);
      if (k) {
        e.preventDefault();
        if (!e.repeat) press(k, true);
      } else if (e.key === " " || e.key === "Enter") {
        if (phaseRef.current !== "running") {
          e.preventDefault();
          start();
        }
      } else if (e.key === "p" || e.key === "P" || e.key === "Escape") {
        if (phaseRef.current === "running") pause();
        else if (phaseRef.current === "paused") start();
      }
    };
    const up = (e: KeyboardEvent) => {
      const k = keyOf(e);
      if (k) press(k, false);
    };
    const hidden = () => document.hidden && pause();
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", pause);
    document.addEventListener("visibilitychange", hidden);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", pause);
      document.removeEventListener("visibilitychange", hidden);
    };
  }, [press, start, pause]);

  useEffect(() => {
    const onChange = () => setFullscreen(document.fullscreenElement === wrap.current);
    document.addEventListener("fullscreenchange", onChange);
    return () => document.removeEventListener("fullscreenchange", onChange);
  }, []);

  const toggleFullscreen = () => {
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    else
      wrap.current
        ?.requestFullscreen()
        .then(() => (screen.orientation as ScreenOrientation & { lock?: (o: string) => Promise<void> }).lock?.("landscape").catch(() => {}))
        .catch(() => {});
  };

  const best = stats?.best ?? 0;
  const lowFuel = hud.fuel < 25;

  return (
    <div className="page-enter">
      <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Ridgeline</h1>
          <p className="hidden text-sm text-zinc-500 sm:block">Drive as far as you can. Collect fuel, don&apos;t land on your head.</p>
        </div>
        <dl className="flex gap-4 text-sm sm:gap-5">
          <div>
            <dt className="text-xs text-zinc-500">Best</dt>
            <dd className="font-semibold tabular-nums">{Math.floor(best).toLocaleString()} m</dd>
          </div>
          <div>
            <dt className="text-xs text-zinc-500">Runs</dt>
            <dd className="font-semibold tabular-nums">{(stats?.runs ?? 0).toLocaleString()}</dd>
          </div>
          <div>
            <dt className="text-xs text-zinc-500">Coins earned</dt>
            <dd className="font-semibold tabular-nums">{(stats?.coins ?? 0).toLocaleString()}</dd>
          </div>
        </dl>
      </div>

      <div
        ref={wrap}
        className={`relative touch-none overflow-hidden rounded-2xl border border-white/[0.08] bg-[#070203] select-none ${
          fullscreen ? "h-full w-full rounded-none border-0" : "h-[calc(100dvh-13rem-env(safe-area-inset-bottom))] min-h-[340px] sm:h-[calc(100dvh-17rem)] lg:h-[calc(100dvh-12rem)]"
        }`}
        onContextMenu={(e) => e.preventDefault()}
      >
        <canvas ref={canvas} className="absolute inset-0 h-full w-full" aria-label="Ridgeline game" role="img" />

        {/* HUD */}
        <div className="pointer-events-none absolute inset-x-0 top-0 flex items-start justify-between gap-3 p-3 sm:p-4">
          <div className="rounded-xl bg-black/35 px-3 py-2 backdrop-blur-sm">
            <p className="text-2xl font-bold tabular-nums leading-none sm:text-3xl">
              {hud.distance.toLocaleString()}
              <span className="ml-1 text-sm font-medium text-zinc-400">m</span>
            </p>
            <p className="mt-1 text-xs text-amber-300 tabular-nums">◉ {hud.coins}</p>
          </div>
          <div className="w-32 rounded-xl bg-black/35 px-3 py-2 backdrop-blur-sm sm:w-44">
            <div className="flex items-center justify-between text-[11px] font-medium text-zinc-400">
              <span>FUEL</span>
              <span className={lowFuel ? "text-rose-400" : ""}>{Math.ceil(hud.fuel)}%</span>
            </div>
            <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-white/10">
              <div
                className={`h-full rounded-full transition-[width] duration-100 ${lowFuel ? "animate-pulse bg-rose-500" : "bg-gradient-to-r from-orange-400 to-amber-300"}`}
                style={{ width: `${hud.fuel}%` }}
              />
            </div>
          </div>
          <div className="pointer-events-auto flex gap-2">
            {phase === "running" && (
              <button onClick={pause} className="rounded-xl bg-black/35 px-3 py-2 text-sm backdrop-blur-sm hover:bg-black/50" aria-label="Pause">
                ❚❚
              </button>
            )}
            {canFullscreen && (
              <button onClick={toggleFullscreen} className="rounded-xl bg-black/35 px-3 py-2 text-sm backdrop-blur-sm hover:bg-black/50" aria-label={fullscreen ? "Exit full screen" : "Full screen"}>
                {fullscreen ? "⤡" : "⤢"}
              </button>
            )}
          </div>
        </div>

        {/* Trick and pickup toasts */}
        <div className="pointer-events-none absolute inset-x-0 top-[22%] flex flex-col items-center gap-1" aria-live="polite">
          {toasts.map((t) => (
            <p key={t.id} className={`animate-rise text-lg font-bold drop-shadow-[0_2px_8px_rgba(0,0,0,0.8)] ${toneClass[t.tone]}`}>
              {t.text}
            </p>
          ))}
        </div>

        {/* Pedals: always there on touch screens, handy for mouse too. */}
        {phase !== "over" && (
          <div className="absolute inset-x-0 bottom-0 flex justify-between p-3 sm:p-4">
            <Pedal label="Brake" hint="← / A" onPress={(d) => press("brake", d)} tone="rose" />
            <Pedal label="Gas" hint="→ / D" onPress={(d) => press("gas", d)} tone="emerald" />
          </div>
        )}

        {phase === "ready" && (
          <Overlay>
            <p className="hud-label text-[rgb(var(--accent-hi-rgb))]">LifeOS Arcade</p>
            <h2 className="mt-2 font-display bg-gradient-to-r from-[#fff4ef] via-[rgb(var(--accent-hi-rgb))] to-[rgb(var(--accent-rgb))] bg-clip-text text-4xl font-bold tracking-tight text-transparent sm:text-5xl">
              Ridgeline
            </h2>
            <ul className="mx-auto mt-4 max-w-xs space-y-1 text-left text-sm text-zinc-300">
              <li>
                <b className="text-zinc-100">Gas</b> drives, and tips the nose up in the air.
              </li>
              <li>
                <b className="text-zinc-100">Brake</b> slows, reverses, and tips the nose down.
              </li>
              <li>Grab orange cans before the fuel runs out.</li>
              <li>Air time and flips earn bonus coins.</li>
            </ul>
            <button onClick={start} className="mt-6 rounded-xl bg-zinc-100 px-6 py-2.5 font-semibold text-zinc-900">
              Start driving
            </button>
            <p className="mt-3 hidden text-xs text-zinc-500 sm:block">Keyboard: ← → or A D · Space to start · P to pause</p>
          </Overlay>
        )}

        {phase === "paused" && (
          <Overlay>
            <h2 className="text-3xl font-bold">Paused</h2>
            <button onClick={start} className="mt-5 rounded-xl bg-zinc-100 px-6 py-2.5 font-semibold text-zinc-900">
              Resume
            </button>
          </Overlay>
        )}

        {phase === "over" && result && (
          <Overlay>
            <p className={`text-sm font-semibold tracking-widest ${result.reason === "crash" ? "text-rose-300" : "text-orange-300"}`}>
              {result.reason === "crash" ? "CRASHED" : "OUT OF FUEL"}
            </p>
            <p className="mt-2 text-5xl font-black tabular-nums">
              {result.distance.toLocaleString()}
              <span className="ml-1 text-xl font-semibold text-zinc-400">m</span>
            </p>
            {result.newBest ? (
              <p className="mt-2 animate-rise font-semibold text-amber-300">★ New best!</p>
            ) : (
              <p className="mt-2 text-sm text-zinc-400">Best: {Math.floor(best).toLocaleString()} m</p>
            )}
            <p className="mt-1 text-sm text-amber-300">◉ {result.coins} coins</p>
            {result.saved === false && <p className="mt-2 text-xs text-rose-300">Couldn&apos;t save this run: check your connection.</p>}
            <button onClick={start} className="mt-6 rounded-xl bg-zinc-100 px-6 py-2.5 font-semibold text-zinc-900" autoFocus>
              Drive again
            </button>
          </Overlay>
        )}
      </div>
    </div>
  );
}

function Overlay({ children }: { children: React.ReactNode }) {
  return (
    <div className="absolute inset-0 grid place-items-center bg-black/45 p-4 backdrop-blur-[2px]">
      <div className="animate-rise rounded-2xl border border-white/10 bg-[#0f0607]/90 px-6 py-6 text-center shadow-2xl sm:px-10">{children}</div>
    </div>
  );
}

function Pedal({ label, hint, tone, onPress }: { label: string; hint: string; tone: "rose" | "emerald"; onPress: (down: boolean) => void }) {
  const [down, setDown] = useState(false);
  const set = (d: boolean) => {
    setDown(d);
    onPress(d);
  };
  const color = tone === "rose" ? "from-zinc-600/80 to-zinc-800/80" : "from-[rgb(var(--accent-hi-rgb)/0.85)] to-[rgb(var(--accent-deep-rgb)/0.9)]";
  return (
    <button
      type="button"
      aria-label={label}
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId);
        set(true);
      }}
      onPointerUp={() => set(false)}
      onPointerCancel={() => set(false)}
      onLostPointerCapture={() => down && set(false)}
      className={`grid h-16 w-20 place-items-center rounded-2xl bg-gradient-to-b ${color} text-sm font-bold text-white shadow-lg transition-transform sm:h-24 sm:w-28 ${
        down ? "scale-95 brightness-125" : "opacity-80"
      }`}
    >
      <span>
        {label}
        <span className="mt-0.5 hidden text-[10px] font-medium opacity-80 sm:block">{hint}</span>
      </span>
    </button>
  );
}
