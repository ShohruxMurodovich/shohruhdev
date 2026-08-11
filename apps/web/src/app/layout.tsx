import type { Metadata, Viewport } from "next";
import { ThemeProvider } from "@/components/layout/theme-provider";
import { fontVariables } from "@/lib/fonts";
import { siteUrl } from "@/lib/env";
import "./globals.css";

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: {
    default: "Shohrux Abdullaev · Full-Stack Engineer",
    // Applied to every child route's title, so no page has to repeat the suffix.
    template: "%s · Shohrux Abdullaev",
  },
  description:
    "Full-stack engineer with 3+ years of commercial experience in FinTech, EdTech and enterprise software. React, Python, Go, PostgreSQL, LLM tooling.",
  applicationName: "shohruhdev.uz",
  authors: [{ name: "Shohrux Abdullaev", url: siteUrl }],
  creator: "Shohrux Abdullaev",
  openGraph: {
    type: "website",
    locale: "en_GB",
    url: siteUrl,
    siteName: "shohruhdev.uz",
  },
  twitter: { card: "summary_large_image" },
  robots: {
    index: true,
    follow: true,
    googleBot: { index: true, follow: true, "max-image-preview": "large" },
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  // No maximumScale or userScalable:false — blocking pinch-zoom is a WCAG 1.4.4
  // failure and one of the most common accessibility mistakes in a viewport tag.
  colorScheme: "dark light",
  themeColor: [
    // The brand as a fill, which is the one role it is verified for (white-on
    // 6.60:1). This paints the mobile browser chrome.
    { media: "(prefers-color-scheme: dark)", color: "#006295" },
    { media: "(prefers-color-scheme: light)", color: "#006295" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html
      lang="en"
      /**
       * suppressHydrationWarning is required, not optional, once next-themes is
       * wired up: the theme script mutates the class on <html> before React
       * hydrates, so server and client markup necessarily differ on this one
       * element. Without it React logs a hydration error on every load. Scoped to
       * <html> alone — it does not suppress anything inside <body>.
       */
      suppressHydrationWarning
      /**
       * Restores the scroll override Next 15 did automatically.
       *
       * Next 16 no longer forces `scroll-behavior: auto` during route
       * transitions, so the global `smooth` in base.css would make every
       * navigation slow-scroll to the top — reading as lag rather than polish.
       * This attribute gives glide on in-page TOC anchors and an instant jump on
       * navigation.
       */
      data-scroll-behavior="smooth"
      className={fontVariables}
    >
      {/*
        flex-col on the body, so the footer's `mt-auto` pushes it to the bottom on a
        short page. Without it a 404 leaves the footer floating mid-viewport.
      */}
      <body className="flex min-h-dvh flex-col bg-background text-foreground antialiased">
        {/*
          First focusable element in the DOM, so a keyboard user can bypass the
          navigation on the first Tab. Hidden until focused (see the skip-link
          utility). WCAG 2.4.1.

          Outside ThemeProvider deliberately: it needs no theme context, and keeping it
          first in the DOM is the entire point of a skip link.
        */}
        <a href="#main" className="skip-link">
          Skip to content
        </a>
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  );
}
