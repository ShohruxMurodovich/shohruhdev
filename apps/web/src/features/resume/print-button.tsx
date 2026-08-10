"use client";

import { Printer } from "lucide-react";
import { Button } from "@/components/ui/button";

/**
 * Triggers the browser's print dialog.
 *
 * A tiny client island rather than making the whole résumé page client — window.print
 * is the only browser API the page needs, and it is behind one click.
 *
 * Not rendered as a download link to a PDF: there is no PDF. The résumé IS this page,
 * so the print stylesheet is the export path and there is nothing to keep in sync.
 */
export function PrintButton() {
  return (
    <Button variant="secondary" onClick={() => window.print()}>
      <Printer aria-hidden />
      Print / Save as PDF
    </Button>
  );
}
