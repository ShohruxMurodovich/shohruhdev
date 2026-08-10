"use client";

import { useCallback, useSyncExternalStore } from "react";

/**
 * Hooks for reading browser state.
 *
 * All built on `useSyncExternalStore` rather than `useState` + `useEffect`.
 *
 * The effect version is the pattern everybody writes first:
 *
 *   const [matches, setMatches] = useState(false);
 *   useEffect(() => { setMatches(query.matches); ... }, []);
 *
 * It has two real problems, and React's `set-state-in-effect` lint rule flags it for
 * the first: calling setState synchronously in an effect body causes a second render
 * pass immediately after mount, so every consumer renders twice on load. The second is
 * worse — the first of those two renders shows the WRONG value, which for a media
 * query means a flash of the state the visitor asked not to see.
 *
 * useSyncExternalStore exists for exactly this: it takes a subscribe function and a
 * snapshot getter, reads the value during render rather than after, and takes a
 * separate server snapshot so hydration is consistent by construction.
 */

/**
 * Whether a media query currently matches.
 *
 * The server snapshot is the caller's `serverFallback`, which must be the value that
 * produces the same markup the client will produce on its first render. For
 * `prefers-reduced-motion` that means `true` — the safe, static option — because
 * defaulting to false would animate for a frame before stopping, which is the exact
 * flash the preference exists to prevent.
 */
export function useMediaQuery(query: string, serverFallback: boolean): boolean {
  const subscribe = useCallback(
    (onChange: () => void) => {
      const list = window.matchMedia(query);
      // Subscribed rather than read once: the preference can be toggled while the page
      // is open, and an animation that keeps running after the visitor asks it to stop
      // is a bug, not a stale read.
      list.addEventListener("change", onChange);
      return () => list.removeEventListener("change", onChange);
    },
    [query],
  );

  return useSyncExternalStore(
    subscribe,
    () => window.matchMedia(query).matches,
    () => serverFallback,
  );
}

/** True when the visitor has asked for reduced motion. */
export function usePrefersReducedMotion(): boolean {
  // Defaults to true on the server: the static rendering is the safe one.
  return useMediaQuery("(prefers-reduced-motion: reduce)", true);
}

/**
 * Whether the page has scrolled past `threshold` pixels.
 *
 * Reading `window.scrollY` during render rather than in an effect matters on a
 * back-navigation, where the browser restores the scroll position before React
 * hydrates: the effect version would render the un-scrolled header first and then
 * correct itself, producing a visible flicker of the transparent state.
 */
export function useScrolled(threshold = 8): boolean {
  const subscribe = useCallback((onChange: () => void) => {
    // Passive: this listener never calls preventDefault, and declaring that lets the
    // browser start scrolling without waiting to find out.
    window.addEventListener("scroll", onChange, { passive: true });
    return () => window.removeEventListener("scroll", onChange);
  }, []);

  return useSyncExternalStore(
    subscribe,
    () => window.scrollY > threshold,
    // Never scrolled during server rendering — there is no viewport.
    () => false,
  );
}

/**
 * Whether the component has hydrated.
 *
 * For the small number of cases where the server genuinely cannot produce the client's
 * markup — a value read from localStorage, for instance. Prefer solving it with CSS
 * where possible: `hidden dark:block` needs no hook and works before hydration.
 */
export function useHydrated(): boolean {
  return useSyncExternalStore(
    // Never notifies: hydration happens once and the value never changes afterwards.
    () => () => {},
    () => true,
    () => false,
  );
}
