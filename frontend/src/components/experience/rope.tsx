"use client";

// The pull cord: a rope hanging from the top of the screen with a small flashlight on the end.
// It's a verlet rope (points + distance constraints), so it swings, reacts when the pointer
// brushes past, and can be grabbed. Pull it well past its length and let go to switch Game Mode.
// The handle is a real button, so keyboard and screen-reader users get the same switch.

import { useEffect, useRef } from "react";
import { useExperience } from "@/lib/experience";

const N = 13; // points
const SEG = 9; // px between points
const LEN = SEG * (N - 1);
const PULL = 64; // px past the rope's length that arms the switch
const HANDLE_W = 16;
const HANDLE_H = 36;

type P = { x: number; y: number; px: number; py: number };

export function Rope() {
  const { game, setGame, sfx } = useExperience();
  const canvas = useRef<HTMLCanvasElement>(null);
  const handle = useRef<HTMLButtonElement>(null);
  const gameRef = useRef(game);
  const api = useRef<{ tug: () => void } | null>(null);

  useEffect(() => {
    gameRef.current = game;
  }, [game]);

  useEffect(() => {
    const c = canvas.current;
    const h = handle.current;
    if (!c || !h) return;
    const ctx = c.getContext("2d")!;
    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
    let W = 0;
    let H = 0;
    let dpr = 1;
    const anchor = { x: 0, y: -2 };
    const place = () => {
      dpr = Math.min(devicePixelRatio || 1, 2);
      W = innerWidth;
      H = innerHeight;
      c.width = Math.round(W * dpr);
      c.height = Math.round(H * dpr);
      // In the right-hand gutter, clear of page content and buttons.
      anchor.x = W >= 1024 ? W - 22 : W - 11;
    };
    place();
    const pts: P[] = Array.from({ length: N }, (_, i) => ({ x: anchor.x, y: anchor.y + i * SEG, px: anchor.x, py: anchor.y + i * SEG }));
    // A little swing on arrival.
    if (!reduced) for (const p of pts) p.px -= 6 * ((p.y - anchor.y) / LEN);

    let drag: { id: number; x: number; y: number } | null = null;
    let armed = false;
    let raf = 0;
    let last = performance.now();
    let calm = 0;
    let pointer = { x: -999, y: -999, vx: 0, vy: 0 };
    let downAt = { x: 0, y: 0, t: 0 };

    const wake = () => {
      calm = 0;
      if (!raf) {
        last = performance.now();
        raf = requestAnimationFrame(frame);
      }
    };

    function step(dt: number) {
      const g = 1500;
      for (let i = 1; i < N; i++) {
        const p = pts[i];
        const vx = (p.x - p.px) * 0.985;
        const vy = (p.y - p.py) * 0.985;
        p.px = p.x;
        p.py = p.y;
        p.x += vx;
        p.y += vy + g * dt * dt;
      }
      // Pointer brushing past the rope pushes it along.
      if (!drag && pointer.x > -999) {
        for (let i = 2; i < N; i++) {
          const p = pts[i];
          const d = Math.hypot(p.x - pointer.x, p.y - pointer.y);
          if (d < 26) {
            p.px -= pointer.vx * 0.12 * (1 - d / 26);
            p.py -= pointer.vy * 0.05 * (1 - d / 26);
          }
        }
      }
      pts[0].x = pts[0].px = anchor.x;
      pts[0].y = pts[0].py = anchor.y;
      const end = pts[N - 1];
      if (drag) {
        end.x = end.px = drag.x;
        end.y = end.py = drag.y;
      }
      // While held, the rope may stretch (it's being pulled); otherwise it keeps its length.
      const seg = drag ? Math.max(SEG, Math.hypot(end.x - anchor.x, end.y - anchor.y) / (N - 1)) : SEG;
      for (let k = 0; k < 14; k++) {
        for (let i = 0; i < N - 1; i++) {
          const a = pts[i];
          const b = pts[i + 1];
          const dx = b.x - a.x;
          const dy = b.y - a.y;
          const d = Math.hypot(dx, dy) || 0.0001;
          const diff = (d - seg) / d;
          const fixedA = i === 0;
          const fixedB = i + 1 === N - 1 && !!drag;
          if (fixedA && fixedB) continue;
          const wa = fixedA ? 0 : fixedB ? 1 : 0.5;
          const wb = fixedB ? 0 : fixedA ? 1 : 0.5;
          a.x += dx * diff * wa;
          a.y += dy * diff * wa;
          b.x -= dx * diff * wb;
          b.y -= dy * diff * wb;
        }
      }
    }

    function draw() {
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);
      const on = gameRef.current;
      const end = pts[N - 1];
      const prev = pts[N - 2];
      const ang = Math.atan2(end.y - prev.y, end.x - prev.x) - Math.PI / 2;

      // Flashlight beam (Game Mode): a soft red cone from the lens.
      if (on) {
        ctx.save();
        ctx.translate(end.x, end.y);
        ctx.rotate(ang);
        const beam = ctx.createRadialGradient(0, HANDLE_H, 0, 0, HANDLE_H, 260);
        beam.addColorStop(0, "rgba(255,60,60,0.13)");
        beam.addColorStop(1, "rgba(255,60,60,0)");
        ctx.fillStyle = beam;
        ctx.beginPath();
        ctx.moveTo(-5, HANDLE_H);
        ctx.lineTo(-90, HANDLE_H + 260);
        ctx.lineTo(90, HANDLE_H + 260);
        ctx.lineTo(5, HANDLE_H);
        ctx.fill();
        ctx.restore();
      }

      const path = (ox: number, oy: number) => {
        ctx.beginPath();
        ctx.moveTo(pts[0].x + ox, pts[0].y + oy);
        for (let i = 1; i < N - 1; i++) {
          const mx = (pts[i].x + pts[i + 1].x) / 2;
          const my = (pts[i].y + pts[i + 1].y) / 2;
          ctx.quadraticCurveTo(pts[i].x + ox, pts[i].y + oy, mx + ox, my + oy);
        }
        ctx.lineTo(end.x + ox, end.y + oy);
      };
      ctx.lineCap = "round";
      ctx.lineJoin = "round";
      // Shadow on the page behind.
      path(7, 9);
      ctx.strokeStyle = "rgba(0,0,0,0.45)";
      ctx.lineWidth = 4;
      ctx.stroke();
      // The cord: dark braid with a lit edge.
      path(0, 0);
      ctx.strokeStyle = "#2a1213";
      ctx.lineWidth = 3.4;
      ctx.stroke();
      path(-0.8, 0);
      ctx.strokeStyle = on ? "rgba(255,110,100,0.75)" : "rgba(190,120,110,0.45)";
      ctx.lineWidth = 1;
      ctx.stroke();
      ctx.setLineDash([2, 3]);
      path(0.6, 0);
      ctx.strokeStyle = "rgba(0,0,0,0.5)";
      ctx.lineWidth = 1;
      ctx.stroke();
      ctx.setLineDash([]);

      // The handle: a small metal flashlight.
      ctx.save();
      ctx.translate(end.x, end.y);
      ctx.rotate(ang);
      ctx.shadowColor = "rgba(0,0,0,0.55)";
      ctx.shadowBlur = 10;
      ctx.shadowOffsetX = 6;
      ctx.shadowOffsetY = 8;
      const metal = ctx.createLinearGradient(-HANDLE_W / 2, 0, HANDLE_W / 2, 0);
      metal.addColorStop(0, "#1d1b1e");
      metal.addColorStop(0.35, "#8d8890");
      metal.addColorStop(0.55, "#d8d3d8");
      metal.addColorStop(1, "#2b282c");
      ctx.fillStyle = metal;
      ctx.beginPath();
      ctx.roundRect(-HANDLE_W / 2 + 2, 0, HANDLE_W - 4, 8, 2); // cap
      ctx.fill();
      ctx.beginPath();
      ctx.roundRect(-HANDLE_W / 2, 6, HANDLE_W, HANDLE_H - 6, 3); // body
      ctx.fill();
      ctx.shadowColor = "transparent";
      // Knurled grip.
      ctx.strokeStyle = "rgba(0,0,0,0.35)";
      ctx.lineWidth = 1;
      for (let y = 12; y < 24; y += 3) {
        ctx.beginPath();
        ctx.moveTo(-HANDLE_W / 2 + 1, y);
        ctx.lineTo(HANDLE_W / 2 - 1, y);
        ctx.stroke();
      }
      // Ring where the cord ties on.
      ctx.strokeStyle = "#a9a3aa";
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.arc(0, -1.5, 2.5, 0, Math.PI * 2);
      ctx.stroke();
      // Lens.
      const lit = on || armed;
      const lens = ctx.createRadialGradient(0, HANDLE_H, 0, 0, HANDLE_H, lit ? 16 : 7);
      lens.addColorStop(0, lit ? "rgba(255,220,210,1)" : "rgba(120,30,35,1)");
      lens.addColorStop(0.35, lit ? "rgba(255,60,60,0.9)" : "rgba(80,15,20,1)");
      lens.addColorStop(1, "rgba(255,40,40,0)");
      ctx.fillStyle = lens;
      ctx.beginPath();
      ctx.arc(0, HANDLE_H, lit ? 16 : 7, 0, Math.PI * 2);
      ctx.fill();
      ctx.fillStyle = lit ? "#ffd6cf" : "#5a1418";
      ctx.beginPath();
      ctx.ellipse(0, HANDLE_H - 0.5, HANDLE_W / 2 - 2.5, 2.2, 0, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();

      // Keep the invisible hit target on the handle.
      const cx = end.x + Math.cos(ang + Math.PI / 2) * (HANDLE_H / 2);
      const cy = end.y + Math.sin(ang + Math.PI / 2) * (HANDLE_H / 2);
      h!.style.transform = `translate(${cx - 22}px, ${cy - 28}px)`;
    }

    function frame(now: number) {
      const dt = Math.min(0.033, (now - last) / 1000);
      last = now;
      step(dt);
      draw();
      pointer.vx *= 0.6;
      pointer.vy *= 0.6;
      // Sleep once the rope has settled.
      const energy = pts.reduce((s, p) => s + Math.abs(p.x - p.px) + Math.abs(p.y - p.py), 0);
      calm = energy < 0.05 && !drag ? calm + 1 : 0;
      raf = calm > 30 ? 0 : requestAnimationFrame(frame);
    }

    const pullDistance = () => pts[N - 1].y - anchor.y - LEN;

    const onDown = (e: PointerEvent) => {
      e.preventDefault();
      h.setPointerCapture(e.pointerId);
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY };
      downAt = { x: e.clientX, y: e.clientY, t: performance.now() };
      sfx("click");
      wake();
    };
    const onMove = (e: PointerEvent) => {
      if (drag && e.pointerId === drag.id) {
        // Hold the handle within reach: the cord stretches, but only so far.
        const dx = e.clientX - anchor.x;
        const dy = e.clientY - anchor.y;
        const d = Math.hypot(dx, dy);
        const max = LEN + PULL + 60;
        const k = d > max ? max / d : 1;
        drag.x = anchor.x + dx * k;
        drag.y = Math.min(H - 10, anchor.y + dy * k);
        const nowArmed = pullDistance() > PULL;
        if (nowArmed !== armed) {
          armed = nowArmed;
          sfx("tick");
          if (navigator.vibrate) navigator.vibrate(10);
        }
        wake();
      }
    };
    const onUp = (e: PointerEvent) => {
      if (!drag || e.pointerId !== drag.id) return;
      const end = pts[N - 1];
      drag = null;
      // Let go with a little snap upwards.
      end.py = end.y + 14;
      const tap = Math.hypot(e.clientX - downAt.x, e.clientY - downAt.y) < 6 && performance.now() - downAt.t < 300;
      if (armed) setGame(!gameRef.current, { x: end.x, y: end.y });
      else if (tap) api.current?.tug();
      armed = false;
      wake();
    };
    const onPointer = (e: PointerEvent) => {
      if (e.pointerType !== "mouse") return;
      const vx = e.clientX - pointer.x;
      const vy = e.clientY - pointer.y;
      pointer = { x: e.clientX, y: e.clientY, vx: Math.abs(vx) < 200 ? vx : 0, vy: Math.abs(vy) < 200 ? vy : 0 };
      if (Math.abs(e.clientX - anchor.x) < 60 && e.clientY < anchor.y + LEN + 80) wake();
    };
    const onResize = () => {
      const old = anchor.x;
      place();
      for (const p of pts) {
        p.x += anchor.x - old;
        p.px += anchor.x - old;
      }
      wake();
    };

    // A tap (or Enter) gives the cord a visible tug instead of switching straight away.
    api.current = {
      tug: () => {
        pts[N - 1].py -= 22;
        pts[N - 2].py -= 12;
        wake();
      },
    };

    h.addEventListener("pointerdown", onDown);
    h.addEventListener("pointermove", onMove);
    h.addEventListener("pointerup", onUp);
    h.addEventListener("pointercancel", onUp);
    window.addEventListener("pointermove", onPointer, { passive: true });
    window.addEventListener("resize", onResize);
    wake();
    return () => {
      cancelAnimationFrame(raf);
      h.removeEventListener("pointerdown", onDown);
      h.removeEventListener("pointermove", onMove);
      h.removeEventListener("pointerup", onUp);
      h.removeEventListener("pointercancel", onUp);
      window.removeEventListener("pointermove", onPointer);
      window.removeEventListener("resize", onResize);
    };
  }, [setGame, sfx]);

  // Redraw once when the mode changes (the lens and beam change).
  useEffect(() => {
    api.current?.tug();
  }, [game]);

  return (
    <>
      <canvas ref={canvas} className="pointer-events-none fixed inset-0 z-[58] h-full w-full" aria-hidden />
      <button
        ref={handle}
        type="button"
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            const r = e.currentTarget.getBoundingClientRect();
            api.current?.tug();
            setTimeout(() => setGame(!gameRef.current, { x: r.left + r.width / 2, y: r.bottom }), 180);
          }
        }}
        aria-label={game ? "Pull the cord to leave Game Mode" : "Pull the cord to enter Game Mode"}
        aria-pressed={game}
        title={game ? "Pull down and let go to leave Game Mode" : "Pull down and let go…"}
        className="fixed top-0 left-0 z-[59] h-14 w-11 cursor-grab touch-none rounded-full outline-offset-0 active:cursor-grabbing"
        style={{ transform: "translate(-100px, -100px)" }}
      />
    </>
  );
}
