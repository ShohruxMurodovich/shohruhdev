"use client";

import * as React from "react";
import { useRouter } from "next/navigation";

import { href } from "@/lib/routes";

import {
  type Account,
  fetchAccount,
  refreshAccessToken,
  signIn as apiSignIn,
  signOut as apiSignOut,
  tokenStore,
} from "./lib/api";

/**
 * The admin session.
 *
 * Holds the authenticated account and keeps the access token alive. Everything
 * about the token itself lives in `lib/api.ts`; this is the React surface over it.
 */

type SessionState =
  /** Deciding whether there is a session — the refresh cookie has not been tried yet. */
  | { status: "loading" }
  | { status: "authenticated"; account: Account }
  | { status: "anonymous" };

type SessionValue = SessionState & {
  signIn: (email: string, password: string) => Promise<void>;
  signOut: () => Promise<void>;
  /** True when the account holds a permission. See the caveat on `can`. */
  can: (permission: string) => boolean;
  hasRole: (role: string) => boolean;
};

const SessionContext = React.createContext<SessionValue | null>(null);

/**
 * How long before expiry to refresh.
 *
 * The access token lives fifteen minutes. Refreshing sixty seconds out leaves
 * room for a slow round trip and for clock skew between the browser and the API
 * without ever letting a request go out with a token that expired in flight.
 */
const refreshLeadMs = 60_000;

/** Floor on the refresh timer, so a short or already-expired token cannot spin. */
const minRefreshDelayMs = 5_000;

export function SessionProvider({ children }: { children: React.ReactNode }) {
  const [state, setState] = React.useState<SessionState>({ status: "loading" });
  const router = useRouter();

  /*
   Bootstrap: try the refresh cookie.

   The access token is in memory, so a page load — or a hard refresh, or opening
   the admin in a new tab — starts with nothing. The refresh cookie is HttpOnly
   and survives, so the first thing the panel does is exchange it. That is why a
   returning administrator does not see a login form after every reload.
  */
  React.useEffect(() => {
    let cancelled = false;

    void (async () => {
      const refreshed = await refreshAccessToken();
      if (cancelled) return;

      if (!refreshed) {
        setState({ status: "anonymous" });
        return;
      }
      try {
        const account = await fetchAccount();
        if (!cancelled) setState({ status: "authenticated", account });
      } catch {
        if (!cancelled) setState({ status: "anonymous" });
      }
    })();

    return () => {
      cancelled = true;
    };
  }, []);

  /*
   Silent refresh, scheduled from the token's own expiry.

   A fixed interval would be wrong in both directions: too long and requests fail
   before it fires, too short and it burns refresh tokens for nothing. Deriving
   the delay from expiresAt means one refresh per token, a minute before it dies.

   Rescheduled whenever the token changes, because a successful refresh moves the
   expiry and the old timer is then aimed at the wrong moment.
  */
  React.useEffect(() => {
    if (state.status !== "authenticated") return;

    let timer: ReturnType<typeof setTimeout> | undefined;

    const schedule = () => {
      clearTimeout(timer);
      const expiresAt = tokenStore.expiresAt();
      if (expiresAt === 0) return;

      const delay = Math.max(expiresAt - Date.now() - refreshLeadMs, minRefreshDelayMs);
      timer = setTimeout(() => {
        void (async () => {
          if (!(await refreshAccessToken())) {
            // The refresh token is gone — expired, revoked, or its family was
            // killed by reuse detection. There is nothing to retry.
            setState({ status: "anonymous" });
          }
        })();
      }, delay);
    };

    schedule();
    const unsubscribe = tokenStore.subscribe(schedule);

    return () => {
      clearTimeout(timer);
      unsubscribe();
    };
  }, [state.status]);

  /*
   Refresh when the tab comes back.

   A laptop that slept for an hour has a dead token and a timer that fired into a
   frozen event loop — setTimeout does not run while the machine is suspended, and
   fires late rather than repeatedly on wake. Without this, the first click after
   opening the lid fails and the panel looks broken.
  */
  React.useEffect(() => {
    if (state.status !== "authenticated") return;

    const onVisible = () => {
      if (document.visibilityState !== "visible") return;
      if (tokenStore.expiresAt() - Date.now() > refreshLeadMs) return;

      void (async () => {
        if (!(await refreshAccessToken())) setState({ status: "anonymous" });
      })();
    };

    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, [state.status]);

  const signIn = React.useCallback(async (email: string, password: string) => {
    const account = await apiSignIn(email, password);
    setState({ status: "authenticated", account });
  }, []);

  const signOut = React.useCallback(async () => {
    await apiSignOut();
    setState({ status: "anonymous" });
    // Replace, not push: the admin page must not be reachable with the back
    // button after signing out. It would render its shell from the router cache
    // and then fail every request, which reads as a broken app rather than as a
    // completed sign-out.
    router.replace(href("/admin/login"));
  }, [router]);

  const value = React.useMemo<SessionValue>(() => {
    const permissions = state.status === "authenticated" ? state.account.permissions : [];
    const roles = state.status === "authenticated" ? state.account.roles : [];

    return {
      ...state,
      signIn,
      signOut,
      /**
       * Whether to SHOW a control. Not access control.
       *
       * Every one of these is checked again by the API on the request itself.
       * Hiding a button the caller cannot use is a courtesy — it stops them
       * discovering the limit by being refused — and nothing more. An admin holds
       * "*", which matches everything.
       */
      can: (permission: string) =>
        permissions.includes("*") || permissions.includes(permission),
      hasRole: (role: string) => roles.includes(role),
    };
  }, [state, signIn, signOut]);

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

/** Read the session. Throws outside the provider, which is a wiring bug. */
export function useSession(): SessionValue {
  const value = React.useContext(SessionContext);
  if (!value) {
    throw new Error("useSession must be used inside <SessionProvider>");
  }
  return value;
}

/**
 * Read the session, narrowed to an authenticated one.
 *
 * For everything rendered INSIDE the shell. The shell returns early for the
 * loading and anonymous states, so by the time a page renders, `account` is
 * guaranteed present — but the type system cannot see that across a component
 * boundary, and every page would otherwise open with a null check it can never
 * fail.
 *
 * The throw is the honest version of that guarantee: if it ever fires, a page has
 * been mounted outside the shell, which is a routing mistake and not a state the
 * UI should try to render.
 */
export function useAccount(): Omit<SessionValue, "status"> & {
  status: "authenticated";
  account: Account;
} {
  const session = useSession();
  if (session.status !== "authenticated") {
    throw new Error(
      "useAccount was called outside the admin shell, which only renders its " +
        "children once a session exists",
    );
  }
  return session;
}
