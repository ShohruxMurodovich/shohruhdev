"use client";

import { useEffect, useRef, useState } from "react";

/**
 * A progress bar showing how far through the article the reader is.
 *
 * Three decisions worth stating, because a naive version of this component is a
 * reliable source of jank:
 *
 *  1. **The scroll handler is passive and does no layout work.** It reads
 *     `scrollY` and two cached measurements, nothing else. Calling
 *     `getBoundingClientRect()` inside a scroll handler forces a synchronous
 *     layout on every frame of a scroll — the single most common cause of a
 *     janky progress bar.
 *  2. **The write is batched into an animation frame.** Scroll events can fire
 *     more often than the browser paints; without the frame guard, several
 *     setStates land per painted frame and the extra renders are pure waste.
 *  3. **It transforms rather than animating width.** `scaleX` is compositor-only.
 *     Animating `width` invalidates layout for the whole document on every frame.
 */
export function ReadingProgress({ targetId }: { targetId: string }) {
  const [progress, setProgress] = useState(0);
  const frame = useRef<number>(undefined);

  useEffect(() => {
    const article = document.getElementById(targetId);
    if (!article) return;

    // Measured once here and on resize, never inside the scroll handler.
    let articleTop = 0;
    let scrollableDistance = 0;

    const measure = () => {
      const rect = article.getBoundingClientRect();
      articleTop = rect.top + window.scrollY;
      // The distance over which progress runs is the article's height minus one
      // viewport: the reader has finished when the END of the article reaches the
      // bottom of the screen, not when it reaches the top.
      scrollableDistance = Math.max(article.offsetHeight - window.innerHeight, 1);
      update();
    };

    const update = () => {
      const scrolled = window.scrollY - articleTop;
      const ratio = scrolled / scrollableDistance;
      setProgress(Math.min(Math.max(ratio, 0), 1));
    };

    const onScroll = () => {
      if (frame.current !== undefined) return;
      frame.current = requestAnimationFrame(() => {
        frame.current = undefined;
        update();
      });
    };

    measure();

    // passive: true promises the browser this handler will not call
    // preventDefault, which lets it start scrolling without waiting for the
    // handler to return.
    window.addEventListener("scroll", onScroll, { passive: true });

    // ResizeObserver rather than a window resize listener: the article's height
    // changes when an image loads or a font swaps in, neither of which resizes
    // the window, and both of which invalidate the measurement.
    const observer = new ResizeObserver(measure);
    observer.observe(article);
    window.addEventListener("resize", measure);

    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", measure);
      observer.disconnect();
      if (frame.current !== undefined) cancelAnimationFrame(frame.current);
    };
  }, [targetId]);

  return (
    /*
      aria-hidden, and deliberately so.
      This duplicates information a screen reader already conveys far better
      through its own position reporting, and a live progressbar that updates on
      every scroll frame would be announced continuously. It is a visual affordance
      for sighted readers only — which is not an accessibility failure, it is the
      correct treatment for decoration.
    */
    <div
      aria-hidden
      className="pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 bg-transparent"
    >
      <div
        className="h-full origin-left bg-brand-fg"
        style={{ transform: `scaleX(${progress})` }}
      />
    </div>
  );
}
