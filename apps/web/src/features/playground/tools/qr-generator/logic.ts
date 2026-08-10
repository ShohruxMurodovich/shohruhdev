import { encode } from "uqr";

/**
 * QR generation.
 *
 * `uqr` does the encoding — Reed–Solomon, mask selection and the rest — because a
 * QR code either scans or it does not, and a hand-rolled encoder that is subtly
 * wrong produces a square that looks right and fails at the till. It is 77 KB,
 * zero-dependency, and lazily loaded with this tool only.
 *
 * The RENDERING is ours. uqr returns the raw module matrix, so the SVG below is
 * built here — which is what lets the code use the design system's colours, follow
 * the theme, and scale losslessly instead of being a fixed-size canvas bitmap.
 */

export type ErrorCorrection = "L" | "M" | "Q" | "H";

export const errorLevels: { id: ErrorCorrection; label: string; recovers: string }[] = [
  { id: "L", label: "L — Low", recovers: "~7% recoverable" },
  { id: "M", label: "M — Medium", recovers: "~15% recoverable" },
  { id: "Q", label: "Q — Quartile", recovers: "~25% recoverable" },
  { id: "H", label: "H — High", recovers: "~30% recoverable" },
];

export type QrResult =
  | { ok: true; matrix: boolean[][]; size: number; version: number }
  | { ok: false; error: string };

/** Encode text to a module matrix. */
export function encodeQr(text: string, level: ErrorCorrection): QrResult {
  if (text === "") return { ok: false, error: "Enter some text or a URL." };

  try {
    const result = encode(text, { ecc: level, border: 0 });
    return {
      ok: true,
      matrix: result.data as boolean[][],
      size: result.size,
      version: result.version,
    };
  } catch (error) {
    // The realistic failure is exceeding capacity, which depends on the error
    // level and the character set. The message names both, because "too long" on
    // its own leaves the visitor guessing which knob to turn.
    return {
      ok: false,
      error:
        error instanceof Error && /too long|capacity|exceed/i.test(error.message)
          ? `Too much data for a QR code at error level ${level}. Shorten the text, or drop to level L for more capacity.`
          : error instanceof Error
            ? error.message
            : "Could not encode that.",
    };
  }
}

export type RenderOptions = {
  /** Modules of quiet zone. The spec requires 4; fewer and scanners struggle. */
  border: number;
  /** CSS colour for the dark modules. */
  foreground: string;
  /** CSS colour for the light modules, or "transparent". */
  background: string;
};

/**
 * Render a matrix as SVG.
 *
 * ── ONE PATH, NOT ONE RECT PER MODULE ──
 *
 * A version-10 code is 57×57, so a rect-per-module SVG is over three thousand
 * elements — a document that is slow to parse, slow to paint and enormous to copy.
 * Emitting a single `<path>` whose `d` accumulates one `M`/`h`/`v` run per dark
 * module keeps it to one element and roughly a tenth of the bytes.
 *
 * `shape-rendering="crispEdges"` matters: without it the renderer antialiases the
 * module boundaries, and the resulting grey fringe is exactly what makes a scanner
 * hesitate on a small code.
 */
export function renderSvg(
  matrix: boolean[][],
  size: number,
  options: RenderOptions,
): string {
  const { border, foreground, background } = options;
  const total = size + border * 2;

  let path = "";
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      if (!matrix[y][x]) continue;
      // Horizontal runs are merged: a row of eight dark modules becomes one
      // 8-wide rectangle rather than eight 1-wide ones.
      let run = 1;
      while (x + run < size && matrix[y][x + run]) run++;
      path += `M${x + border} ${y + border}h${run}v1h-${run}z`;
      x += run - 1;
    }
  }

  const backgroundRect =
    background === "transparent"
      ? ""
      : `<rect width="${total}" height="${total}" fill="${background}"/>`;

  return [
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${total} ${total}"`,
    ` width="${total * 8}" height="${total * 8}" shape-rendering="crispEdges"`,
    // The role and title make the image announceable; without them a screen
    // reader finds an unlabelled graphic.
    ` role="img" aria-label="QR code">`,
    backgroundRect,
    `<path d="${path}" fill="${foreground}"/>`,
    `</svg>`,
  ].join("");
}

/**
 * Capacity, so the UI can show how close to the limit the input is.
 *
 * Byte-mode capacities per version and error level, from ISO/IEC 18004. Only the
 * versions this tool is likely to produce are listed; beyond that the encoder's
 * own error is the source of truth.
 */
const byteCapacity: Record<ErrorCorrection, number[]> = {
  //     v1   v2   v3   v4   v5   v6   v7   v8   v9  v10
  L: [17, 32, 53, 78, 106, 134, 154, 192, 230, 271],
  M: [14, 26, 42, 62, 84, 106, 122, 152, 180, 213],
  Q: [11, 20, 32, 46, 60, 74, 86, 108, 130, 151],
  H: [7, 14, 24, 34, 44, 58, 64, 84, 98, 119],
};

/** The byte capacity of a given version and level, when known. */
export function capacityFor(version: number, level: ErrorCorrection): number | undefined {
  return byteCapacity[level][version - 1];
}

/** UTF-8 byte length — QR encodes bytes, so this is what counts against capacity. */
export function byteLength(text: string): number {
  return new TextEncoder().encode(text).length;
}

export const qrExamples: { label: string; value: string }[] = [
  { label: "This site", value: "https://shohruhdev.uz" },
  { label: "Wi-Fi", value: "WIFI:T:WPA;S:NetworkName;P:password;;" },
  { label: "Contact", value: "MECARD:N:Abdullaev,Shohrux;EMAIL:shohrux.job@gmail.com;;" },
  { label: "Plain text", value: "Nothing you type here leaves your browser." },
];
