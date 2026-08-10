import { Globe, Mail, Phone } from "lucide-react";
import { GithubIcon, LinkedinIcon, TelegramIcon } from "@/components/icons/brands";
import { cn } from "@/lib/utils";
import { buttonClass } from "@/components/ui/button";
import type { SocialLink, SocialPlatform } from "@/lib/schemas";

/**
 * Platform → icon.
 *
 * A static map rather than a dynamic `lucide-react` lookup by the `icon` string the
 * database stores. Dynamic access defeats `optimizePackageImports`, and lucide
 * re-exports thousands of icons — the whole barrel would end up in the bundle to
 * render five of them.
 *
 * The brand marks come from components/icons/brands.tsx because lucide 1.x removed
 * every brand icon for trademark reasons. Twitter has no mark here and falls back to
 * a generic globe: there is no Twitter/X link in the résumé, so shipping a logo for a
 * platform that is not listed would be decoration.
 */
type IconComponent = React.ComponentType<{ className?: string }>;

const platformIcons: Record<SocialPlatform, IconComponent> = {
  github: GithubIcon,
  linkedin: LinkedinIcon,
  telegram: TelegramIcon,
  email: Mail,
  phone: Phone,
  twitter: Globe,
  website: Globe,
};

/**
 * Whether a URL leaves the browser.
 *
 * mailto: and tel: are handed to another application, so `target="_blank"` on them
 * opens a blank tab that never closes — a small but very visible bug.
 */
function isExternalHttp(url: string) {
  return url.startsWith("http://") || url.startsWith("https://");
}

export function SocialLinks({
  links,
  variant = "buttons",
  className,
}: {
  links: SocialLink[];
  variant?: "buttons" | "list" | "icons";
  className?: string;
}) {
  if (links.length === 0) return null;

  if (variant === "list") {
    return (
      <ul className={cn("flex flex-col text-sm", className)}>
        {links.map((link) => {
          const Icon = platformIcons[link.platform];
          const external = isExternalHttp(link.url);
          return (
            <li key={link.id}>
              <a
                href={link.url}
                {...(external
                  ? {
                      target: "_blank",
                      // noreferrer as well as noopener. noopener closes the
                      // window.opener hole; noreferrer also stops leaking the
                      // referring URL to the destination.
                      rel: "noopener noreferrer",
                    }
                  : {})}
                /*
                  min-h-6 and vertical padding, for the same WCAG 2.5.8 reason as the
                  footer nav: a 14px text line is ~17-20px tall, under the 24px minimum,
                  and 6px of gap is not enough spacing to qualify for the exception.
                */
                className="inline-flex min-h-6 items-center gap-2 rounded py-1 text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Icon className="size-3.5" />
                <span>{link.label || link.platform}</span>
                {external && (
                  // Announced to screen readers, invisible on screen. A link that
                  // opens a new tab without warning is disorienting for anyone
                  // relying on browser history to get back.
                  <span className="sr-only">(opens in a new tab)</span>
                )}
              </a>
            </li>
          );
        })}
      </ul>
    );
  }

  if (variant === "icons") {
    return (
      <ul className={cn("flex items-center gap-1", className)}>
        {links.map((link) => {
          const Icon = platformIcons[link.platform];
          const external = isExternalHttp(link.url);
          return (
            <li key={link.id}>
              <a
                href={link.url}
                {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
                className={buttonClass({ variant: "ghost", size: "icon" })}
                // The visible content is an icon, so the accessible name has to come
                // from the label. Without it the link announces as its URL.
                aria-label={`${link.label || link.platform}${
                  link.handle ? ` — ${link.handle}` : ""
                }${external ? " (opens in a new tab)" : ""}`}
              >
                <Icon className="size-4" />
              </a>
            </li>
          );
        })}
      </ul>
    );
  }

  return (
    <div className={cn("flex flex-wrap items-center gap-2", className)}>
      {links.map((link) => {
        const Icon = platformIcons[link.platform];
        const external = isExternalHttp(link.url);
        return (
          <a
            key={link.id}
            href={link.url}
            {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
            className={buttonClass({ variant: "secondary", size: "md" })}
          >
            <Icon className="size-4" />
            <span>{link.label || link.platform}</span>
            {external && <span className="sr-only">(opens in a new tab)</span>}
          </a>
        );
      })}
    </div>
  );
}
