/**
 * Post-sign-in redirect validation.
 *
 * Its own module so it can be tested without mounting a form, and so there is one
 * implementation rather than one in the login page and another in the proxy —
 * which is exactly how the two drift until only one of them is checking.
 */

/** Where a visitor lands when no valid destination was supplied. */
export const defaultDestination = "/admin";

/**
 * Return `value` if it is a safe same-origin path, otherwise the default.
 *
 * ── OPEN REDIRECT ──
 *
 * A redirect that follows a caller-supplied URL without checking it is how a
 * phishing link borrows a real domain's credibility: the victim clicks a
 * shohruhdev.uz link, authenticates for real, and lands on an attacker's page
 * having just been trained that this flow is trustworthy. The credential was
 * never stolen — the trust was.
 *
 * The rules, and why each is here rather than just "starts with a slash":
 *
 *   `//evil.example`  is PROTOCOL-RELATIVE. It addresses another host and it
 *                     starts with a slash, so the naive check passes it.
 *   `/\evil.example`  browsers normalise backslashes to forward slashes in the
 *                     authority position, so this resolves like the above.
 *   `https://…`       an absolute URL — the obvious case.
 *
 * An allowlist of shapes, not a blocklist of attacks: the result must be a path
 * beginning with exactly one slash.
 */
export function safeRedirect(value: string | null | undefined): string {
  if (!value) return defaultDestination;

  /*
   Whitespace and control characters are REJECTED, not stripped.

   Stripping would change the path. An earlier draft of this used
   `replace(/[\s -]/g, "")` and quietly removed hyphens as well, turning
   /admin/skill-groups into /admin/skillgroups.

   And stripping is not even sound: the browser removes leading and trailing C0
   control characters and spaces before parsing a URL, so a stripped string and
   the original can denote different targets — the check would inspect one while
   the browser followed the other. Nothing this application generates contains
   them, so refusing outright costs nothing.
  */
  if (hasControlOrSpace(value)) return defaultDestination;

  if (!value.startsWith("/")) return defaultDestination;
  if (value.startsWith("//")) return defaultDestination;
  if (value.startsWith("/\\")) return defaultDestination;

  return value;
}

/**
 * True when the string contains a space or a C0/C1 control character.
 *
 * Written as a code-point scan rather than a regular expression with control
 * characters in it, which every linter flags and which is unreadable in a diff.
 */
function hasControlOrSpace(value: string): boolean {
  for (let i = 0; i < value.length; i++) {
    const code = value.charCodeAt(i);
    // 0x00–0x20 covers every C0 control plus the space; 0x7F is DEL.
    if (code <= 0x20 || code === 0x7f) return true;
  }
  return false;
}
