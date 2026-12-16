"use client";

// The motion layer: everything that moves with the pointer or the scroll, run from a handful
// of shared listeners instead of per-component code.
//
// - Magnetic buttons: primary actions (and anything with data-magnetic) lean towards the pointer
//   and spring back when it leaves.
// - Tilt: zone tiles tip in 3D under the pointer.
// - Parallax: the ambient light drifts against the pointer and the scroll, at different depths.
// - Scroll progress: a thin bar at the top of the window.
// - Route sweep: a light sweeps across the top when you change zones.
// - Scroll reveal: panels below the fold rise into view as you reach them.
// - Reticle: in Game Mode, a targeting ring trails the pointer.
//
// Everything is off for reduced motion, and pointer effects only run for a real mouse.

import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { useExperience } from "@/lib/experience";

const MAGNETIC = "[data-magnetic], button.dark\\:bg-zinc-100, a.dark\\:bg-zinc-100";
const REVEAL = "main section, main .rounded-xl.border, main .rounded-2xl.border";
const INTERACTIVE = "a, button, input, select, textarea, summary, [role=button], [role=tab], [role=switch]";

const reducedMotion = () => matchMedia("(prefers-reduced-motion: reduce)").matches;
const finePointer = () => matchMedia("(hover: hover) and (pointer: fine)").matches;

