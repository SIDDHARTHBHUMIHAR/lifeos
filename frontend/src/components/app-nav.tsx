"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { SoundIcon } from "@/components/experience/layer";
import { useExperience } from "@/lib/experience";
import { type Zone, isActive, zones } from "@/lib/zones";

// 24×24 stroke icons, drawn to match the app's thin-line style.
export const Icon = ({ d, className = "h-5 w-5" }: { d: string; className?: string }) => (
  <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d={d} />
  </svg>
);

const icons = {
  more: "M5 12h.01M12 12h.01M19 12h.01",
  logout: "M15 4h3.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H15M10 16l-4-4 4-4M6 12h10",
  cord: "M12 2v9M9.5 11h5v8a2.5 2.5 0 0 1-5 0Z",
};

// Primary destinations: the phone tab bar shows these.
const primary: Zone[] = [zones.dashboard, zones.tasks, zones.calendar, zones.assistant];
// Everything else; the phone shows these under "More".
const secondary: Zone[] = [zones.projects, zones.goals, zones.insights, zones.habits, zones.fitness, zones.finance, zones.knowledge, zones.developer, zones.character, zones.drop, zones.play];

// The desktop sidebar, in groups.
const groups: { title: string; items: Zone[] }[] = [
  { title: "Command", items: primary },
  { title: "Missions", items: [zones.projects, zones.goals, zones.insights, zones.habits] },
  { title: "Life", items: [zones.fitness, zones.finance, zones.knowledge, zones.developer, zones.character] },
  { title: "Utilities", items: [zones.drop, zones.play] },
];

/** The brand mark. Knock on it a few times… */
export function Logo({ size = "md" }: { size?: "md" | "lg" }) {
  const { knock } = useExperience();
  const [spin, setSpin] = useState(0);
  const box = size === "lg" ? "h-10 w-10 rounded-lg" : "h-8 w-8 rounded-md";
  return (
    <span className="flex items-center gap-2.5">
      <span
        key={spin}
        onClick={() => {
          if (knock() >= 3) setSpin((s) => s + 1);
        }}
        className={`logo-mark grid ${box} place-items-center shadow-[0_0_24px_-4px_var(--accent-glow)] ${spin ? "logo-spin" : ""}`}
      >
        <svg viewBox="0 0 24 24" className={size === "lg" ? "h-6 w-6" : "h-5 w-5"} fill="none" stroke="#fff" strokeWidth={2.2} strokeLinecap="round" aria-hidden>
          <path d="M12 3v6M12 15v6M3 12h6M15 12h6M6.3 6.3l2.8 2.8M14.9 14.9l2.8 2.8M17.7 6.3l-2.8 2.8M9.1 14.9l-2.8 2.8" />
        </svg>
      </span>
      <span className={`font-display font-semibold tracking-wide ${size === "lg" ? "text-xl" : "text-[15px]"}`}>
        LIFE<span className="text-[rgb(var(--accent-hi-rgb))]">OS</span>
      </span>
    </span>
  );
}

function NavLink({ zone, pathname, game }: { zone: Zone; pathname: string; game: boolean }) {
  const active = isActive(pathname, zone);
  const { sfx } = useExperience();
  return (
    <Link
      href={zone.href}
      onClick={() => sfx("nav")}
      aria-current={active ? "page" : undefined}
      title={`${zone.label} · ${zone.codename}`}
      style={{ "--zone-rgb": zone.rgb } as React.CSSProperties}
      className={`group relative flex items-center gap-3 rounded-md px-3 py-1.5 text-sm transition-colors ${
        active ? "nav-active font-medium text-white" : "text-zinc-400 hover:bg-white/[0.035] hover:text-zinc-100"
      }`}
    >
      <span className="transition-transform duration-200 group-hover:scale-110" style={active ? { color: `rgb(${zone.rgb})` } : undefined}>
        <Icon d={zone.icon} />
      </span>
      <span className="min-w-0 flex-1 truncate">{game ? <span className="hud-label !text-[10.5px] !tracking-[0.08em]">{zone.short ?? zone.codename}</span> : zone.label}</span>
      {!game && <span className="hud-label text-[9px] text-zinc-700 opacity-0 transition-opacity group-hover:opacity-100">{zone.code}</span>}
    </Link>
  );
}

