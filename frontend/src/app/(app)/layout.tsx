"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { DesktopNav, MobileNav } from "@/components/app-nav";
import { NotificationBell } from "@/components/notification-bell";
import { OfflineBanner } from "@/components/offline-banner";
import { OutboxSync } from "@/components/outbox-sync";
import { useAuth } from "@/lib/auth";

// Everything under (app) requires a signed-in user. The API enforces this too; the guard
// here only decides what to render.
export default function AppLayout({ children }: { children: React.ReactNode }) {
  const { user, loading, offline, logout } = useAuth();
  const router = useRouter();

  useEffect(() => {
    // Offline with nothing saved isn't "signed out": don't bounce to the login page.
    if (!loading && !user && !offline) router.replace("/login");
  }, [loading, user, offline, router]);

  if (!loading && !user && offline) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3 px-4 text-center">
        <h1 className="text-xl font-semibold tracking-tight">You&apos;re offline</h1>
        <p className="max-w-sm text-sm text-zinc-500">LifeOS can&apos;t reach the server, and this device has no saved copy yet. Try again when you&apos;re connected.</p>
        <button onClick={() => location.reload()} className="rounded-lg bg-zinc-900 px-4 py-2 text-sm font-medium text-white dark:bg-zinc-100 dark:text-zinc-900">
          Try again
        </button>
      </div>
    );
  }

  if (loading || !user) {
    return <div className="flex min-h-screen items-center justify-center text-sm text-zinc-500">Loading…</div>;
  }

  async function onLogout() {
    if (await logout()) router.replace("/login");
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
            <span className="hidden text-zinc-500 2xl:inline">{user.email}</span>
            <button onClick={onLogout} className="hidden font-medium hover:underline lg:inline">
              Sign out
            </button>
          </div>
        </div>
      </header>
      <OfflineBanner />
      <OutboxSync />
      <main className="mx-auto max-w-6xl px-4 pt-8 pb-[calc(6rem+env(safe-area-inset-bottom))] lg:pb-8">{children}</main>
      <MobileNav onLogout={onLogout} />
    </div>
  );
}