export function MotionLayer() {
  const pathname = usePathname();
  const { game } = useExperience();
  const progress = useRef<HTMLDivElement>(null);
  const reticle = useRef<HTMLDivElement>(null);
  const [sweep, setSweep] = useState(0);
  const first = useRef(true);

  // Magnetic pull and tile tilt, driven by one pointer listener.
  useEffect(() => {
    if (reducedMotion() || !finePointer()) return;
    let mag: HTMLElement | null = null;
    let tile: HTMLElement | null = null;
    let frame = 0;
    const release = (el: HTMLElement | null) => {
      if (!el) return;
      el.style.translate = "";
    };
    const untilt = (el: HTMLElement | null) => {
      if (!el) return;
      el.style.removeProperty("--rx");
      el.style.removeProperty("--ry");
    };
    const onMove = (e: PointerEvent) => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const t = e.target as Element | null;
        const m = (t?.closest?.(MAGNETIC) as HTMLElement | null) ?? null;
        if (m !== mag) {
          release(mag);
          mag = m;
          mag?.classList.add("mag");
        }
        if (mag && !(mag as HTMLButtonElement).disabled) {
          const r = mag.getBoundingClientRect();
          const dx = (e.clientX - (r.left + r.width / 2)) / (r.width / 2);
          const dy = (e.clientY - (r.top + r.height / 2)) / (r.height / 2);
          const reach = Math.min(10, 4 + r.width / 30);
          mag.style.translate = `${(dx * reach).toFixed(2)}px ${(dy * reach * 0.6).toFixed(2)}px`;
        }
        const tl = (t?.closest?.(".zone-tile, [data-tilt]") as HTMLElement | null) ?? null;
        if (tl !== tile) {
          untilt(tile);
          tile = tl;
        }
        if (tile) {
          const r = tile.getBoundingClientRect();
          const x = (e.clientX - r.left) / r.width - 0.5;
          const y = (e.clientY - r.top) / r.height - 0.5;
          tile.style.setProperty("--rx", `${(-y * 7).toFixed(2)}deg`);
          tile.style.setProperty("--ry", `${(x * 9).toFixed(2)}deg`);
        }
      });
    };
    const onLeave = () => {
      release(mag);
      untilt(tile);
      mag = tile = null;
    };
    document.addEventListener("pointermove", onMove, { passive: true });
    document.documentElement.addEventListener("pointerleave", onLeave);
    return () => {
      cancelAnimationFrame(frame);
      document.removeEventListener("pointermove", onMove);
      document.documentElement.removeEventListener("pointerleave", onLeave);
      onLeave();
    };
  }, []);

  // Parallax ambience and the scroll progress bar. Variables are set on the backdrop only, so
  // a frame never restyles the whole page.
  useEffect(() => {
    const backdrop = document.querySelector<HTMLElement>(".backdrop");
    const bar = progress.current;
    const still = reducedMotion();
    const target = { x: 0, y: 0 };
    const cur = { x: 0, y: 0 };
    let raf = 0;
    let lastY = -1;
    const loop = () => {
      cur.x += (target.x - cur.x) * 0.06;
      cur.y += (target.y - cur.y) * 0.06;
      const sy = window.scrollY;
      if (backdrop && !still) {
        backdrop.style.setProperty("--px", cur.x.toFixed(3));
        backdrop.style.setProperty("--py", cur.y.toFixed(3));
        backdrop.style.setProperty("--sy", String(Math.round(sy)));
      }
      if (bar && sy !== lastY) {
        lastY = sy;
        const max = document.documentElement.scrollHeight - innerHeight;
        bar.style.transform = `scaleX(${max > 40 ? Math.min(1, sy / max) : 0})`;
      }
      const moving = Math.abs(target.x - cur.x) + Math.abs(target.y - cur.y) > 0.002;
      raf = moving ? requestAnimationFrame(loop) : 0;
    };
    const wake = () => {
      if (!raf) raf = requestAnimationFrame(loop);
    };
    const onMove = (e: PointerEvent) => {
      if (e.pointerType !== "mouse") return;
      target.x = (e.clientX / innerWidth) * 2 - 1;
      target.y = (e.clientY / innerHeight) * 2 - 1;
      wake();
    };
    window.addEventListener("pointermove", onMove, { passive: true });
    window.addEventListener("scroll", wake, { passive: true });
    wake();
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("scroll", wake);
    };
  }, []);

  // A light sweeps across the top on every zone change (not on first load).
  useEffect(() => {
    if (first.current) {
      first.current = false;
      return;
    }
    setSweep((s) => s + 1);
  }, [pathname]);

  // Scroll reveal: panels that start below the fold wait, then rise in when scrolled to.
  useEffect(() => {
    if (reducedMotion() || !("IntersectionObserver" in window)) return;
    const main = document.querySelector("main");
    if (!main) return;
    const seen = new WeakSet<Element>();
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (!e.isIntersecting) continue;
          const el = e.target as HTMLElement;
          el.classList.add("sr-in");
          el.classList.remove("sr-pending");
          io.unobserve(el);
          setTimeout(() => el.classList.remove("sr-in"), 1200);
        }
      },
      { rootMargin: "0px 0px -6% 0px" },
    );
    const scan = () => {
      for (const el of main.querySelectorAll<HTMLElement>(REVEAL)) {
        if (seen.has(el)) continue;
        seen.add(el);
        // Only things that start out of view, and not inside something already waiting.
        if (el.closest(".sr-pending, .zone-tile, dialog, [role=dialog]") || el.getBoundingClientRect().top < innerHeight) continue;
        const pos = getComputedStyle(el).position;
        if (pos === "fixed" || pos === "absolute" || pos === "sticky") continue;
        el.classList.add("sr-pending");
        io.observe(el);
      }
    };
    let t = 0;
    const mo = new MutationObserver(() => {
      clearTimeout(t);
      t = window.setTimeout(scan, 60);
    });
    const start = setTimeout(scan, 450); // after the page's own entrance
    mo.observe(main, { childList: true, subtree: true });
    return () => {
      clearTimeout(start);
      clearTimeout(t);
      mo.disconnect();
      io.disconnect();
      for (const el of main.querySelectorAll(".sr-pending")) el.classList.remove("sr-pending");
    };
  }, [pathname]);

  // Game Mode reticle: trails the pointer and opens up over anything you can click.
  useEffect(() => {
    const el = reticle.current;
    if (!game || !el || reducedMotion() || !finePointer()) return;
    const pos = { x: innerWidth / 2, y: innerHeight / 2 };
    const to = { x: pos.x, y: pos.y };
    let hot = false;
    let raf = 0;
    const loop = () => {
      pos.x += (to.x - pos.x) * 0.22;
      pos.y += (to.y - pos.y) * 0.22;
      el.style.transform = `translate(${pos.x}px, ${pos.y}px) translate(-50%, -50%) scale(${hot ? 1.7 : 1})`;
      raf = Math.abs(to.x - pos.x) + Math.abs(to.y - pos.y) > 0.3 ? requestAnimationFrame(loop) : 0;
    };
    const onMove = (e: PointerEvent) => {
      if (e.pointerType !== "mouse") return;
      to.x = e.clientX;
      to.y = e.clientY;
      const h = !!(e.target as Element | null)?.closest?.(INTERACTIVE);
      if (h !== hot) {
        hot = h;
        el.classList.toggle("hot", h);
      }
      el.style.opacity = "1";
      if (!raf) raf = requestAnimationFrame(loop);
    };
    const onLeave = () => (el.style.opacity = "0");
    window.addEventListener("pointermove", onMove, { passive: true });
    document.documentElement.addEventListener("pointerleave", onLeave);
    return () => {
      cancelAnimationFrame(raf);
      window.removeEventListener("pointermove", onMove);
      document.documentElement.removeEventListener("pointerleave", onLeave);
      el.style.opacity = "0";
    };
  }, [game]);

  return (
    <>
      <div ref={progress} className="scroll-progress" aria-hidden />
      {sweep > 0 && <div key={sweep} className="route-sweep" aria-hidden />}
      {game && <div ref={reticle} className="reticle" aria-hidden />}
    </>
  );
}