// Sidebar is the desktop navigation (lg and up).
export function Sidebar({ email, onLogout, bell }: { email: string; onLogout: () => void; bell: React.ReactNode }) {
  const pathname = usePathname();
  const { game, setGame, sound, setSound } = useExperience();
  const nav = useRef<HTMLElement>(null);
  const glider = useRef<HTMLSpanElement>(null);

  // One indicator glides (with a spring) to whichever item is current.
  useEffect(() => {
    const n = nav.current;
    const g = glider.current;
    if (!n || !g) return;
    const place = () => {
      const a = n.querySelector<HTMLElement>('a[aria-current="page"]');
      if (!a) {
        g.style.opacity = "0";
        return;
      }
      const rgb = a.style.getPropertyValue("--zone-rgb");
      g.style.opacity = "1";
      g.style.top = `${a.offsetTop + a.offsetHeight * 0.22}px`;
      g.style.height = `${a.offsetHeight * 0.56}px`;
      g.style.background = `rgb(${rgb})`;
      g.style.boxShadow = `0 0 12px rgb(${rgb})`;
    };
    place();
    const ro = new ResizeObserver(place);
    ro.observe(n);
    return () => ro.disconnect();
  }, [pathname]);
  return (
    <aside className="fixed inset-y-0 left-0 z-30 hidden w-60 flex-col border-r border-[rgb(255_70_80/0.08)] bg-[#0a0405]/75 backdrop-blur-xl lg:flex">
      <div className="flex h-16 items-center justify-between px-5">
        <Link href="/dashboard" aria-label="LifeOS home">
          <Logo />
        </Link>
        {bell}
      </div>
      <nav ref={nav} className="sidebar-nav relative flex-1 overflow-y-auto px-4 pb-4" aria-label="Main">
        <span ref={glider} className="nav-glider" style={{ opacity: 0 }} aria-hidden />
        {groups.map((g) => (
          <div key={g.title} className="mt-3 first:mt-0">
            <p className="hud-label px-3 pb-1.5 text-zinc-600">{g.title}</p>
            <div className="flex flex-col gap-0.5">
              {g.items.map((z) => (
                <NavLink key={z.href} zone={z} pathname={pathname} game={game} />
              ))}
            </div>
          </div>
        ))}
      </nav>
      <div className="border-t border-white/[0.05] px-4 py-3">
        <NavLink zone={zones.settings} pathname={pathname} game={game} />
        <div className="mt-2 flex items-center gap-1 px-1">
          <button
            onClick={() => setGame(!game)}
            aria-pressed={game}
            className={`hud-label flex flex-1 items-center gap-2 rounded-md px-2 py-2 transition-colors ${game ? "bg-[rgb(var(--accent-rgb)/0.15)] text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-500 hover:text-zinc-200"}`}
            title="Or pull the cord"
          >
            <Icon d={icons.cord} className="h-4 w-4" />
            Game mode {game ? "on" : "off"}
          </button>
          <button
            onClick={() => setSound(!sound)}
            aria-pressed={sound}
            aria-label={sound ? "Turn interface sounds off" : "Turn interface sounds on"}
            title={sound ? "Sounds on" : "Sounds off"}
            className={`rounded-md p-2 ${sound ? "text-[rgb(var(--accent-hi-rgb))]" : "text-zinc-500 hover:text-zinc-200"}`}
          >
            <SoundIcon on={sound} />
          </button>
        </div>
        <div className="mt-2 flex items-center gap-3 rounded-md px-3 py-2">
          <span className="grid h-7 w-7 shrink-0 place-items-center rounded-md bg-gradient-to-br from-[rgb(var(--accent-deep-rgb))] to-[rgb(var(--accent-hi-rgb))] text-xs font-semibold text-white">
            {email.slice(0, 1).toUpperCase()}
          </span>
          <span className="min-w-0 flex-1 truncate text-xs text-zinc-500" title={email}>
            {email}
          </span>
          <button onClick={onLogout} aria-label="Sign out" title="Sign out" className="text-zinc-500 hover:text-red-400">
            <Icon d={icons.logout} className="h-4 w-4" />
          </button>
        </div>
      </div>
    </aside>
  );
}

