"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { Logo, MobileNav, Sidebar } from "@/components/app-nav";
import { NotificationBell } from "@/components/notification-bell";
import { OfflineBanner } from "@/components/offline-banner";
import { OutboxSync } from "@/components/outbox-sync";
import { CommandPalette } from "@/components/experience/command-palette";
import { ExperienceLayer } from "@/components/experience/layer";
import { MotionLayer } from "@/components/experience/motion";
import { Rope } from "@/components/experience/rope";
import { ZoneWheel } from "@/components/experience/zone-wheel";
import { ZoneBanner, useZone } from "@/components/experience/zone-banner";
import { useAuth } from "@/lib/auth";

// Everything under (app) requires a signed-in user. The API enforces this too; the guard
// here only decides what to render.
export default function AppLayout({ children }: { children: React.ReactNode }) {
  const { user, loading, offline, logout } = useAuth();
  const router = useRouter();
  const zone = useZone();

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
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-4">
        <span className="animate-pulse">
          <Logo size="lg" />
        </span>
        <span className="shimmer text-sm">Loading your day…</span>
      </div>
    );
  }

  async function onLogout() {
    if (await logout()) router.replace("/login");
  }

  return (
    <div className="min-h-screen">
      <Sidebar email={user.email} onLogout={onLogout} bell={<NotificationBell align="left" />} />
      <header className="sticky top-0 z-30 border-b border-[rgb(255_70_80/0.08)] bg-[#0a0405]/80 pt-[env(safe-area-inset-top)] backdrop-blur-xl lg:hidden">
        <div className="flex h-14 items-center justify-between gap-4 px-4">
          <Link href="/dashboard" aria-label="LifeOS home">
            <Logo />
          </Link>
          <NotificationBell />
        </div>
      </header>
      <div className="lg:pl-60">
        <OfflineBanner />
        <OutboxSync />
        <main
          className="mx-auto max-w-6xl px-4 pt-6 pb-[calc(6rem+env(safe-area-inset-bottom))] lg:px-8 lg:pt-8 lg:pb-12"
          style={zone ? ({ "--zone-rgb": zone.rgb } as React.CSSProperties) : undefined}
        >
          <ZoneBanner />
          {children}
        </main>
      </div>
      <MobileNav onLogout={onLogout} />
      <Rope />
      <ExperienceLayer />
      <CommandPalette />
      <ZoneWheel />
      <MotionLayer />
    </div>
  );
}
