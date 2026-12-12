"use client";

import { useEffect } from "react";
import { API_URL } from "@/lib/api";

// Registers /sw.js in production builds. In development the service worker would cache
// hot-reloaded assets, so any old registration is removed instead.
export function ServiceWorker() {
  useEffect(() => {
    if (!("serviceWorker" in navigator)) return;
    if (process.env.NODE_ENV !== "production") {
      navigator.serviceWorker.getRegistrations().then((regs) => regs.forEach((r) => r.unregister()));
      return;
    }
    // The worker needs the API's address to save API reads for offline use.
    // API_URL may be relative ("/api/v1" behind the production proxy); the worker compares
    // absolute URLs.
    const api = new URL(API_URL, location.origin).href.replace(/\/$/, "");
    navigator.serviceWorker.register(`/sw.js?api=${encodeURIComponent(api)}`, { scope: "/", updateViaCache: "none" }).catch(() => {});
  }, []);
  return null;
}
