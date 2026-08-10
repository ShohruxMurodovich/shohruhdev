/**
 * JWT decoding.
 *
 * ── THIS TOOL DECODES. IT DOES NOT VERIFY. ──
 *
 * There is no parameter here for a secret or a public key, and that is a decision
 * rather than an omission. A "JWT debugger" with a secret field trains people to
 * paste production signing keys into a web page, and enough of those pages have
 * exfiltrated them that it is a known incident class. Verification belongs on the
 * server that issued the token.
 *
 * The signature is shown as opaque bytes and explicitly labelled unverified, which
 * is the honest presentation of what a decoder can tell you.
 *
 * Pure: no DOM, no React, no network.
 */

export type JwtClaim = {
  key: string;
  value: unknown;
  /** Set for registered claims, e.g. "Issued at". */
  label?: string;
  /** A rendered interpretation, e.g. a date for `exp`. */
  rendered?: string;
};

export type DecodedJwt = {
  header: Record<string, unknown>;
  payload: Record<string, unknown>;
  /** Raw base64url, never decoded — it is bytes, not text. */
  signature: string;
  claims: JwtClaim[];
  warnings: string[];
  /** Absent when the token carries no `exp`. */
  expiry?: {
    at: Date;
    expired: boolean;
    /** Human-readable time to or since expiry. */
    relative: string;
  };
  /** Set when `nbf` is in the future — the token is not yet valid. */
  notYetValid?: { at: Date; relative: string };
};

export type DecodeResult = { ok: true; value: DecodedJwt } | { ok: false; error: string };

/**
 * Registered claim names from RFC 7519 §4.1, plus the handful of OIDC ones that
 * turn up constantly. Anything else is shown with its raw key.
 */
const claimLabels: Record<string, string> = {
  iss: "Issuer",
  sub: "Subject",
  aud: "Audience",
  exp: "Expires at",
  nbf: "Not before",
  iat: "Issued at",
  jti: "JWT ID",
  // OIDC / common vendor claims
  azp: "Authorised party",
  scope: "Scope",
  scp: "Scope",
  email: "Email",
  email_verified: "Email verified",
  name: "Name",
  preferred_username: "Username",
  roles: "Roles",
  typ: "Type",
  alg: "Algorithm",
  kid: "Key ID",
};

/** Claims whose value is a NumericDate — seconds since the epoch, per RFC 7519. */
const dateClaims = new Set(["exp", "nbf", "iat", "auth_time", "updated_at"]);

/**
 * Decode a token.
 *
 * `now` is injected rather than read from the clock so expiry rendering is
 * testable without freezing time globally.
 */
export function decodeJwt(token: string, now: Date = new Date()): DecodeResult {
  const trimmed = token.trim().replace(/^Bearer\s+/i, "");

  if (trimmed === "") return { ok: false, error: "Paste a token to decode it." };

  const parts = trimmed.split(".");
  if (parts.length !== 3) {
    return {
      ok: false,
      error:
        parts.length < 3
          ? `A JWT has three dot-separated parts; this has ${parts.length}. If you copied from a header, drop the "Bearer " prefix.`
          : `A JWT has three dot-separated parts; this has ${parts.length}.`,
    };
  }

  const [rawHeader, rawPayload, signature] = parts;

  const header = decodeSegment(rawHeader, "header");
  if (!header.ok) return header;

  const payload = decodeSegment(rawPayload, "payload");
  if (!payload.ok) return payload;

  const warnings: string[] = [];

  const alg = header.value["alg"];
  if (typeof alg === "string" && alg.toLowerCase() === "none") {
    // The classic JWT vulnerability: a verifier that honours alg=none accepts any
    // token. Worth flagging loudly, because seeing it usually means something
    // upstream is misconfigured rather than that the token is harmless.
    warnings.push(
      'The header says alg="none", meaning the token is unsigned. Any verifier that honours this accepts a token anyone can forge.',
    );
  }
  if (alg === undefined) {
    warnings.push("The header has no `alg`, which RFC 7515 requires.");
  }
  if (signature === "" && alg !== "none") {
    warnings.push("The signature segment is empty but the header claims an algorithm.");
  }

  const claims = buildClaims(payload.value);

  const result: DecodedJwt = {
    header: header.value,
    payload: payload.value,
    signature,
    claims,
    warnings,
  };

  const exp = numericDate(payload.value["exp"]);
  if (exp) {
    const expired = exp.getTime() <= now.getTime();
    result.expiry = { at: exp, expired, relative: relativeTime(exp, now) };
  }

  const nbf = numericDate(payload.value["nbf"]);
  if (nbf && nbf.getTime() > now.getTime()) {
    result.notYetValid = { at: nbf, relative: relativeTime(nbf, now) };
  }

  const iat = numericDate(payload.value["iat"]);
  if (iat && iat.getTime() > now.getTime() + 60_000) {
    // A minute of tolerance, because a small forward skew between the issuer's
    // clock and the reader's is normal and not worth a warning.
    warnings.push("`iat` is in the future — the issuer's clock may be ahead of yours.");
  }

  return { ok: true, value: result };
}

