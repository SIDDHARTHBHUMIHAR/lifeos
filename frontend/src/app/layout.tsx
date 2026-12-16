import type { Metadata, Viewport } from "next";
import { Chakra_Petch, Geist, Geist_Mono } from "next/font/google";
import "./globals.css";
import { AuthProvider } from "@/lib/auth";
import { ExperienceProvider, prePaintScript } from "@/lib/experience";
import { Backdrop } from "@/components/backdrop";
import { Spotlight } from "@/components/spotlight";
import { ErrorReporter } from "@/components/error-reporter";
import { ServiceWorker } from "@/components/service-worker";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

// Display type for titles and the HUD: squared, technical, still very readable.
const chakra = Chakra_Petch({
  variable: "--font-chakra",
  weight: ["500", "600", "700"],
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: "LifeOS",
  description: "Personal life operating system",
  applicationName: "LifeOS",
  appleWebApp: { capable: true, title: "LifeOS", statusBarStyle: "black-translucent" },
  icons: {
    icon: [{ url: "/icons/icon.svg", type: "image/svg+xml" }, { url: "/icons/icon-192.png", sizes: "192x192", type: "image/png" }],
    apple: [{ url: "/icons/apple-touch-icon.png", sizes: "180x180" }],
  },
};

export const viewport: Viewport = {
  // Content can extend under notches / home indicators; the layout pads with safe-area insets.
  viewportFit: "cover",
  themeColor: "#060203",
  colorScheme: "dark",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="dark" suppressHydrationWarning>
      <head>
        {/* Applies a saved theme and Game Mode before the first paint. */}
        <script dangerouslySetInnerHTML={{ __html: prePaintScript }} />
      </head>
      <body className={`${geistSans.variable} ${geistMono.variable} ${chakra.variable} antialiased`}>
        <Backdrop />
        <ExperienceProvider>
          <AuthProvider>{children}</AuthProvider>
        </ExperienceProvider>
        <Spotlight />
        <ServiceWorker />
        <ErrorReporter />
      </body>
    </html>
  );
}
