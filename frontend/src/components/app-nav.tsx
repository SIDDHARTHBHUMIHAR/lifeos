"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

type Item = { href: string; label: string; icon: string; match?: string };

// 24×24 stroke icons, drawn to match the app's thin-line style.
const Icon = ({ d, className = "h-5 w-5" }: { d: string; className?: string }) => (
  <svg viewBox="0 0 24 24" className={className} fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d={d} />
  </svg>
);

const icons = {
  home: "M3 11.5 12 4l9 7.5M5.5 9.5V20h13V9.5",
  tasks: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2",
  calendar: "M4 6.5A1.5 1.5 0 0 1 5.5 5h13A1.5 1.5 0 0 1 20 6.5v12a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18.5ZM4 10h16M8 3v4M16 3v4",
  assistant: "M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8ZM18.5 15l.9 2.1 2.1.9-2.1.9-.9 2.1-.9-2.1-2.1-.9 2.1-.9Z",
  projects: "M3 7.5A1.5 1.5 0 0 1 4.5 6H9l2 2h8.5A1.5 1.5 0 0 1 21 9.5v8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5Z",
  goals: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18ZM12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM12 12h.01",
  insights: "M4 20V10M10 20V4M16 20v-7M22 20H2",
  habits: "M12 20s-7-4.4-7-10a4 4 0 0 1 7-2.6A4 4 0 0 1 19 10c0 5.6-7 10-7 10Z",
  fitness: "M3 12h4l2-5 4 10 2-5h6",
  play: "M7.5 6h9A4.5 4.5 0 0 1 21 10.5v3.4a3.1 3.1 0 0 1-5.6 1.8L14 14h-4l-1.4 1.7A3.1 3.1 0 0 1 3 13.9v-3.4A4.5 4.5 0 0 1 7.5 6ZM7 9v4M5 11h4M15.5 10.5h.01M17.5 12.5h.01",
  drop: "M12 3v12M7 10l5 5 5-5M4 17v2.5A1.5 1.5 0 0 0 5.5 21h13a1.5 1.5 0 0 0 1.5-1.5V17",
  finance: "M3 7h18v12H3ZM3 11h18M7 15h3",
  knowledge: "M4 5.5A1.5 1.5 0 0 1 5.5 4H11v16H5.5A1.5 1.5 0 0 1 4 18.5ZM13 4h5.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H13Z",
  developer: "M8 8l-4 4 4 4M16 8l4 4-4 4M13.5 5l-3 14",
  settings: "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7 7 0 0 1-2 1.2L14.8 21h-4l-.3-2a7 7 0 0 1-2-1.2l-1.9.7-2-3.4 1.6-1.2a7 7 0 0 1 0-2.3L4.6 10.4l2-3.4 1.9.7a7 7 0 0 1 2-1.2l.3-2h4l.3 2a7 7 0 0 1 2 1.2l1.9-.7 2 3.4-1.6 1.2a7 7 0 0 1 0 2.3Z",
  more: "M5 12h.01M12 12h.01M19 12h.01",
  logout: "M15 4h3.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H15M10 16l-4-4 4-4M6 12h10",
};

// Primary destinations: the phone tab bar shows these.
const primary: Item[] = [
  { href: "/dashboard", label: "Home", icon: icons.home },
  { href: "/tasks", label: "Tasks", icon: icons.tasks },
  { href: "/calendar", label: "Calendar", icon: icons.calendar },
  { href: "/assistant", label: "Assistant", icon: icons.assistant },
];

const secondary: Item[] = [
  { href: "/projects", label: "Projects", icon: icons.projects },
  { href: "/goals", label: "Goals", icon: icons.goals },
  { href: "/insights", label: "Insights", icon: icons.insights },
  { href: "/habits", label: "Habits", icon: icons.habits },
  { href: "/fitness", label: "Fitness", icon: icons.fitness },
  { href: "/finance", label: "Finance", icon: icons.finance },
  { href: "/knowledge", label: "Knowledge", icon: icons.knowledge },
  { href: "/developer", label: "Developer", icon: icons.developer },
  { href: "/drop", label: "Drop", icon: icons.drop },
  { href: "/play", label: "Play", icon: icons.play },
  { href: "/settings/profile", label: "Settings", icon: icons.settings, match: "/settings" },
];

// The desktop sidebar, in groups.
const groups: { title: string; items: Item[] }[] = [
  { title: "Today", items: primary },
  { title: "Plan", items: secondary.slice(0, 4) },
  { title: "Life", items: secondary.slice(4, 10) },
];

function isActive(pathname: string, href: string, match?: string) {
  const base = match ?? href;
  return pathname === base || pathname.startsWith(base + "/");
}

export function Logo({ size = "md" }: { size?: "md" | "lg" }) {
  const box = size === "lg" ? "h-10 w-10 rounded-xl" : "h-8 w-8 rounded-lg";
  return (
    <span className="flex items-center gap-2.5">
      <span className={`logo-mark grid ${box} place-items-center shadow-[0_0_24px_-4px_var(--accent-glow)]`}>
        <svg viewBox="0 0 24 24" className={size === "lg" ? "h-6 w-6" : "h-5 w-5"} fill="none" stroke="#fff" strokeWidth={2.2} strokeLinecap="round" aria-hidden>
          <path d="M12 3v6M12 15v6M3 12h6M15 12h6M6.3 6.3l2.8 2.8M14.9 14.9l2.8 2.8M17.7 6.3l-2.8 2.8M9.1 14.9l-2.8 2.8" />
        </svg>
      </span>
      <span className={`font-semibold tracking-tight ${size === "lg" ? "text-xl" : "text-[15px]"}`}>LifeOS</span>
    </span>
  );
}

