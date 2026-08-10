import * as React from "react";

/**
 * Brand marks.
 *
 * lucide-react 1.x REMOVED every brand icon — `Github`, `Linkedin`, `Twitter` and the
 * rest no longer exist, for trademark reasons. Any tutorial or snippet importing them
 * from lucide is written against 0.x.
 *
 * These are inlined rather than solved with a `simple-icons` dependency. Three marks
 * at one path element each is well under a kilobyte; the package is thousands of
 * icons and a build-time transform to tree-shake them.
 *
 * Paths are the official marks at a 24×24 viewBox. `currentColor` throughout, so they
 * inherit text colour the same way the lucide icons do and need no per-usage styling.
 */

type IconProps = React.SVGProps<SVGSVGElement>;

/**
 * Shared attributes.
 *
 * `aria-hidden` and `focusable="false"` by default. These are decorative — the
 * accessible name always comes from the link or button that contains them, and an SVG
 * that is focusable in IE-derived engines inserts a phantom tab stop. Both can be
 * overridden by a caller that genuinely needs a labelled standalone icon.
 */
function base(props: IconProps) {
  return {
    viewBox: "0 0 24 24",
    fill: "currentColor",
    xmlns: "http://www.w3.org/2000/svg",
    "aria-hidden": true,
    focusable: "false" as const,
    // Matches lucide's default sizing so the two sets are interchangeable in a row.
    width: "1em",
    height: "1em",
    ...props,
  };
}

export function GithubIcon(props: IconProps) {
  return (
    <svg {...base(props)}>
      <path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" />
    </svg>
  );
}

export function LinkedinIcon(props: IconProps) {
  return (
    <svg {...base(props)}>
      <path d="M20.447 20.452h-3.554v-5.569c0-1.328-.027-3.037-1.852-3.037-1.853 0-2.136 1.445-2.136 2.939v5.667H9.351V9h3.414v1.561h.046c.477-.9 1.637-1.85 3.37-1.85 3.601 0 4.267 2.37 4.267 5.455v6.286zM5.337 7.433a2.062 2.062 0 0 1-2.063-2.065 2.064 2.064 0 1 1 2.063 2.065zm1.782 13.019H3.555V9h3.564v11.452zM22.225 0H1.771C.792 0 0 .774 0 1.729v20.542C0 23.227.792 24 1.771 24h20.451C23.2 24 24 23.227 24 22.271V1.729C24 .774 23.2 0 22.222 0h.003z" />
    </svg>
  );
}

export function TelegramIcon(props: IconProps) {
  return (
    <svg {...base(props)}>
      <path d="M11.944 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.056 0zm4.962 7.224c.1-.002.321.023.465.14a.506.506 0 0 1 .171.325c.016.093.036.306.02.472-.18 1.898-.962 6.502-1.36 8.627-.168.9-.499 1.201-.82 1.23-.696.065-1.225-.46-1.9-.902-1.056-.693-1.653-1.124-2.678-1.8-.31-.203-.988-.545-.988-.545s-.472-.303-.29-.663c.076-.15 1.163-1.088 1.98-1.877.34-.328.673-.646.919-.888.352-.348.556-.556.556-.556s.204-.204-.028-.34c-.232-.135-.5.03-.5.03s-3.36 2.194-3.755 2.451c-.24.156-.492.161-.71.093-.518-.162-.998-.31-1.6-.516-.741-.253-1.298-.412-1.253-.815.045-.403.6-.62.6-.62s7.822-3.21 8.998-3.7c.44-.183.856-.243 1.173-.146z" />
    </svg>
  );
}
