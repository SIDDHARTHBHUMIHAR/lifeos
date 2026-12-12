"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

type Item = { href: string; label: string; icon: React.ReactNode; match?: string };

// 24×24 stroke icons, drawn to match the app's thin-line style.
const Icon = ({ d }: { d: string }) => (
  <svg viewBox="0 0 24 24" className="h-6 w-6" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" aria-hidden>
    <path d={d} />
  </svg>
);

const icons = {
  home: "M3 11.5 12 4l9 7.5M5.5 9.5V20h13V9.5",
  tasks: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2",
  calendar: "M4 6.5A1.5 1.5 0 0 1 5.5 5h13A1.5 1.5 0 0 1 20 6.5v12a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18.5ZM4 10h16M8 3v4M16 3v4",
  assistant: "M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8ZM18.5 15l.9 2.1 2.1.9-2.1.9-.9 2.1-.9-2.1-2.1-.9 2.1-.9Z",
  more: "M5 12h.01M12 12h.01M19 12h.01",
};

// Primary destinations: the phone tab bar shows these; desktop shows everything.
const primary: Item[] = [
  { href: "/dashboard", label: "Home", icon: <Icon d={icons.home} /> },
  { href: "/tasks", label: "Tasks", icon: <Icon d={icons.tasks} /> },
  { href: "/calendar", label: "Calendar", icon: <Icon d={icons.calendar} /> },
  { href: "/assistant", label: "Assistant", icon: <Icon d={icons.assistant} /> },
];

const secondary: { href: string; label: string; match?: string }[] = [
  { href: "/projects", label: "Projects" },
  { href: "/goals", label: "Goals" },
  { href: "/insights", label: "Insights" },
  { href: "/habits", label: "Habits" },
  { href: "/finance", label: "Finance" },
  { href: "/knowledge", label: "Knowledge" },
  { href: "/developer", label: "Developer" },
  { href: "/settings/profile", label: "Settings", match: "/settings" },
];

const desktop = [{ href: "/assistant", label: "Assistant" }, ...primary.slice(1, 3), ...secondary];

function isActive(pathname: string, href: string, match?: string) {
  const base = match ?? href;
  return pathname === base || pathname.startsWith(base + "/");
}

export function DesktopNav() {
  const pathname = usePathname();
  return (
    <nav className="hidden min-w-0 items-center gap-4 text-sm lg:flex xl:gap-5" aria-label="Main">
      {desktop.map((i) => {
        const active = isActive(pathname, i.href, "match" in i ? i.match : undefined);
        return (
          <Link
            key={i.href}
            href={i.href}
            aria-current={active ? "page" : undefined}
            className={active ? "font-medium text-zinc-900 dark:text-zinc-100" : "text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100"}
          >
            {i.label}
          </Link>
        );
      })}
    </nav>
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

  const tab = "flex min-h-14 flex-1 flex-col items-center justify-center gap-0.5 text-[11px]";
  return (
    <>
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="More">
          <button className="absolute inset-0 bg-black/30" aria-label="Close menu" onClick={() => setOpen(false)} />
          <div className="absolute inset-x-0 bottom-0 rounded-t-2xl border-t border-zinc-200 bg-[var(--background)] px-4 pt-3 pb-[calc(4.5rem+env(safe-area-inset-bottom))] dark:border-zinc-800">
            <div className="mx-auto mb-3 h-1 w-10 rounded-full bg-zinc-300 dark:bg-zinc-700" />
            <ul className="grid grid-cols-2 gap-1">
              {secondary.map((i) => (
                <li key={i.href}>
                  <Link
                    href={i.href}
                    onClick={() => setOpen(false)}
                    aria-current={isActive(pathname, i.href, i.match) ? "page" : undefined}
                    className={`block rounded-lg px-3 py-3 text-sm ${isActive(pathname, i.href, i.match) ? "bg-zinc-100 font-medium dark:bg-zinc-900" : "hover:bg-zinc-50 dark:hover:bg-zinc-900/60"}`}
                  >
                    {i.label}
                  </Link>
                </li>
              ))}
              <li>
                <button
                  onClick={() => {
                    setOpen(false);
                    onLogout();
                  }}
                  className="block w-full rounded-lg px-3 py-3 text-left text-sm text-red-600 hover:bg-zinc-50 dark:text-red-400 dark:hover:bg-zinc-900/60"
                >
                  Sign out
                </button>
              </li>
            </ul>
          </div>
        </div>
      )}
      <nav
        aria-label="Main"
        className="fixed inset-x-0 bottom-0 z-50 flex border-t border-zinc-200 bg-[var(--background)]/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden dark:border-zinc-800"
      >
        {primary.map((i) => {
          const active = isActive(pathname, i.href);
          return (
            <Link
              key={i.href}
              href={i.href}
              onClick={() => setOpen(false)}
              aria-current={active ? "page" : undefined}
              className={`${tab} ${active ? "text-zinc-900 dark:text-zinc-100" : "text-zinc-500"}`}
            >
              {i.icon}
              {i.label}
            </Link>
          );
        })}
        <button onClick={() => setOpen((o) => !o)} aria-expanded={open} className={`${tab} ${open || moreActive ? "text-zinc-900 dark:text-zinc-100" : "text-zinc-500"}`}>
          <Icon d={icons.more} />
          More
        </button>
      </nav>
    </>
  );
}
