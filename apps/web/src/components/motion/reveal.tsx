"use client";

import { useEffect, useRef, useState } from "react";
import { usePrefersReducedMotion } from "@/lib/hooks";
import { cn } from "@/lib/utils";

/**
 * Scroll-triggered reveal.
 *
 * Deliberately NOT built on the Motion runtime. `motion` is ~34 KB gzipped and it
 * would land in the shared chunk of every page that reveals a section — which is
 * every page. An IntersectionObserver plus two CSS classes does the same job for
 * roughly 400 bytes, and CSS transitions run on the compositor rather than through a
 * JavaScript animation loop.
 *
 * Motion is still the right tool for the terminal caret, the typing effect and
 * anything gesture-driven. It is the wrong tool for "fade this in when it scrolls
 * into view".
 */
export function Reveal({
  children,
  className,
  /** Stagger in milliseconds, for revealing a list one item at a time. */
  delay = 0,
  /** Distance to travel, in pixels. */
  distance = 12,
  as: Element = "div",
}: {
  children: React.ReactNode;
  className?: string;
  delay?: number;
  distance?: number;
  as?: "div" | "section" | "li" | "article";
}) {
  /**
   * Typed as HTMLElement because `as` makes the rendered tag polymorphic. Casting at
   * the JSX site rather than making the component generic: a generic Reveal would
   * infer four different ref types and force every call site to annotate, to gain
   * nothing — this ref is only ever read for getBoundingClientRect and observe(),
   * both of which are on HTMLElement.
   */
  const ref = useRef<HTMLElement | null>(null);

  /**
   * Read during render, so reduced-motion users get `visible: true` in the FIRST
   * render rather than after an effect — no hidden frame, no waiting to scroll into
   * view for a zero-duration transition.
   */
  const reducedMotion = usePrefersReducedMotion();
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    if (reducedMotion) return;

    const element = ref.current;
    if (!element) return;

    /**
     * If the element is already on screen at mount — anything above the fold —
     * reveal it without observing. Otherwise the first paint shows the pre-reveal
     * state and the content visibly pops in after hydration, which reads as a bug.
     */
    const rect = element.getBoundingClientRect();
    if (rect.top < window.innerHeight) {
      setVisible(true);
      return;
    }

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue;
          setVisible(true);
          // Unobserve on first intersection. A reveal that replays on every scroll
          // past is a distraction, and it keeps the observer alive for the life of
          // the page for no reason.
          observer.unobserve(entry.target);
        }
      },
      // Fires slightly before the element reaches the viewport, so the transition
      // is already underway when it becomes visible.
      { rootMargin: "0px 0px -10% 0px", threshold: 0.05 },
    );

    observer.observe(element);
    return () => observer.disconnect();
  }, [reducedMotion]);

  return (
    <Element
      ref={ref as React.Ref<never>}
      className={cn(
        "motion-safe:transition-[opacity,transform] motion-safe:duration-500 motion-safe:ease-out",
        visible || reducedMotion ? "opacity-100" : "opacity-0",
        className,
      )}
      style={{
        transform: visible || reducedMotion ? undefined : `translateY(${distance}px)`,
        transitionDelay: visible && delay ? `${delay}ms` : undefined,
      }}
    >
      {children}
    </Element>
  );
}
