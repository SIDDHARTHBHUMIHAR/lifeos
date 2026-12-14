import type { MetadataRoute } from "next";

// Web app manifest: makes LifeOS installable (home screen / desktop app).
export default function manifest(): MetadataRoute.Manifest {
  return {
    id: "/",
    name: "LifeOS",
    short_name: "LifeOS",
    description: "Your tasks, calendar, habits, money, notes and coding activity in one place.",
    start_url: "/dashboard",
    scope: "/",
    display: "standalone",
    orientation: "any",
    background_color: "#050508",
    theme_color: "#050508",
    categories: ["productivity", "lifestyle", "finance"],
    // LifeOS appears in Android's Share menu: shared files, text and links go to Drop.
    share_target: {
      action: "/drop/share",
      method: "POST",
      enctype: "multipart/form-data",
      params: { title: "title", text: "text", url: "url", files: [{ name: "files", accept: ["*/*"] }] },
    },
    icons: [
      { src: "/icons/icon-192.png", sizes: "192x192", type: "image/png", purpose: "any" },
      { src: "/icons/icon-512.png", sizes: "512x512", type: "image/png", purpose: "any" },
      { src: "/icons/maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
      { src: "/icons/icon.svg", sizes: "any", type: "image/svg+xml", purpose: "any" },
    ],
    shortcuts: [
      { name: "Plan my day", url: "/assistant?ask=plan", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
      { name: "Tasks", url: "/tasks", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
      { name: "Calendar", url: "/calendar", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
      { name: "Add an expense", url: "/finance", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
      { name: "Drop", url: "/drop", icons: [{ src: "/icons/icon-192.png", sizes: "192x192" }] },
    ],
  };
}