type SegmentResult =
  { ok: true; value: Record<string, unknown> } | { ok: false; error: string };

function decodeSegment(segment: string, which: string): SegmentResult {
  let json: string;
  try {
    json = base64UrlToString(segment);
  } catch {
    return { ok: false, error: `The ${which} is not valid base64url.` };
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(json);
  } catch {
    return { ok: false, error: `The ${which} decoded, but it is not valid JSON.` };
  }

  if (parsed === null || typeof parsed !== "object" || Array.isArray(parsed)) {
    return { ok: false, error: `The ${which} must be a JSON object.` };
  }

  return { ok: true, value: parsed as Record<string, unknown> };
}

/**
 * base64url → string.
 *
 * Three differences from plain base64, all of which break `atob` if unhandled:
 * `-` and `_` replace `+` and `/`, and the `=` padding is omitted. The final
 * TextDecoder pass is what makes non-ASCII claims — a name with an accent, a
 * Cyrillic subject — decode correctly; `atob` alone yields mojibake because it
 * produces one byte per character.
 */
export function base64UrlToString(input: string): string {
  const base64 = input.replace(/-/g, "+").replace(/_/g, "/");
  const padded = base64.padEnd(Math.ceil(base64.length / 4) * 4, "=");

  const binary = atob(padded);
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return new TextDecoder("utf-8", { fatal: false }).decode(bytes);
}

function buildClaims(payload: Record<string, unknown>): JwtClaim[] {
  return Object.entries(payload).map(([key, value]) => {
    const claim: JwtClaim = { key, value, label: claimLabels[key] };

    if (dateClaims.has(key)) {
      const date = numericDate(value);
      // Only annotate when it really parses as a date. Some issuers put a string
      // in `updated_at`, and rendering "Invalid Date" would be worse than nothing.
      if (date) claim.rendered = date.toISOString().replace(".000", "");
    }
    return claim;
  });
}

/**
 * Interpret a NumericDate.
 *
 * RFC 7519 defines these as SECONDS since the epoch. Values are still checked for
 * plausibility, because a token minted by code that used `Date.now()` directly
 * carries milliseconds and would otherwise render as a date in the year 55000 —
 * which is a real bug worth surfacing as a sane date rather than nonsense.
 */
export function numericDate(value: unknown): Date | undefined {
  if (typeof value !== "number" || !Number.isFinite(value)) return undefined;

  // 1e11 seconds is the year 5138; anything larger is milliseconds.
  const ms = Math.abs(value) > 1e11 ? value : value * 1000;
  const date = new Date(ms);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

/** "in 42 minutes" / "3 days ago". */
export function relativeTime(target: Date, now: Date): string {
  const deltaSeconds = Math.round((target.getTime() - now.getTime()) / 1000);
  const absolute = Math.abs(deltaSeconds);

  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ["second", 60],
    ["minute", 60],
    ["hour", 24],
    ["day", 30],
    ["month", 12],
    ["year", Number.POSITIVE_INFINITY],
  ];

  let value = absolute;
  let unit: Intl.RelativeTimeFormatUnit = "second";

  for (const [name, limit] of units) {
    unit = name;
    if (value < limit) break;
    value = Math.round(value / limit);
  }

  // Pinned to en-GB rather than the visitor's locale: the rest of this tool's
  // output is in English, and a half-translated interface reads as broken.
  return new Intl.RelativeTimeFormat("en-GB", { numeric: "auto" }).format(
    deltaSeconds < 0 ? -value : value,
    unit,
  );
}
