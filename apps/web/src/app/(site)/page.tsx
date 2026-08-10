import { Suspense } from "react";
import { Container, Section, Skeleton } from "@/components/ui";
import { Hero } from "@/features/home/hero";
import { Stats } from "@/features/home/stats";
import { FeaturedProjects } from "@/features/home/featured-projects";
import { TechStack } from "@/features/home/tech-stack";
import { Timeline } from "@/features/home/timeline";
import { Education } from "@/features/home/education";
import { TerminalPreview } from "@/features/home/terminal-preview";
import { GitHubHeatmap } from "@/features/home/github-heatmap";
import { LatestWriting } from "@/features/home/latest-writing";
import {
  getFeaturedProjects,
  getGitHubActivity,
  getLatestPosts,
  getProfile,
  getStats,
} from "@/lib/api/queries";
import { JsonLd, personJsonLd, profilePageJsonLd } from "@/lib/seo/jsonld";
import { isDegraded } from "@/lib/api/client";

/**
 * The landing page.
 *
 * Structured as independent Suspense boundaries rather than one top-level await, so
 * each section streams as its data resolves. Every reader is a `use cache` function,
 * which means all of this ends up in the prerendered static shell — the boundaries
 * are what keep the page fast if a cache entry is cold, not a permanent streaming
 * cost.
 *
 * The sections are ordered as an argument: who I am → the numbers → the work → the
 * tools → how I got here → where to find me. A visitor who reads only the first
 * screen still gets the claim; one who reads to the bottom gets the evidence.
 */
export default function HomePage() {
  return (
    <>
      <Suspense fallback={<HeroSkeleton />}>
        <HeroSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={180} />}>
        <StatsSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={520} />}>
        <FeaturedSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={360} />}>
        <StackSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={420} />}>
        <TimelineSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={280} />}>
        <EducationSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={420} />}>
        <WritingSection />
      </Suspense>

      <Suspense fallback={<SectionSkeleton height={320} />}>
        <TerminalSection />
      </Suspense>

      {/*
        The GitHub section is last for a reason beyond layout: it is the one section
        whose data comes from a third party, so it is the one most likely to be slow
        or degraded. Putting it at the bottom means a GitHub problem never delays
        anything a visitor sees first.
      */}
      <Suspense fallback={<SectionSkeleton height={280} />}>
        <GitHubSection />
      </Suspense>
    </>
  );
}

/**
 * The hero also emits the page's JSON-LD.
 *
 * Person and ProfilePage, both derived from the profile it already fetched — so the
 * structured data cannot drift from the rendered content, which is the usual failure
 * mode when JSON-LD is hand-maintained in a separate constant.
 */
async function HeroSection() {
  const profile = await getProfile();
  return (
    <>
      <JsonLd data={personJsonLd(profile)} />
      <JsonLd data={profilePageJsonLd(profile)} />
      <Hero profile={profile} />
    </>
  );
}

async function StatsSection() {
  const stats = await getStats();
  return <Stats stats={stats} />;
}

async function FeaturedSection() {
  const projects = await getFeaturedProjects(4);
  return <FeaturedProjects projects={projects} />;
}

async function WritingSection() {
  const posts = await getLatestPosts(3);
  return <LatestWriting posts={posts} />;
}

async function StackSection() {
  const profile = await getProfile();
  return <TechStack groups={profile.skill_groups} />;
}

async function TimelineSection() {
  const profile = await getProfile();
  return <Timeline entries={profile.timeline} />;
}

async function EducationSection() {
  const profile = await getProfile();
  return <Education education={profile.education} languages={profile.languages} />;
}

async function TerminalSection() {
  // Promise.all rather than sequential awaits: both are independent cached reads, and
  // awaiting them in series would double the latency on a cold cache for no reason.
  const [profile, stats] = await Promise.all([getProfile(), getStats()]);
  return <TerminalPreview profile={profile} stats={stats} />;
}

async function GitHubSection() {
  const [activity, profile] = await Promise.all([getGitHubActivity(), getProfile()]);

  // The username comes from the activity payload when GitHub answered, and from the
  // profile's GitHub link when it did not — so the "view profile" link works even in
  // the degraded state, which is when a visitor most wants it.
  const username = isDegraded(activity)
    ? usernameFromProfile(profile.social_links)
    : activity.username;

  return <GitHubHeatmap activity={activity} username={username} />;
}

function usernameFromProfile(
  links: { platform: string; url: string; handle?: string }[],
): string {
  const github = links.find((link) => link.platform === "github");
  if (!github) return "ShohruxMurodovich";
  // Prefer the stored handle; fall back to the last path segment of the URL.
  return (
    github.handle?.replace(/^@/, "") ??
    github.url.replace(/\/+$/, "").split("/").pop() ??
    "ShohruxMurodovich"
  );
}

function HeroSkeleton() {
  return (
    <section className="bg-aurora">
      <Container>
        <div className="flex flex-col gap-8 py-20 sm:py-28">
          <Skeleton className="h-7 w-64 rounded-full" />
          <div className="flex flex-col gap-4">
            <Skeleton className="h-12 w-full max-w-3xl" />
            <Skeleton className="h-12 w-2/3 max-w-2xl" />
            <Skeleton className="h-6 w-72" />
          </div>
          <div className="flex gap-3">
            <Skeleton className="h-12 w-40" />
            <Skeleton className="h-12 w-36" />
          </div>
        </div>
      </Container>
    </section>
  );
}

/**
 * A fixed-height section placeholder.
 *
 * The height is passed in and roughly matches the real section, because a fallback
 * that is shorter than its content makes the page jump when the content arrives —
 * which is a CLS hit caused by the loading state rather than by the content.
 */
function SectionSkeleton({ height }: { height: number }) {
  return (
    <Section spacing="tight" aria-hidden>
      <Container>
        <Skeleton style={{ height }} className="w-full rounded-xl" />
      </Container>
    </Section>
  );
}
