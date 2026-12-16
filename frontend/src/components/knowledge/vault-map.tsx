"use client";

// The Vault map: every tag is a topic, and each note, bookmark and learning item is linked to
// its topics. A small force simulation lays it out (it visibly settles), then you can drag
// nodes, pan, zoom, hover to light up connections and click to open. Drawn on a canvas for
// speed; the same graph is listed below for keyboard and screen-reader use.

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { knowledgeApi } from "@/lib/knowledge";

type Kind = "topic" | "note" | "bookmark" | "learning";
type Node = { id: string; kind: Kind; label: string; x: number; y: number; vx: number; vy: number; r: number; deg: number; href?: string; external?: boolean; fixed?: boolean };
type Link = { a: number; b: number };

const COLORS: Record<Kind, string> = { topic: "rgb(var(--accent-hi-rgb))", note: "#ff8a5c", bookmark: "#fbbf24", learning: "#e88c78" };
const KIND_LABEL: Record<Kind, string> = { topic: "Topic", note: "Note", bookmark: "Bookmark", learning: "Learning" };
const MAX_ITEMS = 220;

export function VaultMap() {
  const router = useRouter();
  const [graph, setGraph] = useState<{ nodes: Node[]; links: Link[] } | null>(null);
  const [error, setError] = useState(false);
  const [hover, setHover] = useState<Node | null>(null);
  const canvas = useRef<HTMLCanvasElement>(null);
  const box = useRef<HTMLDivElement>(null);

  useEffect(() => {
    Promise.all([knowledgeApi.notes(), knowledgeApi.bookmarks(), knowledgeApi.resources()])
      .then(([notes, bookmarks, resources]) => {
        const nodes: Node[] = [];
        const links: Link[] = [];
        const topics = new Map<string, number>();
        const topic = (tag: string) => {
          const key = tag.toLowerCase();
          if (!topics.has(key)) {
            topics.set(key, nodes.length);
            nodes.push({ id: "t:" + key, kind: "topic", label: "#" + key, x: 0, y: 0, vx: 0, vy: 0, r: 6, deg: 0 });
          }
          return topics.get(key)!;
        };
        const items = [
          ...notes.filter((n) => !n.archived_at).map((n) => ({ id: "n:" + n.id, kind: "note" as const, label: n.title || "Untitled note", tags: n.tags, href: `/knowledge?tab=notes&note=${n.id}` })),
          ...bookmarks.map((b) => ({ id: "b:" + b.id, kind: "bookmark" as const, label: b.title || b.url, tags: b.tags, href: b.url, external: true })),
          ...resources.map((r) => ({ id: "r:" + r.id, kind: "learning" as const, label: r.title, tags: r.tags, href: "/knowledge?tab=learning" })),
        ].slice(0, MAX_ITEMS);
        for (const it of items) {
          const i = nodes.length;
          nodes.push({ id: it.id, kind: it.kind, label: it.label, x: 0, y: 0, vx: 0, vy: 0, r: 4.5, deg: 0, href: it.href, external: "external" in it ? it.external : false });
          for (const tag of it.tags) {
            const t = topic(tag);
            links.push({ a: i, b: t });
            nodes[t].deg++;
            nodes[i].deg++;
          }
        }
        for (const n of nodes) if (n.kind === "topic") n.r = 5 + Math.min(14, Math.sqrt(n.deg) * 3);
        // Start on a loose spiral so the layout unfolds outwards.
        nodes.forEach((n, i) => {
          const a = i * 2.4;
          const d = 12 + Math.sqrt(i) * 18;
          n.x = Math.cos(a) * d;
          n.y = Math.sin(a) * d;
        });
        setGraph({ nodes, links });
      })
      .catch(() => setError(true));
  }, []);

  const neighbours = useMemo(() => {
    const m = new Map<number, Set<number>>();
    graph?.links.forEach(({ a, b }) => {
      m.set(a, (m.get(a) ?? new Set()).add(b));
      m.set(b, (m.get(b) ?? new Set()).add(a));
    });
    return m;
  }, [graph]);

  useEffect(() => {
    const c = canvas.current;
    const el = box.current;
    if (!c || !el || !graph) return;
    const ctx = c.getContext("2d")!;
    const { nodes, links } = graph;
    const reduced = matchMedia("(prefers-reduced-motion: reduce)").matches;
    let W = 0;
    let H = 0;
    let dpr = 1;
    const view = { x: 0, y: 0, k: 1 };
    let alpha = 1;
    let raf = 0;
    let hot = -1;
    let drag: { i: number; id: number; sx: number; sy: number } | null = null;
    let userMoved = false; // once the user pans or zooms, stop auto-fitting
    let pan: { x: number; y: number; vx: number; vy: number; id: number; moved: boolean } | null = null;
    const css = getComputedStyle(document.documentElement);
    const hi = `rgb(${css.getPropertyValue("--accent-hi-rgb").trim().split(/\s+/).join(",")})`;
    const color = (k: Kind) => (k === "topic" ? hi : COLORS[k]);

    const size = () => {
      dpr = Math.min(devicePixelRatio || 1, 2);
      W = el.clientWidth;
      H = el.clientHeight;
      c.width = Math.round(W * dpr);
      c.height = Math.round(H * dpr);
      wake();
    };

    const tick = () => {
      // Repulsion between every pair, springs along links, a gentle pull to the centre.
      for (let i = 0; i < nodes.length; i++) {
        const a = nodes[i];
        for (let j = i + 1; j < nodes.length; j++) {
          const b = nodes[j];
          let dx = b.x - a.x;
          let dy = b.y - a.y;
          let d2 = dx * dx + dy * dy;
          if (d2 < 0.01) {
            dx = Math.random() - 0.5;
            dy = Math.random() - 0.5;
            d2 = 0.25;
          }
          if (d2 > 90000) continue;
          const f = (900 * alpha) / d2;
          const d = Math.sqrt(d2);
          a.vx -= (dx / d) * f;
          a.vy -= (dy / d) * f;
          b.vx += (dx / d) * f;
          b.vy += (dy / d) * f;
        }
      }
      for (const { a, b } of links) {
        const p = nodes[a];
        const q = nodes[b];
        const dx = q.x - p.x;
        const dy = q.y - p.y;
        const d = Math.sqrt(dx * dx + dy * dy) || 1;
        const f = ((d - 60) / d) * 0.06 * alpha;
        p.vx += dx * f;
        p.vy += dy * f;
        q.vx -= dx * f;
        q.vy -= dy * f;
      }
      for (const n of nodes) {
        n.vx -= n.x * 0.004 * alpha;
        n.vy -= n.y * 0.004 * alpha;
        if (n.fixed) {
          n.vx = n.vy = 0;
          continue;
        }
        n.vx *= 0.6;
        n.vy *= 0.6;
        n.x += n.vx;
        n.y += n.vy;
      }
      alpha = Math.max(0, alpha * 0.985 - 0.0005);
    };

    const draw = () => {
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, W, H);
      ctx.translate(W / 2 + view.x, H / 2 + view.y);
      ctx.scale(view.k, view.k);
      const near = hot >= 0 ? neighbours.get(hot) ?? new Set<number>() : null;
      ctx.lineWidth = 1 / view.k;
      for (const { a, b } of links) {
        const lit = near && (a === hot || b === hot);
        ctx.strokeStyle = lit ? "rgba(255,120,110,0.7)" : near ? "rgba(255,255,255,0.03)" : "rgba(255,120,110,0.13)";
        ctx.beginPath();
        ctx.moveTo(nodes[a].x, nodes[a].y);
        ctx.lineTo(nodes[b].x, nodes[b].y);
        ctx.stroke();
      }
      nodes.forEach((n, i) => {
        const dim = near && i !== hot && !near.has(i);
        ctx.globalAlpha = dim ? 0.15 : 1;
        ctx.fillStyle = color(n.kind);
        if (n.kind === "topic") {
          ctx.shadowColor = color(n.kind);
          ctx.shadowBlur = i === hot ? 18 : 8;
        }
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r * (i === hot ? 1.35 : 1), 0, Math.PI * 2);
        ctx.fill();
        ctx.shadowBlur = 0;
        // Topic names always; item names when they're the focus or a neighbour of it.
        if (!dim && (n.kind === "topic" || i === hot || (near && near.has(i)))) {
          ctx.font = `${n.kind === "topic" ? 600 : 500} ${Math.max(9, 11 / view.k)}px ui-monospace, monospace`;
          ctx.fillStyle = n.kind === "topic" ? "rgba(255,230,222,0.9)" : "rgba(230,215,210,0.85)";
          ctx.textAlign = "center";
          ctx.fillText(n.label.length > 28 ? n.label.slice(0, 27) + "…" : n.label, n.x, n.y - n.r - 5);
        }
      });
      ctx.globalAlpha = 1;
    };

    // While the layout settles, ease the zoom so the whole graph fills about 80% of the view.
    const fit = (instant = false) => {
      if (userMoved || nodes.length === 0) return;
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      for (const n of nodes) {
        x0 = Math.min(x0, n.x - n.r);
        y0 = Math.min(y0, n.y - n.r - 16);
        x1 = Math.max(x1, n.x + n.r);
        y1 = Math.max(y1, n.y + n.r);
      }
      const k = Math.max(0.3, Math.min(2.6, Math.min((W * 0.8) / Math.max(40, x1 - x0), (H * 0.8) / Math.max(40, y1 - y0))));
      const tx = -((x0 + x1) / 2) * k;
      const ty = -((y0 + y1) / 2) * k;
      const e = instant ? 1 : 0.08;
      view.k += (k - view.k) * e;
      view.x += (tx - view.x) * e;
      view.y += (ty - view.y) * e;
    };

    function frame() {
      if (alpha > 0 && !reduced) fit();
      if (alpha > 0 && !reduced) tick();
      else if (reduced && alpha > 0) {
        for (let k = 0; k < 300; k++) tick();
        alpha = 0;
        fit(true);
      }
      draw();
      raf = alpha > 0 || drag ? requestAnimationFrame(frame) : 0;
    }
    function wake() {
      if (!raf) raf = requestAnimationFrame(frame);
    }

    const toWorld = (cx: number, cy: number) => {
      const r = c.getBoundingClientRect();
      return { x: (cx - r.left - W / 2 - view.x) / view.k, y: (cy - r.top - H / 2 - view.y) / view.k };
    };
    const pick = (cx: number, cy: number) => {
      const p = toWorld(cx, cy);
      let best = -1;
      let bd = Infinity;
      nodes.forEach((n, i) => {
        const d = Math.hypot(n.x - p.x, n.y - p.y);
        if (d < n.r + 6 / view.k && d < bd) {
          bd = d;
          best = i;
        }
      });
      return best;
    };

    const onDown = (e: PointerEvent) => {
      c.setPointerCapture(e.pointerId);
      const i = pick(e.clientX, e.clientY);
      if (i >= 0) {
        drag = { i, id: e.pointerId, sx: e.clientX, sy: e.clientY };
        nodes[i].fixed = true;
        alpha = Math.max(alpha, 0.3);
      } else {
        pan = { x: e.clientX, y: e.clientY, vx: view.x, vy: view.y, id: e.pointerId, moved: false };
        userMoved = true;
      }
      wake();
    };
    const onMove = (e: PointerEvent) => {
      if (drag && e.pointerId === drag.id) {
        const p = toWorld(e.clientX, e.clientY);
        nodes[drag.i].x = p.x;
        nodes[drag.i].y = p.y;
        alpha = Math.max(alpha, 0.2);
        wake();
        return;
      }
      if (pan && e.pointerId === pan.id) {
        view.x = pan.vx + e.clientX - pan.x;
        view.y = pan.vy + e.clientY - pan.y;
        if (Math.hypot(e.clientX - pan.x, e.clientY - pan.y) > 3) pan.moved = true;
        draw();
        return;
      }
      const i = pick(e.clientX, e.clientY);
      if (i !== hot) {
        hot = i;
        setHover(i >= 0 ? nodes[i] : null);
        c.style.cursor = i >= 0 ? "pointer" : "grab";
        draw();
      }
    };
    const onUp = (e: PointerEvent) => {
      if (drag && e.pointerId === drag.id) {
        const n = nodes[drag.i];
        n.fixed = false;
        // A click (no real drag) opens the item.
        if (Math.hypot(e.clientX - drag.sx, e.clientY - drag.sy) < 5 && n.href) {
          if (n.external) window.open(n.href, "_blank", "noopener");
          else router.push(n.href);
        }
        drag = null;
      }
      pan = null;
    };
    const onWheel = (e: WheelEvent) => {
      e.preventDefault();
      userMoved = true;
      const k = Math.max(0.3, Math.min(3, view.k * Math.exp(-e.deltaY * 0.0015)));
      const r = c.getBoundingClientRect();
      const mx = e.clientX - r.left - W / 2;
      const my = e.clientY - r.top - H / 2;
      view.x = mx - ((mx - view.x) * k) / view.k;
      view.y = my - ((my - view.y) * k) / view.k;
      view.k = k;
      draw();
    };
    const onLeave = () => {
      if (hot !== -1) {
        hot = -1;
        setHover(null);
        draw();
      }
    };

    const ro = new ResizeObserver(size);
    ro.observe(el);
    size();
    c.addEventListener("pointerdown", onDown);
    c.addEventListener("pointermove", onMove);
    c.addEventListener("pointerup", onUp);
    c.addEventListener("pointercancel", onUp);
    c.addEventListener("pointerleave", onLeave);
    c.addEventListener("wheel", onWheel, { passive: false });
    return () => {
      cancelAnimationFrame(raf);
      ro.disconnect();
      c.removeEventListener("pointerdown", onDown);
      c.removeEventListener("pointermove", onMove);
      c.removeEventListener("pointerup", onUp);
      c.removeEventListener("pointercancel", onUp);
      c.removeEventListener("pointerleave", onLeave);
      c.removeEventListener("wheel", onWheel);
    };
  }, [graph, neighbours, router]);

  if (error) return <p className="text-sm text-zinc-500">Couldn&apos;t load the vault.</p>;
  if (!graph) return <p className="shimmer text-sm">Mapping the vault…</p>;
  const topics = graph.nodes.filter((n) => n.kind === "topic").sort((a, b) => b.deg - a.deg);
  const untagged = graph.nodes.filter((n) => n.kind !== "topic" && n.deg === 0).length;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-zinc-400">
        {(Object.keys(COLORS) as Kind[]).map((k) => (
          <span key={k} className="flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-full" style={{ background: COLORS[k] }} />
            {KIND_LABEL[k]}
          </span>
        ))}
        <span className="hud-label ml-auto text-zinc-600">Drag · scroll to zoom · click to open</span>
      </div>
      <div ref={box} className="relative h-[62vh] min-h-[360px] overflow-hidden rounded-xl border border-zinc-800 bg-black/30">
        <canvas ref={canvas} className="absolute inset-0 h-full w-full touch-none" aria-hidden style={{ cursor: "grab" }} />
        <div className="pointer-events-none absolute top-3 left-3 max-w-[70%]">
          {hover ? (
            <div className="border border-white/10 bg-black/70 px-3 py-2 backdrop-blur">
              <p className="hud-label" style={{ color: COLORS[hover.kind] }}>
                {KIND_LABEL[hover.kind]}
                {hover.kind === "topic" && ` · ${hover.deg} linked`}
              </p>
              <p className="truncate text-sm text-zinc-100">{hover.label}</p>
            </div>
          ) : (
            <p className="hud-label text-zinc-600">
              {topics.length} topics · {graph.nodes.length - topics.length} items{untagged ? ` · ${untagged} without tags` : ""}
            </p>
          )}
        </div>
        {topics.length === 0 && (
          <p className="absolute inset-x-0 bottom-4 text-center text-sm text-zinc-500">Add tags to notes, bookmarks or learning items to connect them into topics.</p>
        )}
      </div>
      <details className="text-sm">
        <summary className="cursor-pointer text-zinc-500">Show as a list</summary>
        <ul className="mt-2 grid gap-2 sm:grid-cols-2">
          {topics.map((t) => {
            const ti = graph.nodes.indexOf(t);
            const items = [...(neighbours.get(ti) ?? [])].map((i) => graph.nodes[i]);
            return (
              <li key={t.id}>
                <p className="font-medium text-zinc-200">{t.label}</p>
                <ul className="mt-0.5 text-xs text-zinc-500">
                  {items.map((n) => (
                    <li key={n.id}>
                      {KIND_LABEL[n.kind]}:{" "}
                      {n.external ? (
                        <a href={n.href} target="_blank" rel="noopener noreferrer" className="underline-offset-2 hover:underline">
                          {n.label}
                        </a>
                      ) : (
                        <Link href={n.href!} className="underline-offset-2 hover:underline">
                          {n.label}
                        </Link>
                      )}
                    </li>
                  ))}
                </ul>
              </li>
            );
          })}
        </ul>
      </details>
    </div>
  );
}
