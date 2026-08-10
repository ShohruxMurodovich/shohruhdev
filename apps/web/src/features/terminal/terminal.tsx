"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTheme } from "next-themes";
import { href as typedHref } from "@/lib/routes";
import { cn } from "@/lib/utils";
import type { SiteContent } from "@/features/terminal/content";
import { banner, complete, execute, type Effect } from "@/features/terminal/commands";
import type { Line, Segment, Tone } from "@/features/terminal/output";

/**
 * The interactive terminal.
 *
 * ── WHERE WEB TERMINALS FAIL ACCESSIBILITY ──
 *
 * Almost all of them are keyboard traps. Tab is bound to completion
 * unconditionally, so once focus is in the input there is no way out with the
 * keyboard — a WCAG 2.1.2 failure, and one that strands a keyboard user on the
 * page with no recourse but the browser's own UI.
 *
 * The rule here: Tab completes ONLY when there is something to complete —
 * non-empty input, caret at the end, and at least one candidate. In every other
 * case it does what Tab does. Shift+Tab is never intercepted, so there is always
 * a way backwards.
 *
 * The scrollback is `role="log"`, so new output is announced as it arrives rather
 * than requiring the reader to go hunting for it, and it carries `tabIndex={0}`
 * because a scrollable region must be reachable by keyboard (WCAG 2.1.1).
 *
 * ── WHY IT SERVER-RENDERS ──
 *
 * The banner and chrome render on the server, so the page has real content for a
 * crawler and for anyone whose JavaScript has not arrived. It genuinely needs
 * JavaScript to be interactive — a terminal emulator is interactive by
 * definition — and the `<noscript>` says so rather than presenting an input that
 * silently swallows what is typed into it.
 */

type Entry =
  /** A command the visitor ran, echoed with its prompt. */
  | { kind: "command"; value: string; id: number }
  | { kind: "output"; lines: Line[]; id: number };