// MobileNav is the bottom tab bar plus a "More" sheet, shown below the lg breakpoint.
export function MobileNav({ onLogout }: { onLogout: () => void }) {
  const pathname = usePathname();
  const { game, setGame, sound, setSound, sfx } = useExperience();
  const [open, setOpen] = useState(false);
  const moreActive = [...secondary, zones.settings].some((z) => isActive(pathname, z));

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const tab = "relative flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] transition-colors";
  const dot = (rgb: string) => <span className="absolute top-0 h-0.5 w-8" style={{ background: `rgb(${rgb})`, boxShadow: `0 0 12px rgb(${rgb})` }} />;
  return (
    <>
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="More">
          <button className="absolute inset-0 animate-fade bg-black/70 backdrop-blur-sm" aria-label="Close menu" onClick={() => setOpen(false)} />
          <div className="absolute inset-x-0 bottom-0 max-h-[85dvh] animate-rise overflow-y-auto rounded-t-xl border-t border-[rgb(var(--accent-rgb)/0.25)] bg-[#0d0506]/95 px-4 pt-3 pb-[calc(4.5rem+env(safe-area-inset-bottom))] backdrop-blur-xl">
            <div className="mx-auto mb-3 h-1 w-10 rounded-full bg-zinc-700" />
            <p className="hud-label mb-2 px-1 text-zinc-600">Zones</p>
            <ul className="grid grid-cols-3 gap-2">
              {[...secondary, zones.settings].map((z) => {
                const active = isActive(pathname, z);
                return (
                  <li key={z.href}>
                    <Link
                      href={z.href}
                      onClick={() => {
                        setOpen(false);
                        sfx("nav");
                      }}
                      aria-current={active ? "page" : undefined}
                      style={{ "--tile-rgb": z.rgb } as React.CSSProperties}
                      className={`zone-tile flex flex-col items-center gap-1 px-2 py-3 text-xs ${active ? "text-white" : "text-zinc-300"}`}
                    >
                      <span className="zone-icon">
                        <Icon d={z.icon} className="h-6 w-6" />
                      </span>
                      {z.label}
                      <span className="hud-label zone-code text-[8px]">{z.code}</span>
                    </Link>
                  </li>
                );
              })}
            </ul>
            <div className="mt-3 grid grid-cols-3 gap-2">
              <button
                onClick={() => {
                  setOpen(false);
                  setGame(!game);
                }}
                aria-pressed={game}
                className={`col-span-1 flex flex-col items-center gap-1 rounded-md px-2 py-3 text-xs ${game ? "bg-[rgb(var(--accent-rgb)/0.2)] text-[rgb(var(--accent-hi-rgb))]" : "bg-white/[0.03] text-zinc-300"}`}
              >
                <Icon d={icons.cord} className="h-6 w-6" />
                Game mode
              </button>
              <button
                onClick={() => setSound(!sound)}
                aria-pressed={sound}
                className={`flex flex-col items-center gap-1 rounded-md px-2 py-3 text-xs ${sound ? "bg-[rgb(var(--accent-rgb)/0.2)] text-[rgb(var(--accent-hi-rgb))]" : "bg-white/[0.03] text-zinc-300"}`}
              >
                <SoundIcon on={sound} className="h-6 w-6" />
                Sound {sound ? "on" : "off"}
              </button>
              <button
                onClick={() => {
                  setOpen(false);
                  onLogout();
                }}
                className="flex w-full flex-col items-center gap-1 rounded-md bg-white/[0.03] px-2 py-3 text-xs text-red-400"
              >
                <Icon d={icons.logout} className="h-6 w-6" />
                Sign out
              </button>
            </div>
          </div>
        </div>
      )}
      <nav
        aria-label="Main"
        className="fixed inset-x-0 bottom-0 z-50 flex border-t border-[rgb(255_70_80/0.1)] bg-[#0a0405]/85 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden"
      >
        {primary.map((z) => {
          const active = isActive(pathname, z);
          return (
            <Link
              key={z.href}
              href={z.href}
              onClick={() => {
                setOpen(false);
                sfx("nav");
              }}
              aria-current={active ? "page" : undefined}
              className={`${tab} ${active ? "text-white" : "text-zinc-500"}`}
            >
              {active && dot(z.rgb)}
              <span style={active ? { color: `rgb(${z.rgb})` } : undefined}>
                <Icon d={z.icon} className={`h-6 w-6 transition-transform ${active ? "scale-110" : ""}`} />
              </span>
              {game ? <span className="hud-label !text-[8px]">{z.code}</span> : z.label}
            </Link>
          );
        })}
        <button onClick={() => setOpen((o) => !o)} aria-expanded={open} className={`${tab} ${open || moreActive ? "text-white" : "text-zinc-500"}`}>
          {moreActive && !open && dot("255 77 77")}
          <Icon d={icons.more} className="h-6 w-6" />
          More
        </button>
      </nav>
    </>
  );
}
