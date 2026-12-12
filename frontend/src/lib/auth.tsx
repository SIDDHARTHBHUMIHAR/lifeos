"use client";

import { createContext, useCallback, useContext, useEffect, useState } from "react";
import { api, ApiRequestError } from "@/lib/api";

export type User = {
  id: string;
  email: string;
  display_name: string;
  created_at: string;
  profile?: { timezone: string; currency: string; avatar_url: string | null; bio: string | null };
};

type AuthState = {
  user: User | null;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  register: (email: string, password: string, displayName: string) => Promise<void>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
};

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api<User>("/users/me")
      .then(setUser)
      .catch((e) => {
        if (!(e instanceof ApiRequestError && e.status === 401)) console.error(e);
        setUser(null);
      })
      .finally(() => setLoading(false));
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    await api<User>("/auth/login", { method: "POST", body: JSON.stringify({ email, password }) });
    // Login returns the bare user; refetch to include the profile.
    setUser(await api<User>("/users/me"));
  }, []);

  const register = useCallback(async (email: string, password: string, displayName: string) => {
    await api<User>("/auth/register", {
      method: "POST",
      body: JSON.stringify({ email, password, display_name: displayName }),
    });
    setUser(await api<User>("/users/me"));
  }, []);

  const logout = useCallback(async () => {
    await api<void>("/auth/logout", { method: "POST" });
    setUser(null);
  }, []);

  const refresh = useCallback(async () => {
    setUser(await api<User>("/users/me"));
  }, []);

  return <AuthContext.Provider value={{ user, loading, login, register, logout, refresh }}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
