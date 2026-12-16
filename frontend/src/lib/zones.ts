// Zones: every module is a destination with its own codename, tint and emblem, so the app reads
// like one world instead of a list of pages. Navigation, the page banner, the Command Center
// map and the command palette all come from this table.

export type Zone = {
  href: string;
  match?: string; // path prefix when it differs from href
  label: string; // the plain name
  codename: string; // the in-world name
  short?: string; // a shorter in-world name where space is tight
  code: string; // short sector code shown on the HUD
  tagline: string;
  rgb: string; // tint as "r g b"
  icon: string; // 24×24 stroke path
};

const I = {
  home: "M3 11.5 12 4l9 7.5M5.5 9.5V20h13V9.5M10 20v-5h4v5",
  tasks: "M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2",
  calendar: "M4 6.5A1.5 1.5 0 0 1 5.5 5h13A1.5 1.5 0 0 1 20 6.5v12a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 18.5ZM4 10h16M8 3v4M16 3v4",
  assistant: "M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8ZM18.5 15l.9 2.1 2.1.9-2.1.9-.9 2.1-.9-2.1-2.1-.9 2.1-.9Z",
  projects: "M12 2.5 21 7v10l-9 4.5L3 17V7ZM3 7l9 4.5L21 7M12 11.5V21.5",
  goals: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18ZM12 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM12 12h.01M12 3v3M21 12h-3",
  insights: "M3 12h3l3-8 4 16 3-8h5",
  habits: "M12 22c4.4 0 7-2.9 7-6.8 0-3.6-2.4-5.6-3.6-8.7-.4 1.9-1.3 3-2.4 3.6C13 7 12.2 4.2 9.5 2c.3 3.6-1.7 5.4-3.3 7.6A7.6 7.6 0 0 0 5 15.2C5 19.1 7.6 22 12 22Z",
  fitness: "M6.5 6.5v11M17.5 6.5v11M3.5 9v6M20.5 9v6M6.5 12h11",
  finance: "M12 3 3 7.5h18ZM5 10v7M9.5 10v7M14.5 10v7M19 10v7M3 20.5h18",
  knowledge: "M5 4.5h11A3 3 0 0 1 19 7.5V20H8a3 3 0 0 1-3-3ZM5 17a3 3 0 0 1 3-3h11M9 8h6",
  developer: "M8 8l-4 4 4 4M16 8l4 4-4 4M13.5 5l-3 14",
  character: "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM4.5 21a7.5 7.5 0 0 1 15 0M12 15.5v2M10.5 17h3",
  drop: "M12 3v12M7 10l5 5 5-5M4 17v2.5A1.5 1.5 0 0 0 5.5 21h13a1.5 1.5 0 0 0 1.5-1.5V17",
  play: "M7.5 6h9A4.5 4.5 0 0 1 21 10.5v3.4a3.1 3.1 0 0 1-5.6 1.8L14 14h-4l-1.4 1.7A3.1 3.1 0 0 1 3 13.9v-3.4A4.5 4.5 0 0 1 7.5 6ZM7 9v4M5 11h4M15.5 10.5h.01M17.5 12.5h.01",
  settings:
    "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6ZM19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7 7 0 0 1-2 1.2L14.8 21h-4l-.3-2a7 7 0 0 1-2-1.2l-1.9.7-2-3.4 1.6-1.2a7 7 0 0 1 0-2.3L4.6 10.4l2-3.4 1.9.7a7 7 0 0 1 2-1.2l.3-2h4l.3 2a7 7 0 0 1 2 1.2l1.9-.7 2 3.4-1.6 1.2a7 7 0 0 1 0 2.3Z",
};

export const zones = {
  dashboard: { href: "/dashboard", label: "Home", codename: "Command Center", code: "HQ", tagline: "Everything that matters today, at a glance.", rgb: "220 31 58", icon: I.home },
  tasks: { href: "/tasks", label: "Tasks", codename: "Active Operations", short: "Active Ops", code: "OPS", tagline: "Missions in progress. Clear the board.", rgb: "255 77 77", icon: I.tasks },
  calendar: { href: "/calendar", label: "Calendar", codename: "Timeline Center", code: "TML", tagline: "What's coming, and when.", rgb: "244 63 94", icon: I.calendar },
  assistant: { href: "/assistant", label: "Assistant", codename: "The Oracle", code: "ORC", tagline: "Ask, plan and delegate.", rgb: "255 107 61", icon: I.assistant },
  projects: { href: "/projects", label: "Projects", codename: "Mission Control", code: "MSN", tagline: "Long campaigns, tracked to the finish.", rgb: "230 57 70", icon: I.projects },
  goals: { href: "/goals", label: "Goals", codename: "Objectives", code: "OBJ", tagline: "Where you're headed, and how far you've come.", rgb: "245 158 11", icon: I.goals },
  insights: { href: "/insights", label: "Insights", codename: "Intelligence Center", short: "Intel Center", code: "INT", tagline: "Patterns in your days, surfaced.", rgb: "251 113 133", icon: I.insights },
  habits: { href: "/habits", label: "Habits", codename: "Daily Challenges", code: "DLY", tagline: "Small wins, every day. Keep the flame lit.", rgb: "249 115 22", icon: I.habits },
  fitness: { href: "/fitness", label: "Fitness", codename: "Training Zone", code: "TRN", tagline: "Move, burn, recover.", rgb: "239 68 68", icon: I.fitness },
  finance: { href: "/finance", label: "Finance", codename: "Treasury", code: "TRS", tagline: "Every coin accounted for.", rgb: "234 179 8", icon: I.finance },
  knowledge: { href: "/knowledge", label: "Knowledge", codename: "Knowledge Vault", code: "VLT", tagline: "Notes, documents and what you're learning.", rgb: "232 140 120", icon: I.knowledge },
  developer: { href: "/developer", label: "Developer", codename: "The Forge", code: "FRG", tagline: "Commits, pull requests and problems solved.", rgb: "255 90 90", icon: I.developer },
  character: { href: "/character", label: "Character", codename: "Character Progression", short: "Character Sheet", code: "CHR", tagline: "Your level, your skills, your achievements.", rgb: "255 59 92", icon: I.character },
  drop: { href: "/drop", label: "Drop", codename: "Dead Drop", code: "DRP", tagline: "Pass files between your devices.", rgb: "200 70 70", icon: I.drop },
  play: { href: "/play", label: "Play", codename: "Arcade", code: "ARC", tagline: "Take a break. Beat your record.", rgb: "255 59 92", icon: I.play },
  settings: { href: "/settings/profile", match: "/settings", label: "Settings", codename: "Systems", code: "SYS", tagline: "Tune LifeOS to fit you.", rgb: "158 138 133", icon: I.settings },
} satisfies Record<string, Zone>;

export type ZoneKey = keyof typeof zones;

export const zoneList: Zone[] = Object.values(zones);

/** The zone a path belongs to (the longest matching prefix wins). */
export function zoneFor(pathname: string): Zone | null {
  let best: Zone | null = null;
  for (const z of zoneList) {
    const base = z.match ?? z.href;
    if ((pathname === base || pathname.startsWith(base + "/")) && (!best || base.length > (best.match ?? best.href).length)) best = z;
  }
  return best;
}

export const isActive = (pathname: string, z: Zone) => {
  const base = z.match ?? z.href;
  return pathname === base || pathname.startsWith(base + "/");
};
