/**
 * UUID generation and inspection.
 *
 * Generation uses `crypto.getRandomValues` — never `Math.random`, which is not a
 * CSPRNG and whose output V8 will happily repeat across contexts. `crypto.randomUUID`
 * is used for v4 where available, and v7 is assembled by hand because no platform
 * API produces one yet.
 *
 * The inspector is the half people rarely build: paste a UUID and read back what it
 * actually encodes.
 */

export type UuidVersion = "v4" | "v7";

/**
 * A random (version 4) UUID.
 *
 * `crypto.randomUUID` is preferred: it is the platform's own implementation, it is
 * faster, and it cannot get the version or variant bits wrong. The manual path
 * exists for non-secure contexts, where `randomUUID` is undefined — a page served
 * over plain http on a LAN, for instance.
 */
export function uuidV4(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();

  const bytes = crypto.getRandomValues(new Uint8Array(16));
  // Version 4 in the high nibble of byte 6, RFC 4122 variant in the top two bits
  // of byte 8. Skipping these is how hand-rolled generators produce strings that
  // look like UUIDs and fail a strict parser.
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  return formatUuid(bytes);
}

/**
 * A time-ordered (version 7) UUID, per RFC 9562.
 *
 * Layout: 48 bits of Unix milliseconds, 4 bits of version, 12 bits of random,
 * 2 bits of variant, 62 bits of random.
 *
 * The reason to prefer this over v4 for a database key is the same reason this
 * project uses it: v7 values sort by creation time, so B-tree inserts land at the
 * right edge of the index instead of scattering across it and dirtying pages
 * everywhere.
 *
 * `now` is a parameter so tests can pin it.
 */
export function uuidV7(now: number = Date.now()): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));

  // 48-bit big-endian timestamp. Written with division rather than bit shifts
  // above bit 31, because JavaScript's bitwise operators coerce to int32 and
  // would silently truncate a millisecond timestamp (currently ~41 bits).
  const ms = Math.floor(now);
  bytes[0] = Math.floor(ms / 2 ** 40) & 0xff;
  bytes[1] = Math.floor(ms / 2 ** 32) & 0xff;
  bytes[2] = Math.floor(ms / 2 ** 24) & 0xff;
  bytes[3] = Math.floor(ms / 2 ** 16) & 0xff;
  bytes[4] = Math.floor(ms / 2 ** 8) & 0xff;
  bytes[5] = ms & 0xff;

  bytes[6] = (bytes[6] & 0x0f) | 0x70; // version 7
  bytes[8] = (bytes[8] & 0x3f) | 0x80; // RFC 9562 variant

  return formatUuid(bytes);
}

/** Generate `count` UUIDs of the given version. */
export function generate(version: UuidVersion, count: number): string[] {
  const out: string[] = [];
  for (let i = 0; i < count; i++) {
    out.push(version === "v4" ? uuidV4() : uuidV7());
  }
  return out;
}

/** 16 bytes → canonical 8-4-4-4-12 hex. */
export function formatUuid(bytes: Uint8Array): string {
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20, 32),
  ].join("-");
}

export type UuidInfo = {
  canonical: string;
  version: number | "unknown";
  versionName: string;
  variant: string;
  /** Present for v1, v6 and v7 — the versions that carry a timestamp. */
  timestamp?: Date;
  hex: string;
  /** As a URN, per RFC 9562 §4. */
  urn: string;
  /** Nil (all zero) and max (all one) are special values worth naming. */
  special?: string;
};

export type InspectResult = { ok: true; value: UuidInfo } | { ok: false; error: string };

const versionNames: Record<number, string> = {
  1: "v1 — time-based (MAC address)",
  2: "v2 — DCE security",
  3: "v3 — name-based (MD5)",
  4: "v4 — random",
  5: "v5 — name-based (SHA-1)",
  6: "v6 — reordered time-based",
  7: "v7 — time-ordered (Unix ms)",
  8: "v8 — custom",
};

/** Read back what a UUID encodes. */
export function inspect(input: string): InspectResult {
  const cleaned = input
    .trim()
    .replace(/^urn:uuid:/i, "")
    .replace(/^[{(]|[})]$/g, "")
    .replace(/-/g, "");

  if (cleaned === "") return { ok: false, error: "Paste a UUID to inspect it." };
  if (!/^[0-9a-fA-F]{32}$/.test(cleaned)) {
    return {
      ok: false,
      error:
        cleaned.length === 32
          ? "That is 32 characters but contains something other than hex digits."
          : `A UUID is 32 hex digits; this has ${cleaned.length}.`,
    };
  }

  const hex = cleaned.toLowerCase();
  const bytes = Uint8Array.from(
    hex.match(/../g)!.map((pair) => Number.parseInt(pair, 16)),
  );
  const canonical = formatUuid(bytes);

  const special =
    hex === "0".repeat(32)
      ? "The nil UUID — all zero bits, RFC 9562 §5.9"
      : hex === "f".repeat(32)
        ? "The max UUID — all one bits, RFC 9562 §5.10"
        : undefined;

  const version = bytes[6] >> 4;
  const info: UuidInfo = {
    canonical,
    version: versionNames[version] ? version : "unknown",
    versionName: versionNames[version] ?? `unrecognised (${version})`,
    variant: describeVariant(bytes[8]),
    hex,
    urn: `urn:uuid:${canonical}`,
    special,
  };

  if (version === 7) info.timestamp = readV7Timestamp(bytes);
  if (version === 1) info.timestamp = readV1Timestamp(bytes);

  return { ok: true, value: info };
}

/**
 * The variant field, which is variable-length by design — the number of
 * significant bits depends on their values. Getting this wrong is why some
 * validators reject perfectly legal Microsoft-style GUIDs.
 */
function describeVariant(byte: number): string {
  if ((byte & 0x80) === 0x00) return "NCS (reserved, legacy Apollo)";
  if ((byte & 0xc0) === 0x80) return "RFC 4122 / RFC 9562";
  if ((byte & 0xe0) === 0xc0) return "Microsoft GUID (reserved)";
  return "reserved for future definition";
}

/** The 48-bit big-endian millisecond timestamp in a v7's first six bytes. */
function readV7Timestamp(bytes: Uint8Array): Date {
  // Multiplication rather than shifts, for the int32 reason described above.
  const ms =
    bytes[0] * 2 ** 40 +
    bytes[1] * 2 ** 32 +
    bytes[2] * 2 ** 24 +
    bytes[3] * 2 ** 16 +
    bytes[4] * 2 ** 8 +
    bytes[5];
  return new Date(ms);
}

/**
 * A v1 timestamp: 60 bits of 100-nanosecond intervals since 1582-10-15, split
 * across three fields in an order that is not the order they appear in.
 */
function readV1Timestamp(bytes: Uint8Array): Date {
  const timeLow = bytes[0] * 2 ** 24 + bytes[1] * 2 ** 16 + bytes[2] * 2 ** 8 + bytes[3];
  const timeMid = bytes[4] * 2 ** 8 + bytes[5];
  const timeHigh = ((bytes[6] & 0x0f) << 8) + bytes[7];

  const intervals = timeHigh * 2 ** 48 + timeMid * 2 ** 32 + timeLow;
  // 122192928000000000 hundred-nanosecond intervals between the Gregorian epoch
  // (1582-10-15) and the Unix epoch.
  const ms = (intervals - 122192928000000000) / 10000;
  return new Date(ms);
}
