"use client";

import * as React from "react";
import Link from "next/link";
import {
  FileText,
  FolderKanban,
  Image as ImageIcon,
  LoaderCircle,
  Mail,
  MessageSquare,
  PenLine,
  TriangleAlert,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";

import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";

import { AdminApiError, adminFetch } from "./lib/api";
import { useAccount } from "./session-provider";

/** The counter row the API computes in one query. */
type DashboardStats = {
  projects: number;
  published_posts: number;
  draft_posts: number;
  pending_comments: number;
  unread_messages: number;
  media_count: number;
  views_today: number;
  views_this_month: number;
};

export function Dashboard() {
  const { account, can } = useAccount();
  const [stats, setStats] = React.useState<DashboardStats | null>(null);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    let cancelled = false;

    void (async () => {
      try {
        const data = await adminFetch<DashboardStats>("/admin/dashboard");
        if (!cancelled) setStats(data);
      } catch (cause) {
        if (cancelled) return;
        setError(
          cause instanceof AdminApiError && cause.isForbidden
            ? "Your role does not include analytics access."
            : "Could not load the dashboard.",
        );
      }
    })();

    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <div className="mx-auto max-w-6xl space-y-8">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight text-foreground">
          {greeting()}, {account.name.split(" ")[0]}
        </h1>
        <p className="text-sm text-muted-foreground">
          {/* The last sign-in is the cheapest possible intrusion signal: an
              administrator who did not sign in at that time now knows. */}
          {account.last_login_at
            ? `Last signed in ${formatRelative(account.last_login_at)}.`
            : "Welcome to the panel."}
        </p>
      </header>

      {error ? (
        <p
          role="status"
          className="flex items-center gap-2 rounded-lg border border-border bg-card px-4 py-3 text-sm text-muted-foreground"
        >
          <TriangleAlert className="size-4 shrink-0" aria-hidden="true" />
          {error}
        </p>
      ) : (
        <section aria-labelledby="stats-heading">
          <h2 id="stats-heading" className="sr-only">
            Site statistics
          </h2>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <Stat label="Projects" value={stats?.projects} icon={FolderKanban} />
            <Stat
              label="Published posts"
              value={stats?.published_posts}
              hint={stats ? `${stats.draft_posts} draft` : undefined}
              icon={FileText}
            />
            <Stat
              label="Awaiting moderation"
              value={stats?.pending_comments}
              icon={MessageSquare}
              emphasis={Boolean(stats?.pending_comments)}
            />
            <Stat
              label="Unread messages"
              value={stats?.unread_messages}
              icon={Mail}
              emphasis={Boolean(stats?.unread_messages)}
            />
            <Stat label="Media assets" value={stats?.media_count} icon={ImageIcon} />
            <Stat label="Views today" value={stats?.views_today} icon={PenLine} />
            <Stat
              label="Views this month"
              value={stats?.views_this_month}
              icon={PenLine}
            />
          </div>
        </section>
      )}

      <section aria-labelledby="actions-heading" className="space-y-3">
        <h2 id="actions-heading" className="text-sm font-medium text-foreground">
          Jump to
        </h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {can("blog:write") ? (
            <Action
              href="/admin/posts"
              title="Write a post"
              body="Markdown, saved as a draft until you publish it."
            />
          ) : null}
          {can("projects:write") ? (
            <Action
              href="/admin/projects"
              title="Add a project"
              body="A case study: problem, solution, outcome, metrics."
            />
          ) : null}
          {can("comments:moderate") ? (
            <Action
              href="/admin/comments"
              title="Moderate comments"
              body="Nothing appears on the site until it is approved."
            />
          ) : null}
          {can("media:write") ? (
            <Action
              href="/admin/media"
              title="Upload media"
              body="Images and PDFs, verified against their declared type."
            />
          ) : null}
        </div>
      </section>
    </div>
  );
}

function Stat({
  label,
  value,
  hint,
  icon: Icon,
  emphasis,
}: {
  label: string;
  value: number | undefined;
  hint?: string;
  icon: LucideIcon;
  emphasis?: boolean;
}) {
  return (
    <div className="rounded-xl border border-border bg-card p-4">
      <div className="flex items-center justify-between gap-2">
        <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
          {label}
        </p>
        <Icon className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
      </div>
      <p
        className={cn(
          // tabular-nums so a counter changing from 9 to 10 does not shift the
          // layout of the card next to it.
          "mt-2 text-2xl font-semibold tabular-nums",
          emphasis ? "text-brand-fg" : "text-foreground",
        )}
      >
        {value === undefined ? (
          <LoaderCircle
            className="size-5 animate-spin text-muted-foreground"
            aria-label="Loading"
          />
        ) : (
          value.toLocaleString("en-GB")
        )}
      </p>
      {hint ? <p className="mt-0.5 text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

function Action({ href: to, title, body }: { href: string; title: string; body: string }) {
  return (
    <Link
      href={href(to)}
      className={cn(
        "group rounded-xl border border-border bg-card p-4 transition-colors",
        "hover:border-border-control hover:bg-card-hover",
        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
      )}
    >
      <p className="text-sm font-medium text-foreground group-hover:text-brand-fg">
        {title}
      </p>
      <p className="mt-1 text-sm text-muted-foreground">{body}</p>
    </Link>
  );
}

/**
 * Time-of-day greeting.
 *
 * The browser's clock, deliberately. The server's would greet a Tashkent
 * administrator with "good evening" at breakfast whenever the container runs UTC.
 */
function greeting(): string {
  const hour = new Date().getHours();
  if (hour < 12) return "Good morning";
  if (hour < 18) return "Good afternoon";
  return "Good evening";
}

/**
 * A relative timestamp, via Intl rather than a hand-rolled ladder.
 *
 * Intl.RelativeTimeFormat handles pluralisation and the locale's own phrasing;
 * "1 days ago" is the classic output of the version somebody writes by hand.
 */
function formatRelative(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "recently";

  const seconds = Math.round((then - Date.now()) / 1000);
  const format = new Intl.RelativeTimeFormat("en-GB", { numeric: "auto" });

  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ["year", 31_536_000],
    ["month", 2_592_000],
    ["day", 86_400],
    ["hour", 3_600],
    ["minute", 60],
  ];
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) {
      return format.format(Math.round(seconds / size), unit);
    }
  }
  return format.format(seconds, "second");
}
