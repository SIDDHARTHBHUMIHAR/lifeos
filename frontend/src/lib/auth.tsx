"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api, ApiRequestError, isOffline } from "@/lib/api";
import { clearOfflineData, notice } from "@/lib/offline";
import { forgetDevice } from "@/lib/push";
import { clear as clearOutbox, flush as flushOutbox } from "@/lib/outbox";

export type User = {
  id: string;
  email: string;
  display_name: string;
  created_at: string;
  profile?: { timezone: string; currency: string; avatar_url: string | null; bio: string | null; dashboard?: { order: string[]; hidden: string[] } };
};

type AuthState = {
  user: User | null;
  loading: boolean;
  // offline: the user couldn't be loaded because there's no connection (not signed out).
  offline: boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (email: string, password: string, displayName: string) => Promise<void>;
  logout: () => Promise<boolean>;
  refresh: () => Promise<void>;
};

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    api<User>("/users/me")
      .then(setUser)
      .catch((e) => {
        if (isOffline(e)) setOffline(true);
        else if (!(e instanceof ApiRequestError && e.status === 401)) console.error(e);
        setUser(null);
      })
      .finally(() => setLoading(false));
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    await api<User>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) });
    await clearOfflineData(); // never show a previous user's saved data
    await clearOutbox();
    setOffline(false);
    // Login returns the bare user; refetch to include the profile.
    setUser(await api<User>("/users/me"));
  }, []);

  const register = useCallback(async (email: string, password: string, displayName: string) => {
    await api<User>("/auth/register", {
      method: "POST",
      body: JSON.stringify({ email, password, display_name: displayName }),
    });
    // New accounts start in UTC; use the browser's timezone so "today", reminders and the
    // weekly report match the user's day. Best effort: it can be changed in Settings → Profile.
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (tz && tz !== "UTC") {
      await api("/users/me", { method: "PATCH", body: JSON.stringify({ timezone: tz }) }).catch(() => {});
    }
    await clearOfflineData();
    setOffline(false);
    setUser(await api<User>("/users/me"));
  }, []);

  // logout returns false when it couldn't reach the server: the session is still active, so
  // nothing is cleared and the user is told to try again online.
  const logout = useCallback(async () => {
    if (!navigator.onLine) {
      notice("You're offline. Sign out once you're back online.");
      return false;
    }
    await flushOutbox().catch(() => 0); // don't lose changes made offline
    await forgetDevice();
    try {
      await api<void>("/auth/logout", { method: "POST" });
    } catch (e) {
      if (isOffline(e)) {
        notice("You're offline. Sign out once you're back online.");
        return false;
      }
      throw e;
    }
    await clearOfflineData();
    await clearOutbox();
    setUser(null);
    return true;
  }, []);

  const refresh = useCallback(async () => {
    setUser(await api<User>("/users/me"));
  }, []);

  return <AuthContext.Provider value={{ user, loading, offline, login, register, logout, refresh }}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
