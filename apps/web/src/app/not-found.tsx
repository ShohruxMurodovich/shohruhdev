import Link from "next/link";
import { Container, Section } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";

/**
 * The 404 page.
 *
 * At the app root rather than inside the (site) group, so it also covers URLs that
 * match no route group at all. It renders without the site header, which is deliberate:
 * a 404 for a path like /projcts has no data fetch behind it, and rendering the shell
 * would mean a profile request to decorate an error.
 */
export default function NotFound() {
  return (
    <Section spacing="loose">
      <Container size="narrow">
        <div className="flex flex-col items-center gap-6 text-center">
          <p className="font-mono text-sm text-brand-fg">404</p>
          <h1 className="text-3xl font-semibold tracking-tight text-foreground sm:text-4xl">
            That page doesn&rsquo;t exist
          </h1>
          <p className="max-w-md text-pretty leading-relaxed text-muted-foreground">
            The link may be out of date, or the page may have moved. The projects index is
            the best place to pick up from.
          </p>
          <div className="flex flex-wrap items-center justify-center gap-3 pt-2">
            <Link href="/projects" className={buttonClass({ variant: "primary" })}>
              Browse projects
            </Link>
            <Link href="/" className={buttonClass({ variant: "secondary" })}>
              Home
            </Link>
          </div>
        </div>
      </Container>
    </Section>
  );
}
