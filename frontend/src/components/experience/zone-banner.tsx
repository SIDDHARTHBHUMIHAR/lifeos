"use client";

// The strip above every page: which zone you're in, its sector code and a one-line purpose.
// It also tints the page (the --zone-rgb variable) and counts the visit for the map.

import { usePathname } from "next/navigation";
import { useEffect } from "react";
import { useExperience } from "@/lib/experience";
import { zoneFor, zoneList } from "@/lib/zones";

const mapped = zoneList.map((z) => z.href);

export function useZone() {
  const pathname = usePathname();
  return zoneFor(pathname);
}

export function ZoneBanner() {
  const zone = useZone();
  const { visit, game } = useExperience();

  useEffect(() => {
    if (zone) visit(zone.href, mapped);
  }, [zone, visit]);

  if (!zone || zone.href === "/dashboard") return null;
  const n = zoneList.indexOf(zone) + 1;
  return (
    <div className="zone-banner mb-5 flex items-center gap-3" aria-hidden>
      <svg viewBox="0 0 24 24" className="zone-glyph h-4 w-4 shrink-0" fill="none" stroke="currentColor" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round">
        <path d={zone.icon} />
      </svg>
      <span className="hud-label whitespace-nowrap text-zinc-400">
        <span className="text-zinc-600">Zone {String(n).padStart(2, "0")} · </span>
        {zone.codename}
      </span>
      <span className="zone-rule h-px min-w-6 flex-1" />
      <span className="hud-label hidden whitespace-nowrap text-zinc-600 sm:inline">{game ? `Sector ${zone.code}` : zone.tagline}</span>
    </div>
  );
}
