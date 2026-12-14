import type { NextConfig } from "next";

// The service worker fetches from the API (to save reads for offline use), so its CSP must
// allow that origin. In production the API is same-origin ("/api/v1"), covered by 'self'.
const apiURL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8000/api/v1";
const apiOrigin = apiURL.startsWith("/") ? "" : new URL(apiURL).origin;

const nextConfig: NextConfig = {
  // Emit a self-contained server in .next/standalone for the Docker image.
  output: "standalone",
  poweredByHeader: false,
  async headers() {
    return [
      {
        source: "/(.*)",
        headers: [
          // Scripts and styles only from this origin (Next.js needs its inline bootstrap
          // scripts, hence 'unsafe-inline'); nothing may frame LifeOS, no plugins, no base-uri
          // tricks; data only from this origin and the API.
          {
            key: "Content-Security-Policy",
            value: [
              "default-src 'self'",
              // React's development tooling needs eval; production builds don't.
              `script-src 'self' 'unsafe-inline'${process.env.NODE_ENV === "production" ? "" : " 'unsafe-eval'"}`,
              "style-src 'self' 'unsafe-inline'",
              `img-src 'self' data: blob: https://avatars.githubusercontent.com${apiOrigin ? " " + apiOrigin : ""}`,
              `media-src 'self' blob:${apiOrigin ? " " + apiOrigin : ""}`,
              "font-src 'self' data:",
              `connect-src 'self'${apiOrigin ? " " + apiOrigin : ""}`,
              "worker-src 'self'",
              "manifest-src 'self'",
              "frame-src 'self'",
              "frame-ancestors 'none'",
              "object-src 'none'",
              "base-uri 'self'",
              "form-action 'self'",
            ].join("; "),
          },
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
        ],
      },
      {
        // The service worker must never be served stale, or fixes would never reach installed apps.
        source: "/sw.js",
        headers: [
          { key: "Content-Type", value: "application/javascript; charset=utf-8" },
          { key: "Cache-Control", value: "no-cache, no-store, must-revalidate" },
          { key: "Content-Security-Policy", value: `default-src 'self'; script-src 'self'; connect-src 'self'${apiOrigin ? " " + apiOrigin : ""}` },
        ],
      },
    ];
  },
};

export default nextConfig;
