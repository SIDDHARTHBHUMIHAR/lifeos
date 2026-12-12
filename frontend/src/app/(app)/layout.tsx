"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { DesktopNav, MobileNav } from "@/components/app-nav";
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
      <header className="sticky top-0 z-30 border-b border-zinc-200 bg-[var(--background)]/95 pt-[env(safe-area-inset-top)] backdrop-blur dark:border-zinc-800">
        <div className="mx-auto flex h-14 max-w-6xl items-center justify-between gap-4 px-4">
          <div className="flex min-w-0 items-center gap-6">
            <Link href="/dashboard" className="font-semibold tracking-tight">
              LifeOS
            </Link>
            <DesktopNav />
          </div>
          <div className="flex shrink-0 items-center gap-3 text-sm">
            <NotificationBell />
            <span className="hidden text-zinc-500 sm:inline">{user.email}</span>
            <button onClick={onLogout} className="hidden font-medium hover:underline lg:inline">
              Sign out
            </button>
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-6xl px-4 pt-8 pb-[calc(6rem+env(safe-area-inset-bottom))] lg:pb-8">{children}</main>
      <MobileNav onLogout={onLogout} />
    </div>
  );
}
