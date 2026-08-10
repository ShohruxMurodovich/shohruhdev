"use client";

import { useEffect, useReducer, useRef } from "react";
import { usePrefersReducedMotion } from "@/lib/hooks";

/**
 * The hero's typing effect.
 *
 * Hand-rolled rather than driven by the Motion runtime. Motion animates values;
 * typing is a discrete state machine over string length, so an animation library adds
 * ~34 KB to the shared chunk and does nothing this timer does not.
 *
 * ACCESSIBILITY, which is where these components usually fail
 *
 * The animated text is `aria-hidden`, and the full list of words is rendered once in
 * a visually-hidden span alongside it. Without that split, a screen reader either
 * announces one arbitrary word — whichever was on screen when it read the node — or,
 * with a live region, re-announces on every single character. Both are worse than
 * useless. This way the assistive experience is a complete, static sentence and the
 * visual experience is the animation.
 *
 * Under `prefers-reduced-motion` the animation does not run at all: the first word is
 * shown and the timers are never started. A typing effect is the definition of the
 * non-essential motion that setting exists to suppress.
 */

const typeSpeedMs = 65;
const deleteSpeedMs = 32;
const holdMs = 1_900;
const gapMs = 320;

type Phase = "typing" | "holding" | "deleting";

type State = {
  wordIndex: number;
  charCount: number;
  phase: Phase;
};

type Action = { type: "tick"; wordCount: number; wordLength: number };

/**
 * A reducer rather than several useStates.
 *
 * The three values change together and their transitions depend on each other, so
 * separate setState calls would let the component render an inconsistent intermediate
 * — deleting past the end of a word that had already advanced, for instance.
 */
function reducer(state: State, action: Action): State {
  switch (state.phase) {
    case "typing":
      if (state.charCount < action.wordLength) {
        return { ...state, charCount: state.charCount + 1 };
      }
      return { ...state, phase: "holding" };

    case "holding":
      return { ...state, phase: "deleting" };

    case "deleting":
      if (state.charCount > 0) {
        return { ...state, charCount: state.charCount - 1 };
      }
      return {
        // Wraps with %, so the cycle is endless without the index growing without
        // bound.
        wordIndex: (state.wordIndex + 1) % action.wordCount,
        charCount: 0,
        phase: "typing",
      };
  }
}

export function TypingWords({ words }: { words: string[] }) {
  /**
   * Read during render via useSyncExternalStore, with `true` as the server snapshot —
   * so the static, non-animated output is what renders first. The setState-in-effect
   * version would animate for one frame before stopping, which is precisely the flash
   * the preference exists to prevent.
   */
  const reducedMotion = usePrefersReducedMotion();

  /**
   * Starts on the FIRST WORD, FULLY TYPED, in the holding phase — not empty.
   *
   * The server renders `words[0]` in full, because the reduced-motion snapshot is
   * `true` server-side. Starting the client at `charCount: 0` would therefore blank a
   * word the visitor had already read, then re-type it letter by letter: content
   * appearing and then vanishing on hydration, which reads as a bug rather than as an
   * effect. Beginning already-typed makes the first client frame identical to the
   * server's, and the animation picks up naturally at the first delete.
   *
   * A lazy initialiser, because the initial state depends on `words`.
   */
  const [state, dispatch] = useReducer(reducer, words, (initial): State => ({
    wordIndex: 0,
    charCount: initial[0]?.length ?? 0,
    phase: "holding",
  }));

  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => {
    if (reducedMotion || words.length === 0) return;

    const word = words[state.wordIndex] ?? "";
    const delay =
      state.phase === "typing"
        ? typeSpeedMs
        : state.phase === "holding"
          ? holdMs
          : state.charCount === 0
            ? gapMs
            : deleteSpeedMs;

    timer.current = setTimeout(() => {
      dispatch({ type: "tick", wordCount: words.length, wordLength: word.length });
    }, delay);

    // Cleared on every state change, not just unmount. Without this, a fast
    // re-render would leave an orphaned timer and the effect would run at double
    // speed — the classic typing-animation bug.
    return () => clearTimeout(timer.current);
  }, [reducedMotion, state, words]);

  if (words.length === 0) return null;

  const visible = reducedMotion
    ? words[0]
    : (words[state.wordIndex] ?? "").slice(0, state.charCount);

  return (
    <span className="inline-flex items-baseline">
      {/*
        The complete list, for assistive technology only. Read once, as a sentence,
        rather than character by character.
      */}
      <span className="sr-only">{words.join(", ")}</span>

      <span aria-hidden className="inline-flex items-baseline">
        {/*
          A fixed minimum width, in `ch` units against the longest word, so the
          heading below does not reflow on every keystroke. Without it the line's
          width oscillates and any content beneath it shifts continuously — which is
          both distracting and a genuine CLS contribution.
        */}
        <span className="text-brand-fg" style={{ minWidth: `${longestWord(words)}ch` }}>
          {visible}
        </span>
        {!reducedMotion && (
          <span
            className="ml-0.5 inline-block h-[1em] w-[2px] translate-y-[0.1em] animate-caret bg-brand-fg"
            aria-hidden
          />
        )}
      </span>
    </span>
  );
}

function longestWord(words: string[]): number {
  return words.reduce((longest, word) => Math.max(longest, word.length), 0);
}
