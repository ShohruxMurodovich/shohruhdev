"use client";

import { useTheme } from "next-themes";
import { Moon, Sun } from "lucide-react";
import { Button } from "@/components/ui/button";

/**
 * Dark/light toggle.
 *
 * NO `mounted` state, and that is the interesting part.
 *
 * The usual implementation is `const [mounted, setMounted] = useState(false)` plus
 * `useEffect(() => setMounted(true), [])`, because next-themes cannot know the resolved
 * theme during server rendering — the choice lives in localStorage — so rendering the
 * real icon on the server produces markup the client disagrees with.
 *
 * That pattern has three costs: React's `set-state-in-effect` rule flags it, every load
 * renders twice, and the control is inert or blank until hydration.
 *
 * The fix is to render BOTH icons and let CSS choose. next-themes' inline script sets
 * the `dark` class on <html> before first paint, so `dark:` variants resolve correctly
 * in the very first frame — no state, no hydration mismatch, and the right icon is
 * visible before any React code runs.
 *
 * The accessible name is handled the same way: both labels are in the DOM, and the one
 * that does not apply is hidden. A screen reader reads whichever is visible.
 */
export function ThemeToggle() {
  const { resolvedTheme, setTheme } = useTheme();

  /**
   * `resolvedTheme` is undefined until next-themes hydrates. Falling back to "dark"
   * matches the provider's defaultTheme, so the first click does the right thing even
   * if it lands before hydration completes — which is the one thing CSS cannot cover.
   */
  const toggle = () => setTheme((resolvedTheme ?? "dark") === "dark" ? "light" : "dark");

  return (
    <Button variant="ghost" size="icon" onClick={toggle}>
      {/*
        The icons swap on the `dark` class rather than on state. Only one is rendered
        visibly at a time, and both are aria-hidden — the accessible name comes from the
        sr-only text below, which states the ACTION rather than the current state.
        "Dark theme" would leave a screen-reader user guessing whether it describes what
        is active or what pressing it will do.
      */}
      <Sun aria-hidden className="hidden dark:block" />
      <Moon aria-hidden className="block dark:hidden" />
      <span className="sr-only hidden dark:inline">Switch to light theme</span>
      <span className="sr-only inline dark:hidden">Switch to dark theme</span>
    </Button>
  );
}