function NavLink({ item, pathname }: { item: Item; pathname: string }) {
  const active = isActive(pathname, item.href, item.match);
  return (
    <Link
      href={item.href}
      aria-current={active ? "page" : undefined}
      className={`group relative flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors ${
        active ? "nav-active font-medium text-white" : "text-zinc-400 hover:bg-white/[0.04] hover:text-zinc-100"
      }`}
    >
      <span className={`transition-transform duration-200 group-hover:scale-110 ${active ? "text-violet-300" : ""}`}>
        <Icon d={item.icon} />
      </span>
      {item.label}
    </Link>
  );
}

// Sidebar is the desktop navigation (lg and up).
export function Sidebar({ email, onLogout, bell }: { email: string; onLogout: () => void; bell: React.ReactNode }) {
  const pathname = usePathname();
  return (
    <aside className="fixed inset-y-0 left-0 z-30 hidden w-60 flex-col border-r border-white/[0.06] bg-[#07070d]/70 backdrop-blur-xl lg:flex">
      <div className="flex h-16 items-center justify-between px-5">
        <Link href="/dashboard" aria-label="LifeOS home">
          <Logo />
        </Link>
        {bell}
      </div>
      <nav className="flex-1 overflow-y-auto px-4 pb-4" aria-label="Main">
        {groups.map((g) => (
          <div key={g.title} className="mt-4 first:mt-1">
            <p className="px-3 pb-1.5 text-[10px] font-medium uppercase tracking-[0.14em] text-zinc-600">{g.title}</p>
            <div className="flex flex-col gap-0.5">
              {g.items.map((i) => (
                <NavLink key={i.href} item={i} pathname={pathname} />
              ))}
            </div>
          </div>
        ))}
      </nav>
      <div className="border-t border-white/[0.06] p-4">
        <NavLink item={secondary[10]} pathname={pathname} />
        <div className="mt-2 flex items-center gap-3 rounded-lg px-3 py-2">
          <span className="grid h-7 w-7 shrink-0 place-items-center rounded-full bg-gradient-to-br from-violet-500 to-cyan-400 text-xs font-semibold text-white">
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
  const [open, setOpen] = useState(false);
  const moreActive = secondary.some((i) => isActive(pathname, i.href, i.match));

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open]);

  const tab = "relative flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[11px] transition-colors";
  const dot = <span className="absolute top-1.5 h-1 w-6 rounded-full bg-gradient-to-r from-violet-500 to-cyan-400 shadow-[0_0_10px_#8b5cf6]" />;
  return (
    <>
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="More">
          <button className="absolute inset-0 animate-fade bg-black/60 backdrop-blur-sm" aria-label="Close menu" onClick={() => setOpen(false)} />
          <div className="absolute inset-x-0 bottom-0 animate-rise rounded-t-3xl border-t border-white/10 bg-[#0b0b14]/95 px-4 pt-3 pb-[calc(4.5rem+env(safe-area-inset-bottom))] backdrop-blur-xl">
            <div className="mx-auto mb-4 h-1 w-10 rounded-full bg-zinc-700" />
            <ul className="grid grid-cols-3 gap-2">
              {secondary.map((i) => {
                const active = isActive(pathname, i.href, i.match);
                return (
                  <li key={i.href}>
                    <Link
                      href={i.href}
                      onClick={() => setOpen(false)}
                      aria-current={active ? "page" : undefined}
                      className={`flex flex-col items-center gap-1.5 rounded-2xl px-2 py-3 text-xs ${
                        active ? "nav-active text-white" : "bg-white/[0.03] text-zinc-400 hover:text-zinc-100"
                      }`}
                    >
                      <Icon d={i.icon} className="h-6 w-6" />
                      {i.label}
                    </Link>
                  </li>
                );
              })}
              <li>
                <button
                  onClick={() => {
                    setOpen(false);
                    onLogout();
                  }}
                  className="flex w-full flex-col items-center gap-1.5 rounded-2xl bg-white/[0.03] px-2 py-3 text-xs text-red-400"
                >
                  <Icon d={icons.logout} className="h-6 w-6" />
                  Sign out
                </button>
              </li>
            </ul>
          </div>
        </div>
      )}
      <nav
        aria-label="Main"
        className="fixed inset-x-0 bottom-0 z-50 flex border-t border-white/[0.07] bg-[#07070d]/80 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl lg:hidden"
      >
        {primary.map((i) => {
          const active = isActive(pathname, i.href);
          return (
            <Link
              key={i.href}
              href={i.href}
              onClick={() => setOpen(false)}
              aria-current={active ? "page" : undefined}
              className={`${tab} ${active ? "text-white" : "text-zinc-500"}`}
            >
              {active && dot}
              <Icon d={i.icon} className={`h-6 w-6 transition-transform ${active ? "scale-110 text-violet-300" : ""}`} />
              {i.label}
            </Link>
          );
        })}
        <button onClick={() => setOpen((o) => !o)} aria-expanded={open} className={`${tab} ${open || moreActive ? "text-white" : "text-zinc-500"}`}>
          {moreActive && !open && dot}
          <Icon d={icons.more} className="h-6 w-6" />
          More
        </button>
      </nav>
    </>
  );
}