export function Terminal({ content }: { content: SiteContent }) {
  const router = useRouter();
  const { resolvedTheme, setTheme } = useTheme();

  const [entries, setEntries] = useState<Entry[]>(() => [
    { kind: "output", lines: banner(content), id: 0 },
  ]);
  const [input, setInput] = useState("");
  const [history, setHistory] = useState<string[]>([]);
  /** -1 means "not walking history"; otherwise an index from the end. */
  const [historyIndex, setHistoryIndex] = useState(-1);
  const [candidates, setCandidates] = useState<string[]>([]);

  const inputRef = useRef<HTMLInputElement>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const nextId = useRef(1);

  /**
   * Keep the newest output in view.
   *
   * Scrolls the CONTAINER, not the page — `scrollIntoView` on the last entry would
   * drag the whole document, which is jarring when the terminal is one section of
   * a longer page.
   */
  useEffect(() => {
    const element = scrollRef.current;
    if (element) element.scrollTop = element.scrollHeight;
  }, [entries]);

  const applyEffect = useCallback(
    (effect: Effect | undefined) => {
      if (!effect) return;
      switch (effect.kind) {
        case "navigate":
          // A real navigation. `cd projects` going nowhere would make the
          // filesystem pure decoration.
          router.push(typedHref(effect.href));
          break;
        case "theme":
          setTheme(
            effect.value === "toggle"
              ? resolvedTheme === "dark"
                ? "light"
                : "dark"
              : effect.value,
          );
          break;
        case "clear":
        case "focus-search":
          break;
      }
    },
    [router, setTheme, resolvedTheme],
  );

  const run = useCallback(
    (raw: string) => {
      const command = raw.trim();

      const appended: Entry[] = [{ kind: "command", value: raw, id: nextId.current++ }];

      if (command === "") {
        // A bare Enter echoes the prompt and nothing else, as a shell does.
        setEntries((current) => [...current, ...appended]);
        return;
      }

      const result = execute(command, {
        content,
        history,
        theme: resolvedTheme ?? "dark",
      });

      if (result.lines.length > 0) {
        appended.push({ kind: "output", lines: result.lines, id: nextId.current++ });
      }

      setEntries((current) =>
        result.effect?.kind === "clear" ? [] : [...current, ...appended],
      );
      setHistory((current) => [...current, command].slice(-100));
      setHistoryIndex(-1);
      setInput("");
      setCandidates([]);

      applyEffect(result.effect);
    },
    [content, history, resolvedTheme, applyEffect],
  );

  const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    const element = event.currentTarget;

    // ── Tab: completion, but never a trap ──
    if (event.key === "Tab") {
      // Shift+Tab always moves focus backwards. Intercepting it is what turns a
      // completion binding into a trap with no way out.
      if (event.shiftKey) return;

      const caretAtEnd =
        element.selectionStart === input.length && element.selectionEnd === input.length;

      // Nothing typed, or the caret is mid-string: Tab means Tab.
      if (input.trim() === "" || !caretAtEnd) return;

      const { candidates: found, completed } = complete(input);

      // No candidates: Tab means Tab. A binding that swallows the key and does
      // nothing is indistinguishable from a broken page.
      if (found.length === 0) return;

      event.preventDefault();

      if (completed !== input) {
        setInput(completed);
        setCandidates(found.length > 1 ? found : []);
      } else if (found.length > 1) {
        // Already at the common prefix — a second Tab lists the options, which is
        // what a shell does.
        setCandidates(found);
      }
      return;
    }

    // ── history ──
    if (event.key === "ArrowUp") {
      event.preventDefault();
      if (history.length === 0) return;
      const next = historyIndex < 0 ? history.length - 1 : Math.max(historyIndex - 1, 0);
      setHistoryIndex(next);
      setInput(history[next]);
      return;
    }

    if (event.key === "ArrowDown") {
      event.preventDefault();
      if (historyIndex < 0) return;
      const next = historyIndex + 1;
      if (next >= history.length) {
        setHistoryIndex(-1);
        setInput("");
        return;
      }
      setHistoryIndex(next);
      setInput(history[next]);
      return;
    }

    // ── the usual control keys ──
    if (event.key === "l" && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      setEntries([]);
      return;
    }

    if (event.key === "c" && event.ctrlKey) {
      // Only when nothing is selected — otherwise this would break Ctrl+C as copy,
      // which is the thing people most want to do with terminal output.
      if (window.getSelection()?.toString()) return;
      event.preventDefault();
      setEntries((current) => [
        ...current,
        { kind: "command", value: `${input}^C`, id: nextId.current++ },
      ]);
      setInput("");
      setCandidates([]);
      return;
    }

    if (event.key === "Enter") {
      event.preventDefault();
      run(input);
      return;
    }

    if (event.key === "Escape") {
      setCandidates([]);
      setInput("");
    }
  };

  return (
    <div className="overflow-hidden rounded-xl border border-border bg-inset shadow-lg">
      {/* Window chrome. Decorative, hence aria-hidden on the traffic lights. */}
      <div className="flex items-center gap-2 border-b border-border bg-card px-4 py-2.5">
        <span aria-hidden className="flex gap-1.5">
          <span className="size-2.5 rounded-full bg-danger-text/70" />
          <span className="size-2.5 rounded-full bg-warning-text/70" />
          <span className="size-2.5 rounded-full bg-success-text/70" />
        </span>
        <p className="flex-1 text-center font-mono text-xs text-subtle-foreground">
          visitor@shohruhdev.uz — zsh
        </p>
      </div>

      <noscript>
        <p className="border-b border-border bg-warning-text/5 px-4 py-2 text-sm text-foreground">
          This terminal needs JavaScript to run commands. Everything it can show you is
          also on the pages themselves — start at{" "}
          <a href="/about" className="underline">
            /about
          </a>
          .
        </p>
      </noscript>

      {/*
        Clicking anywhere in the body focuses the input, which is what a terminal
        does. It is a convenience for pointer users only: the input is already the
        next thing in the tab order, so nothing here is keyboard-only behaviour
        hidden behind a click.

        No role or key handler on this div — it is not a control. The linter would
        normally want one for a click handler, and adding a fake button role to a
        scrollback region would be worse than the rule it satisfies.
      */}
      <div
        onClick={(event) => {
          // Not when selecting text — dragging to copy output should not steal
          // focus and collapse the selection.
          if (window.getSelection()?.toString()) return;
          // Not when clicking a link inside the output.
          if ((event.target as HTMLElement).closest("a")) return;
          inputRef.current?.focus();
        }}
        className="flex max-h-[32rem] min-h-[24rem] flex-col"
      >
        <div
          ref={scrollRef}
          /*
            role="log" makes new output announced as it arrives — the whole point
            of a terminal is that the response follows the command, and a screen
            reader user should not have to go looking for it.

            tabIndex={0} because a scrollable region has to be reachable by
            keyboard (WCAG 2.1.1): output taller than the box can otherwise only
            be read with a mouse.
          */
          role="log"
          aria-label="Terminal output"
          tabIndex={0}
          className="scroll-x flex-1 overflow-y-auto px-4 py-3 font-mono text-xs leading-relaxed outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring sm:text-sm"
        >
          {entries.map((entry) =>
            entry.kind === "command" ? (
              <p key={entry.id} className="whitespace-pre-wrap break-words">
                <span aria-hidden className="text-brand-fg">
                  ${" "}
                </span>
                {/* The prompt is aria-hidden; "dollar" before every line is noise. */}
                <span className="sr-only">Command: </span>
                <span className="text-foreground">{entry.value}</span>
              </p>
            ) : (
              <div key={entry.id}>
                {entry.lines.map((line, index) => (
                  <p
                    key={index}
                    className="whitespace-pre-wrap break-words"
                    // A blank line still needs height, or spacing in the output
                    // collapses and the blocks run together.
                    style={line.length === 0 ? { minHeight: "1.4em" } : undefined}
                  >
                    {line.map((segment, segmentIndex) => (
                      <SegmentView key={segmentIndex} segment={segment} />
                    ))}
                  </p>
                ))}
              </div>
            ),
          )}

          {candidates.length > 1 && (
            <p className="whitespace-pre-wrap break-words text-subtle-foreground">
              {candidates.join("   ")}
            </p>
          )}
        </div>

        {/* The prompt line. */}
        <div className="flex items-center gap-2 border-t border-border px-4 py-2.5 font-mono text-xs sm:text-sm">
          <span aria-hidden className="shrink-0 text-brand-fg">
            $
          </span>
          <label htmlFor="terminal-input" className="sr-only">
            Terminal command. Press Tab to complete, up and down arrows for history.
          </label>
          <input
            id="terminal-input"
            ref={inputRef}
            value={input}
            onChange={(event) => {
              setInput(event.target.value);
              setCandidates([]);
              setHistoryIndex(-1);
            }}
            onKeyDown={onKeyDown}
            /*
              Every browser assist is off. A shell where the phone capitalises
              `Ls` and autocorrect rewrites `neofetch` is not a shell, and the
              browser's own autocomplete dropdown covers the output.
            */
            autoComplete="off"
            autoCorrect="off"
            autoCapitalize="off"
            spellCheck={false}
            enterKeyHint="go"
            placeholder="help"
            className="min-w-0 flex-1 bg-transparent text-foreground placeholder:text-subtle-foreground outline-none"
          />
        </div>
      </div>
    </div>
  );
}

const toneClass: Record<Tone, string> = {
  default: "text-foreground",
  muted: "text-muted-foreground",
  subtle: "text-subtle-foreground",
  brand: "text-brand-fg",
  success: "text-success-text",
  warning: "text-warning-text",
  danger: "text-danger-text",
};

function SegmentView({ segment }: { segment: Segment }) {
  if (segment.kind === "text") {
    return (
      <span
        className={cn(
          toneClass[segment.tone ?? "default"],
          segment.bold && "font-semibold",
        )}
      >
        {segment.value}
      </span>
    );
  }

  if (segment.kind === "route") {
    return (
      <Link
        href={typedHref(segment.href)}
        className="rounded text-brand-fg underline underline-offset-2 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        {segment.label}
      </Link>
    );
  }

  return (
    <a
      href={segment.href}
      target="_blank"
      rel="noopener noreferrer"
      className="rounded text-brand-fg underline underline-offset-2 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
    >
      {segment.label}
      <span className="sr-only"> (opens in a new tab)</span>
    </a>
  );
}
