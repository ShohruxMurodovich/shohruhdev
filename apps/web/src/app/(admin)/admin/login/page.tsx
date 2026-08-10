import { Suspense } from "react";
import type { Metadata } from "next";

import { LoginForm } from "@/features/admin/login-form";

export const metadata: Metadata = {
  title: "Sign in",
};

export default function LoginPage() {
  // `id="main"` is the root layout's skip-link target, and tabIndex={-1} is what
  // makes the browser move focus there rather than only scrolling. Every route
  // group provides it, because the link lives in the root layout.
  return (
    <main
      id="main"
      tabIndex={-1}
      className="flex min-h-dvh items-center justify-center px-5 py-16 outline-none"
    >
      <div className="w-full max-w-sm">
        <header className="mb-8 space-y-2">
          <h1 className="text-2xl font-semibold tracking-tight text-foreground">
            Sign in
          </h1>
          <p className="text-sm text-muted-foreground">
            shohruhdev.uz administration
          </p>
        </header>

        {/*
          Suspense because the form reads useSearchParams for the `?next=`
          destination. Under Cache Components a component that reads search
          params is dynamic by definition, and one without a Suspense boundary
          above it is a BUILD error rather than a runtime warning — the shell
          cannot be prerendered if part of it depends on the request.
        */}
        <Suspense fallback={<FormSkeleton />}>
          <LoginForm />
        </Suspense>
      </div>
    </main>
  );
}

/**
 * The skeleton matches the form's dimensions.
 *
 * Not decoration: a fallback shorter than the content it replaces makes the page
 * jump when the form arrives, which is a CLS hit on the one screen a visitor is
 * about to type into.
 */
function FormSkeleton() {
  return (
    <div className="space-y-5" aria-hidden="true">
      <div className="space-y-2">
        <div className="h-4 w-12 rounded bg-card" />
        <div className="h-11 rounded-lg bg-card" />
      </div>
      <div className="space-y-2">
        <div className="h-4 w-20 rounded bg-card" />
        <div className="h-11 rounded-lg bg-card" />
      </div>
      <div className="h-11 rounded-lg bg-card" />
    </div>
  );
}
