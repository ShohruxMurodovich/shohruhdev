"use client";

import * as React from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { LoaderCircle, LogIn } from "lucide-react";

import { Button } from "@/components/ui/button";
import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";

import { AdminApiError } from "./lib/api";
import { safeRedirect } from "./lib/redirect";
import { useSession } from "./session-provider";

/**
 * Sign-in form.
 *
 * The one screen in the admin that an unauthenticated visitor can reach, which
 * makes it the one screen where every detail of what it says matters.
 */
export function LoginForm() {
  const { status, signIn } = useSession();
  const router = useRouter();
  const searchParams = useSearchParams();

  const [email, setEmail] = React.useState("");
  const [password, setPassword] = React.useState("");
  const [error, setError] = React.useState<string | null>(null);
  const [pending, setPending] = React.useState(false);

  const destination = safeRedirect(searchParams.get("next"));

  /*
   Already signed in — a returning administrator whose refresh cookie is still
   good, or somebody who navigated back to /admin/login. Sent onward rather than
   shown a form they do not need.

   In an effect rather than during render, because router.replace is a side
   effect and calling it while rendering is a React error, not a style preference.
  */
  React.useEffect(() => {
    if (status === "authenticated") {
      router.replace(href(destination));
    }
  }, [status, destination, router]);

  async function onSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;

    setPending(true);
    setError(null);

    try {
      await signIn(email, password);
      router.replace(href(destination));
    } catch (cause) {
      setError(messageFor(cause));
      setPending(false);
      /*
       The password is cleared and the email is not.

       Retyping an address after a mistyped password is friction for no benefit —
       the address is not the secret. Clearing the password is what makes a second
       attempt a deliberate act rather than a click on a form that still holds the
       wrong value.
      */
      setPassword("");
    }
  }

  const busy = pending || status === "loading";

  return (
    <form onSubmit={onSubmit} className="space-y-5" noValidate>
      <div className="space-y-2">
        <label htmlFor="email" className="block text-sm font-medium text-foreground">
          Email
        </label>
        <input
          id="email"
          name="email"
          type="email"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
          required
          // The browser's own credential handling. `autoComplete` is what lets a
          // password manager fill this, and turning it off — which some sites do
          // believing it is safer — pushes people towards passwords they can type
          // from memory.
          autoComplete="username"
          autoFocus
          disabled={busy}
          className={inputClass}
          placeholder="you@example.com"
        />
      </div>

      <div className="space-y-2">
        <label htmlFor="password" className="block text-sm font-medium text-foreground">
          Password
        </label>
        <input
          id="password"
          name="password"
          type="password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          required
          autoComplete="current-password"
          disabled={busy}
          className={inputClass}
        />
      </div>

      {error ? (
        /*
         role="alert" so a screen reader announces the failure.

         Without it the message appears silently: a sighted user sees red text
         under the button, and somebody using a screen reader gets nothing at all
         and is left wondering whether the button worked.
        */
        <p
          role="alert"
          className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-fg"
        >
          {error}
        </p>
      ) : null}

      <Button type="submit" variant="primary" size="lg" className="w-full" disabled={busy}>
        {pending ? (
          <>
            <LoaderCircle className="animate-spin" aria-hidden="true" />
            Signing in…
          </>
        ) : (
          <>
            <LogIn aria-hidden="true" />
            Sign in
          </>
        )}
      </Button>
    </form>
  );
}

const inputClass = cn(
  "w-full rounded-lg border border-border-control bg-card px-3 py-2.5",
  "text-sm text-foreground placeholder:text-muted-foreground",
  "outline-none transition-[border-color,box-shadow] duration-150",
  "focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/40",
  "disabled:opacity-60",
);

/**
 * Turn a failure into something worth reading.
 *
 * The API answers every failed sign-in with one error, deliberately — telling
 * somebody an address exists but the password is wrong turns the endpoint into an
 * account-enumeration oracle. This does not try to guess past that: it repeats the
 * API's single message rather than inventing a more specific one.
 *
 * The cases it DOES distinguish are the ones where the remedy differs. Rate
 * limiting means wait; an unreachable API means the credentials were never the
 * problem, and somebody staring at "invalid email or password" while the API is
 * down will change a password that was always correct.
 */
function messageFor(cause: unknown): string {
  if (cause instanceof AdminApiError) {
    if (cause.status === 429) {
      return "Too many sign-in attempts. Wait a minute and try again.";
    }
    if (cause.isUnauthorized) {
      return "That email and password do not match an account.";
    }
    if (cause.isValidation) {
      return cause.details[0]?.message ?? cause.message;
    }
    if (cause.status >= 500 || cause.code === "invalid_response") {
      return "The API is not responding. This is not a problem with your credentials.";
    }
    return cause.message;
  }
  return "Could not reach the API. Check your connection and try again.";
}
