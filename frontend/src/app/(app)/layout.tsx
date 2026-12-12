"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { NotificationBell } from "@/components/notification-bell";
import { useAuth } from "@/lib/auth";

// Everything under (app) requires a signed-in user. The API enforces this too; the guard
// here only decides what to render.
export default function AppLayout({ children }: { children: React.ReactNode }) {
  const { user, loading, logout } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (!loading && !user) router.replace("/login");
  }, [loading, user, router]);

  if (loading || !user) {
    return <div className="flex min-h-screen items-center justify-center text-sm text-zinc-500">Loading…</div>;
  }

  async function onLogout() {
    await logout();
    router.replace("/login");
  }

  return (
    <div className="min-h-screen">
      <header className="border-b border-zinc-200 dark:border-zinc-800">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between gap-4 px-4">
          <nav className="flex min-w-0 items-center gap-5 overflow-x-auto text-sm">
            <Link href="/dashboard" className="font-semibold tracking-tight">
              LifeOS
            </Link>
            <Link href="/assistant" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Assistant
            </Link>
            <Link href="/tasks" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Tasks
            </Link>
            <Link href="/calendar" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Calendar
            </Link>
            <Link href="/projects" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Projects
            </Link>
            <Link href="/goals" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Goals
            </Link>
            <Link href="/habits" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Habits
            </Link>
            <Link href="/finance" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Finance
            </Link>
            <Link href="/knowledge" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Knowledge
            </Link>
            <Link href="/developer" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Developer
            </Link>
            <Link href="/settings/profile" className="text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">
              Settings
            </Link>
          </nav>
          <div className="flex shrink-0 items-center gap-3 text-sm">
            <NotificationBell />
            <span className="hidden text-zinc-500 sm:inline">{user.email}</span>
            <button onClick={onLogout} className="font-medium hover:underline">
              Sign out
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-6xl px-4 py-8">{children}</main>
    </div>
  );
}
