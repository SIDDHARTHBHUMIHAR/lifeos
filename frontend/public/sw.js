// LifeOS service worker.
// - Next's hashed build files (/_next/static) are cached on first use: they never change.
// - App pages (HTML and the data Next fetches for client navigation) are network-first and
//   saved, so pages you've opened before still open offline. They hold no personal data:
//   every page renders on the client from the API.
// - API reads (GET) are network-first and saved, so the last data you saw is readable offline.
//   Responses served from the save are marked with x-lifeos-saved-at. Sign-in/sign-out and
//   documents are never saved; the app wipes the saved data on sign-in and sign-out, and a 401
//   (session ended) wipes it here.
const VERSION = "v6";
const STATIC = `lifeos-static-${VERSION}`;
const PAGES = `lifeos-pages-${VERSION}`;
const API = "lifeos-api"; // not versioned: survives worker updates, cleared by the app
const PRECACHE = ["/offline.html", "/icons/icon.svg", "/icons/icon-192.png"];
const API_BASE = new URL(location.href).searchParams.get("api") || "";
const MAX_API_ENTRIES = 300;
const MAX_PAGE_ENTRIES = 80;

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(STATIC).then((c) => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (event) => {
  const keep = new Set([STATIC, PAGES, API]);
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith("lifeos-") && !keep.has(k)).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  const url = new URL(req.url);
  // Android's Share menu (manifest share_target) posts here: send it to Drop, then open Drop.
  if (req.method === "POST" && url.origin === self.location.origin && url.pathname === "/drop/share") {
    event.respondWith(shareToDrop(req));
    return;
  }
  if (req.method !== "GET") return;

  if (API_BASE && req.url.startsWith(API_BASE + "/")) {
    const path = req.url.slice(API_BASE.length);
    if (/^\/(auth|health)\b/.test(path) || /\/content(\?|$)/.test(path)) return;
    event.respondWith(apiNetworkFirst(req));
    return;
  }
  if (url.origin !== self.location.origin || url.pathname === "/sw.js") return;

  if (PRECACHE.includes(url.pathname)) {
    event.respondWith(caches.match(url.pathname).then((hit) => hit || fetch(req)));
    return;
  }
  if (url.pathname.startsWith("/_next/static/")) {
    event.respondWith(cacheFirst(req));
    return;
  }
  event.respondWith(pageNetworkFirst(req));
});

// shareToDrop forwards what was shared (files, text, a link) to the Drop API with the
// signed-in session, and opens the Drop page with the outcome.
async function shareToDrop(req) {
  let status = "sent";
  try {
    const shared = await req.formData();
    const out = new FormData();
    let n = 0;
    for (const f of shared.getAll("files")) {
      if (f && typeof f !== "string" && f.size > 0) {
        out.append("files", f, f.name || "file");
        n++;
      }
    }
    const text = ["title", "text", "url"].map((k) => shared.get(k)).filter((v) => typeof v === "string" && v.trim()).join("\n");
    if (text) {
      out.append("text", text);
      n++;
    }
    if (n === 0) {
      status = "empty";
    } else {
      const res = await fetch(`${API_BASE || "/api/v1"}/drops`, { method: "POST", body: out, credentials: "include" });
      if (res.status === 401) status = "signin";
      else if (!res.ok) status = "failed";
    }
  } catch {
    status = "offline";
  }
  return Response.redirect(`/drop?shared=${status}`, 303);
}

async function cacheFirst(req) {
  const cache = await caches.open(STATIC);
  const hit = await cache.match(req);
  if (hit) return hit;
  const res = await fetch(req);
  if (res.ok) cache.put(req, res.clone());
  return res;
}

async function pageNetworkFirst(req) {
  const cache = await caches.open(PAGES);
  try {
    const res = await fetch(req);
    if (res.ok && !res.redirected && res.type === "basic") {
      await cache.put(req, res.clone());
      trim(cache, MAX_PAGE_ENTRIES);
    }
    return res;
  } catch (err) {
    const hit = (await cache.match(req)) || (req.mode === "navigate" ? await cache.match(req, { ignoreSearch: true }) : undefined);
    if (hit) return hit;
    if (req.mode === "navigate") return (await caches.match("/offline.html")) || Response.error();
    throw err;
  }
}

async function apiNetworkFirst(req) {
  const cache = await caches.open(API);
  let res;
  try {
    res = await fetch(req);
  } catch (err) {
    const hit = await cache.match(req);
    if (!hit) throw err;
    const headers = new Headers(hit.headers);
    headers.set("x-lifeos-offline", "1");
    return new Response(hit.body, { status: hit.status, statusText: hit.statusText, headers });
  }
  if (res.status === 401) {
    await caches.delete(API); // the session ended: drop everything saved for it
  } else if (res.ok && res.status !== 204) {
    const headers = new Headers(res.headers);
    headers.set("x-lifeos-saved-at", new Date().toISOString());
    const saved = new Response(await res.clone().blob(), { status: res.status, statusText: res.statusText, headers });
    await cache.put(req, saved);
    trim(cache, MAX_API_ENTRIES);
  }
  return res;
}

// trim drops the oldest entries beyond max (cache keys keep insertion order).
async function trim(cache, max) {
  const keys = await cache.keys();
  for (let i = 0; i < keys.length - max; i++) await cache.delete(keys[i]);
}

// --- Web Push ---

self.addEventListener("push", (event) => {
  let msg = {};
  try {
    msg = event.data ? event.data.json() : {};
  } catch {
    msg = { title: "LifeOS", body: event.data ? event.data.text() : "" };
  }
  event.waitUntil(
    self.registration.showNotification(msg.title || "LifeOS", {
      body: msg.body || "",
      tag: msg.tag,
      icon: "/icons/icon-192.png",
      badge: "/icons/icon-192.png",
      data: { url: msg.url || "/dashboard" },
    }),
  );
});

// Tapping a notification focuses an open LifeOS window (navigating it) or opens one.
self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const target = new URL(event.notification.data?.url || "/dashboard", self.location.origin);
  if (target.origin !== self.location.origin) return; // only ever open LifeOS pages
  event.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((wins) => {
      const win = wins.find((w) => new URL(w.url).origin === self.location.origin);
      if (!win) return self.clients.openWindow(target.href);
      return win
        .focus()
        .then((w) => (w || win).navigate(target.href))
        .catch(() => self.clients.openWindow(target.href)); // navigate() needs a controlled window
    }),
  );
});
