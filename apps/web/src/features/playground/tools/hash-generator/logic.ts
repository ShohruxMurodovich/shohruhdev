/**
 * Cryptographic digests, via the platform's SubtleCrypto.
 *
 * ── WHY THERE IS NO MD5 ──
 *
 * Every other tool of this kind offers it, and Web Crypto deliberately does not
 * implement it. MD5 has had practical collisions since 2004 and chosen-prefix
 * collisions since 2019; it is unfit for anything a hash is normally used for.
 *
 * Adding it would mean shipping a hand-rolled implementation past a platform that
 * refuses to provide one, so that someone can use it for the checksum they should
 * not be using it for. SHA-1 IS offered — with a warning — because git and older
 * systems still emit it and reading an existing digest is a legitimate need.
 *
 * Async, because SubtleCrypto is: the browser runs these off the main thread.
 */

export type Algorithm = "SHA-1" | "SHA-256" | "SHA-384" | "SHA-512";

export const algorithms: { id: Algorithm; label: string; bits: number; note?: string }[] =
  [
    {
      id: "SHA-256",
      label: "SHA-256",
      bits: 256,
      note: "The default choice for almost everything.",
    },
    { id: "SHA-384", label: "SHA-384", bits: 384 },
    { id: "SHA-512", label: "SHA-512", bits: 512 },
    {
      id: "SHA-1",
      label: "SHA-1",
      bits: 160,
      note: "Broken since 2017 (SHAttered). Fine for reading a git object ID, not for anything that must resist an attacker.",
    },
  ];

/** Hash a string. */
export async function hashText(text: string, algorithm: Algorithm): Promise<string> {
  const bytes = new TextEncoder().encode(text);
  return hashBytes(bytes, algorithm);
}

/**
 * Hash raw bytes — used where re-encoding through a string would corrupt them.
 *
 * `Uint8Array<ArrayBuffer>` rather than a bare `Uint8Array`. TypeScript 5.7
 * onwards makes the backing buffer a type parameter, and an unparameterised
 * `Uint8Array` is `Uint8Array<ArrayBufferLike>` — which includes a view over a
 * SharedArrayBuffer. `crypto.subtle.digest` does not accept those, because
 * hashing memory another thread can mutate mid-operation has no defined result.
 * Naming the buffer type moves that from a runtime surprise to a compile error at
 * the call site.
 */
export async function hashBytes(
  bytes: Uint8Array<ArrayBuffer>,
  algorithm: Algorithm,
): Promise<string> {
  // The VIEW is passed, not `bytes.buffer`.
  //
  // digest() takes a BufferSource, and for an ArrayBufferView it hashes the
  // view's own window — honouring byteOffset and byteLength. Reaching for
  // `.buffer` is the mistake: for a subarray that is the whole underlying
  // allocation, so the digest would cover bytes the caller never passed.
  const digest = await crypto.subtle.digest(algorithm, bytes);
  return toHex(new Uint8Array(digest));
}

/** Hash a file without reading it all into memory as a string. */
export async function hashFile(file: File, algorithm: Algorithm): Promise<string> {
  const buffer = await file.arrayBuffer();
  const digest = await crypto.subtle.digest(algorithm, buffer);
  return toHex(new Uint8Array(digest));
}

/** Bytes → lowercase hex. */
export function toHex(bytes: Uint8Array): string {
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
}

/** Bytes → Base64, for the systems that quote digests that way. */
export function toBase64(hex: string): string {
  const bytes = Uint8Array.from(hex.match(/../g)!.map((pair) => parseInt(pair, 16)));
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

/**
 * Constant-time-ish comparison of two hex digests.
 *
 * The timing property is theatre in a browser tool — there is no remote attacker
 * measuring this — but the SHAPE is the thing worth demonstrating, and a
 * comparison that short-circuits on the first differing character is the habit
 * that becomes a real vulnerability when the same code moves server-side.
 */
export function digestsMatch(a: string, b: string): boolean {
  const left = a.trim().toLowerCase();
  const right = b.trim().toLowerCase();
  if (left.length !== right.length) return false;

  let diff = 0;
  for (let i = 0; i < left.length; i++) {
    diff |= left.charCodeAt(i) ^ right.charCodeAt(i);
  }
  return diff === 0;
}

/** Whether SubtleCrypto is available — it requires a secure context. */
export function isAvailable(): boolean {
  return typeof crypto !== "undefined" && typeof crypto.subtle !== "undefined";
}
