import { NextResponse, type NextRequest } from "next/server";

import { defaultDestination, safeRedirect } from "@/features/admin/lib/redirect";

/**
 * Route guard for /admin.
 *
 * ── NEXT 16 RENAMED THIS FILE ──
 *
 * What was `middleware.ts` exporting `middleware` is now `proxy.ts` exporting
 * `proxy`. The edge runtime is not supported here — it runs on Node, and that is
 * not configurable. `skipMiddlewareUrlNormalize` became `skipProxyUrlNormalize`.
 * A file named middleware.ts is simply never invoked, silently, which is the
 * worst possible failure for a security guard.
 *
 * ── WHAT THIS IS AND IS NOT ──
 *
 * It is a UX gate. It answers one question — "does this browser hold a refresh
 * cookie?" — and redirects to the login screen when it does not.
 *
 * It is NOT access control, and must never be mistaken for it. The cookie is
 * HttpOnly, so this code can see that it EXISTS but cannot verify it: the value
 * is a random 32-byte token whose only meaning is a row in Postgres, and checking
 * it here would mean a database round trip on every navigation. A forged cookie
 * of the right name passes this check and then fails every API call.
 *
 * That is the correct division. The API is the authority — it verifies the
 * signature, checks the denylist, loads the roles, and refuses. This exists so an
 * unauthenticated visitor sees a login form instead of an admin shell that flashes
 * into view and then fills with error states.
 */

/**
 * The refresh cookie's name, which differs by environment.
 *
 * `__Host-` is a browser-enforced prefix: a cookie with it must be Secure, must
 * have Path=/, and must NOT set Domain — which makes it impossible for a
 * subdomain to write. That is exactly what a session cookie wants, and it is also
 * why it cannot be used in development: `__Host-` requires Secure, and Secure
 * cookies are not set over plain http.
 *
 * Both names are checked rather than deriving one from NODE_ENV. The build's idea
 * of the environment and the API's cookie-secure setting are separate switches,
 * and a mismatch between them would lock an administrator out of a working panel.
 */
const refreshCookieNames = ["__Host-shdev_refresh", "shdev_refresh"] as const;

/** Where an unauthenticated visitor is sent. */
const loginPath = "/admin/login";

export function proxy(request: NextRequest) {
  const { pathname, search } = request.nextUrl;

  const hasSession = refreshCookieNames.some(
    (name) => request.cookies.get(name)?.value,
  );

  // Already on the login screen: let it render, and send an already-signed-in
  // visitor onward rather than making them sign in twice.
  if (pathname === loginPath) {
    if (hasSession) {
      const next = safeRedirect(request.nextUrl.searchParams.get("next"));
      return NextResponse.redirect(new URL(next, request.url));
    }
    return NextResponse.next();
  }

  if (hasSession) {
    return NextResponse.next();
  }

  /*
   Carry the destination through, so signing in lands where the visitor was going.

   The value is a PATH, and it is validated as one on the way back out —
   here and in the login form, both through the same `safeRedirect`. A `?next=`
   that a redirect follows without checking is an open redirect:
   `?next=https://evil.example` would send somebody who just authenticated
   straight to an attacker's page, wearing the trust of having arrived from this
   domain.

   Sharing the validator matters more than it looks: two copies of this rule is
   how one of them ends up missing the protocol-relative case.
  */
  const login = new URL(loginPath, request.url);
  if (pathname !== defaultDestination) {
    login.searchParams.set("next", pathname + search);
  }

  return NextResponse.redirect(login);
}

export const config = {
  /*
   Matched narrowly, on purpose.

   The proxy runs on every request that matches, and the public site is the part
   of this application that has to be fast. A broad matcher with an exclusion list
   still executes for every page, image and font — and the exclusion list is the
   thing that silently rots when a new asset route is added.

   `/admin/:path*` also covers `/admin` itself.
  */
  matcher: ["/admin", "/admin/:path*"],
};
