"use client";

// The Zone Wheel: every zone on a ring around the centre of the screen. Open it with the
// button in the corner or the "z" key; point at (or arrow to) a zone to preview it, click or
// press Enter to warp there.

import { usePathname, useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { useExperience } from "@/lib/experience";
import { isActive, zoneList } from "@/lib/zones";

const typingIn = (t: EventTarget | null) => {
  const el = t as HTMLElement | null;
  return !!el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.tagName === "SELECT" || el.isContentEditable);
};

export function ZoneWheel() {
  const router = useRouter();
  const pathname = usePathname();
  const { sfx } = useExperience();
  const [open, setOpen] = useState(false);
  const [sel, setSel] = useState(0);
  const here = zoneList.findIndex((z) => isActive(pathname, z));

  const toggle = useCallback(
    (on: boolean) => {
      setOpen(on);
      if (on) setSel(Math.max(0, here));
      sfx(on ? "click" : "tick");
    },
    [here, sfx],
  );

  const go = useCallback(
    (i: number) => {
      setOpen(false);
      sfx("nav");
      router.push(zoneList[i].href);
    },
    [router, sfx],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!open) {
        if (e.key === "z" && !typingIn(e.target) && !e.metaKey && !e.ctrlKey && !e.altKey) toggle(true);
        return;
      }
      const n = zoneList.length;
      if (e.key === "Escape" || e.key === "z") toggle(false);
      else if (e.key === "ArrowRight" || e.key === "ArrowDown") setSel((s) => (s + 1) % n);
      else if (e.key === "ArrowLeft" || e.key === "ArrowUp") setSel((s) => (s - 1 + n) % n);
      else if (e.key === "Enter") go(sel);
      else return;
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, sel, toggle, go]);

  // eslint-disable-next-line react-hooks/set-state-in-effect -- close when the route changes
  useEffect(() => setOpen(false), [pathname]);

  const z = zoneList[sel];
  const n = zoneList.length;

  return (
    <>
      <button
        type="button"
        data-magnetic
        onClick={() => toggle(!open)}
        aria-expanded={open}
        aria-label="Zone wheel: jump to any zone (z)"
        title="Zone wheel (z)"
        className="wheel-fab fixed right-6 bottom-6 z-[60] hidden h-12 w-12 place-items-center rounded-full lg:grid"
      >
        <svg viewBox="0 0 24 24" className={`h-6 w-6 transition-transform duration-500 ${open ? "rotate-[135deg]" : ""}`} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" aria-hidden>
          <circle cx="12" cy="12" r="8.5" strokeDasharray="3 2.4" />
          <path d="M12 8v8M8 12h8" />
        </svg>
      </button>

      {open && (
        <div className="fixed inset-0 z-[94] grid place-items-center" role="dialog" aria-modal="true" aria-label="Zone wheel">
          <button className="absolute inset-0 animate-fade bg-black/75 backdrop-blur-sm" aria-label="Close" onClick={() => toggle(false)} />
          <div className="wheel relative h-[min(84vh,560px)] w-[min(84vh,560px)]">
            <div className="wheel-ring absolute inset-[12%] rounded-full" aria-hidden />
            <div className="absolute inset-[30%] grid place-items-center rounded-full text-center" aria-live="polite">
              <div key={z.href} className="toast-in px-2">
                <p className="hud-label" style={{ color: `rgb(${z.rgb})` }}>
                  {z.code} · {z.label}
                </p>
                <p className="font-display mt-1 text-xl leading-tight font-semibold text-white">{z.codename}</p>
                <p className="mt-1 text-xs text-zinc-500">{z.tagline}</p>
              </div>
            </div>
            <ul role="listbox" aria-label="Zones" aria-activedescendant={`wheel-${sel}`}>
              {zoneList.map((zone, i) => {
                const a = (i / n) * Math.PI * 2 - Math.PI / 2;
                const x = 50 + Math.cos(a) * 40;
                const y = 50 + Math.sin(a) * 40;
                const current = i === here;
                return (
                  <li
                    key={zone.href}
                    id={`wheel-${i}`}
                    role="option"
                    aria-selected={i === sel}
                    className="wheel-item absolute"
                    style={{ left: `${x}%`, top: `${y}%`, "--dx": `${50 - x}%`, "--dy": `${50 - y}%`, animationDelay: `${i * 22}ms` } as React.CSSProperties}
                  >
                    <button
                      onMouseEnter={() => setSel(i)}
                      onFocus={() => setSel(i)}
                      onClick={() => go(i)}
                      aria-label={`${zone.label}, ${zone.codename}${current ? " (you are here)" : ""}`}
                      className={`grid h-12 w-12 -translate-x-1/2 -translate-y-1/2 place-items-center rounded-full border transition-all duration-300 sm:h-14 sm:w-14 ${
                        i === sel ? "scale-125 bg-black" : "bg-black/60"
                      }`}
                      style={{
                        borderColor: `rgb(${zone.rgb} / ${i === sel ? 0.9 : 0.3})`,
                        color: `rgb(${zone.rgb})`,
                        boxShadow: i === sel ? `0 0 24px rgb(${zone.rgb} / 0.6)` : "none",
                      }}
                    >
                      <svg viewBox="0 0 24 24" className="h-5 w-5 sm:h-6 sm:w-6" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                        <path d={zone.icon} />
                      </svg>
                      {current && <span className="absolute -bottom-1 h-1 w-1 rounded-full bg-white" />}
                    </button>
                  </li>
                );
              })}
            </ul>
          </div>
          <p className="hud-label absolute bottom-8 text-zinc-500">← → to aim · Enter to warp · Esc to close</p>
        </div>
      )}
    </>
  );
}
