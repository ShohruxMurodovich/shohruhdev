/**
 * Base64 and base64url, Unicode-correct in both directions.
 *
 * The reason this is more than two calls to `btoa`/`atob`: those functions operate
 * on "binary strings" — one character per byte — so `btoa("café")` throws
 * `InvalidCharacterError`, and `btoa(unescape(encodeURIComponent(s)))`, the
 * workaround everyone copies, relies on two functions deprecated since ES3.
 *
 * TextEncoder/TextDecoder do the UTF-8 conversion properly, and every path here
 * goes through them.
 */

export type Variant = "standard" | "url";

/** Encode text as Base64. */
export function encodeBase64(text: string, variant: Variant): string {
  if (text === "") return "";

  const bytes = new TextEncoder().encode(text);
  return bytesToBase64(bytes, variant);
}

export type DecodeResult = { ok: true; value: string } | { ok: false; error: string };

/**
 * Decode Base64 to text.
 *
 * Accepts either variant regardless of the selected one — a decoder that rejects
 * base64url because a toggle says "standard" is being pedantic about the one thing
 * it could trivially handle. The variant only affects encoding.
 */
export function decodeBase64(input: string): DecodeResult {
  const cleaned = input.trim().replace(/\s+/g, "");
  if (cleaned === "") return { ok: true, value: "" };

  const bytes = base64ToBytes(cleaned);
  if (!bytes.ok) return bytes;

  // `fatal: true` so invalid UTF-8 is an error rather than a string of U+FFFD
  // replacement characters. Silently returning "������" for a decoded PNG is the
  // kind of output that sends someone hunting for a bug in their own encoder.
  try {
    return {
      ok: true,
      value: new TextDecoder("utf-8", { fatal: true }).decode(bytes.value),
    };
  } catch {
    return {
      ok: false,
      error:
        "Decoded successfully, but the bytes are not valid UTF-8 text — this looks like binary data (an image, a key, a compressed blob) rather than a string.",
    };
  }
}

type BytesResult = { ok: true; value: Uint8Array } | { ok: false; error: string };

/** Base64 (either variant) → bytes. */
export function base64ToBytes(input: string): BytesResult {
  const normalised = input.replace(/-/g, "+").replace(/_/g, "/");

  if (!/^[A-Za-z0-9+/]*={0,2}$/.test(normalised)) {
    const bad = [...normalised].find((char) => !/[A-Za-z0-9+/=]/.test(char));
    return {
      ok: false,
      error: bad
        ? `Not valid Base64: ${JSON.stringify(bad)} is not a Base64 character.`
        : "Not valid Base64: padding may only appear at the end.",
    };
  }

  // base64url omits padding, so it is restored before handing the string to atob,
  // which requires a length divisible by four.
  const padded = normalised.padEnd(Math.ceil(normalised.length / 4) * 4, "=");

  try {
    const binary = atob(padded);
    return { ok: true, value: Uint8Array.from(binary, (char) => char.charCodeAt(0)) };
  } catch {
    return {
      ok: false,
      error: "Not valid Base64: the length is wrong, even after padding.",
    };
  }
}

/** Bytes → Base64. */
export function bytesToBase64(bytes: Uint8Array, variant: Variant): string {
  // Chunked, because `String.fromCharCode(...bytes)` spreads every byte as an
  // argument and blows the call-stack limit somewhere around 100 KB — which is
  // exactly the size of file someone drops in to test it.
  const chunkSize = 0x8000;
  let binary = "";
  for (let i = 0; i < bytes.length; i += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunkSize));
  }

  const base64 = btoa(binary);
  if (variant === "standard") return base64;

  // RFC 4648 §5: base64url substitutes the two non-alphanumeric characters and
  // drops padding, so the result is safe in a URL path or query without escaping.
  return base64.replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/** A short description of what the decoded bytes appear to be. */
export function sniffContent(bytes: Uint8Array): string | undefined {
  if (bytes.length < 4) return undefined;

  const signatures: [number[], string][] = [
    [[0x89, 0x50, 0x4e, 0x47], "PNG image"],
    [[0xff, 0xd8, 0xff], "JPEG image"],
    [[0x47, 0x49, 0x46, 0x38], "GIF image"],
    [[0x25, 0x50, 0x44, 0x46], "PDF document"],
    [[0x50, 0x4b, 0x03, 0x04], "ZIP archive (or .docx/.xlsx/.jar)"],
    [[0x1f, 0x8b], "gzip data"],
    [[0x52, 0x49, 0x46, 0x46], "RIFF container (WAV/WebP)"],
  ];

  for (const [magic, name] of signatures) {
    if (magic.every((byte, index) => bytes[index] === byte)) return name;
  }
  return undefined;
}

/** Format a byte count for display. */
export function formatBytes(count: number): string {
  if (count < 1024) return `${count} B`;
  if (count < 1024 * 1024) return `${(count / 1024).toFixed(1)} KB`;
  return `${(count / (1024 * 1024)).toFixed(2)} MB`;
}

/**
 * The size penalty of Base64.
 *
 * Always 4/3 plus padding, and worth showing: it is the number that decides
 * whether inlining an asset as a data URI is a good idea.
 */
export function encodedOverhead(rawBytes: number, encodedBytes: number): string {
  if (rawBytes === 0) return "";
  const percent = Math.round((encodedBytes / rawBytes - 1) * 100);
  return `+${percent}%`;
}
