"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const tabs = [
  { href: "/finance", label: "Overview" },
  { href: "/finance/subscriptions", label: "Subscriptions" },
  { href: "/finance/import", label: "Import CSV" },
];

export function FinanceNav() {
  const path = usePathname();
  return (
    <nav className="flex gap-1 border-b border-zinc-200 text-sm dark:border-zinc-800" aria-label="Finance">
      {tabs.map((t) => (
        <Link
          key={t.href}
          href={t.href}
          aria-current={path === t.href ? "page" : undefined}
          className={`-mb-px border-b-2 px-3 py-2 ${path === t.href ? "border-zinc-900 font-medium dark:border-zinc-100" : "border-transparent text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100"}`}
        >
          {t.label}
        </Link>
      ))}
    </nav>
  );
}
