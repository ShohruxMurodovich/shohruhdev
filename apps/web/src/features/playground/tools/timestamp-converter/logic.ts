/**
 * Unix timestamps ↔ human dates.
 *
 * The interesting problem is the seconds-versus-milliseconds ambiguity. `1754784000`
 * and `1754784000000` are both plausible inputs and differ by a factor of 1000 —
 * get it wrong and you show a date in 1970 or in the year 57000. Resolved here by
 * magnitude, with the assumption stated in the output rather than hidden.
 *
 * Pure: no DOM, no React.
 */

export type Unit = "seconds" | "milliseconds" | "microseconds" | "nanoseconds";

export type Interpretation = {
  date: Date;
  unit: Unit;
  /** Whether the unit was inferred rather than chosen. */
  inferred: boolean;
};

export type ParseResult =
  { ok: true; value: Interpretation } | { ok: false; error: string };

/**
 * Infer the unit from magnitude.
 *
 * The thresholds are digit counts, which is what a human uses too. A 10-digit
 * number is seconds (valid until the year 2286); 13 digits is milliseconds; 16 and
 * 19 are microseconds and nanoseconds, which turn up from Postgres and from Go.
 *
 * Ambiguity only exists in principle: a 13-digit value read as SECONDS would be
 * the year 55000, and as milliseconds it is today. Choosing the plausible one is
 * not a guess so much as the only sensible reading.
 */
export function inferUnit(value: number): Unit {
  const digits = Math.abs(Math.trunc(value)).toString().length;
  if (digits <= 11) return "seconds";
  if (digits <= 14) return "milliseconds";
  if (digits <= 17) return "microseconds";
  return "nanoseconds";
}

const perMillisecond: Record<Unit, number> = {
  seconds: 1 / 1000,
  milliseconds: 1,
  microseconds: 1000,
  nanoseconds: 1_000_000,
};

/** Parse a timestamp or a date string. */
export function parseTimestamp(input: string, unit: Unit | "auto"): ParseResult {
  const text = input.trim();
  if (text === "") return { ok: false, error: "Enter a timestamp or a date." };

  // A bare number is a timestamp. Anything else is handed to Date, which
  // understands ISO 8601 and a good deal else.
  if (/^-?\d+(\.\d+)?$/.test(text)) {
    const numeric = Number(text);
    if (!Number.isFinite(numeric)) {
      return { ok: false, error: "That number is too large to be a timestamp." };
    }

    const resolved = unit === "auto" ? inferUnit(numeric) : unit;
    const ms = numeric / perMillisecond[resolved];
    const date = new Date(ms);

    if (Number.isNaN(date.getTime())) {
      return {
        ok: false,
        error: `Read as ${resolved}, that is outside the range JavaScript dates can represent (±8.64e15 ms from 1970).`,
      };
    }

    return { ok: true, value: { date, unit: resolved, inferred: unit === "auto" } };
  }

  const parsed = new Date(text);
  if (Number.isNaN(parsed.getTime())) {
    return {
      ok: false,
      error:
        "Not a number and not a date this browser recognises. ISO 8601 always works: 2026-08-10T12:00:00Z.",
    };
  }

  return { ok: true, value: { date: parsed, unit: "milliseconds", inferred: false } };
}

/** Convert a date to a timestamp in the given unit. */
export function toTimestamp(date: Date, unit: Unit): string {
  const value = date.getTime() * perMillisecond[unit];
  // Sub-millisecond units multiply up, so the result is an integer with trailing
  // zeroes rather than a float — which is what those systems actually emit.
  return Math.round(value).toString();
}

export type Rendered = {
  iso: string;
  utc: string;
  local: string;
  localZone: string;
  relative: string;
  dayOfWeek: string;
  /** ISO week-numbering year and week, which finance and logistics run on. */
  isoWeek: string;
  dayOfYear: number;
  /** True when the timestamp is not on a second boundary. */
  hasSubSecond: boolean;
};

/** Render a date every way this tool offers. */
export function render(date: Date, now: Date = new Date()): Rendered {
  return {
    iso: date.toISOString(),
    utc: formatIn(date, "UTC"),
    local: formatIn(date, undefined),
    localZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
    relative: relativeTime(date, now),
    dayOfWeek: new Intl.DateTimeFormat("en-GB", {
      weekday: "long",
      timeZone: "UTC",
    }).format(date),
    isoWeek: isoWeek(date),
    dayOfYear: dayOfYear(date),
    hasSubSecond: date.getTime() % 1000 !== 0,
  };
}

function formatIn(date: Date, timeZone: string | undefined): string {
  return new Intl.DateTimeFormat("en-GB", {
    dateStyle: "full",
    timeStyle: "medium",
    timeZone,
  }).format(date);
}

/**
 * ISO 8601 week number.
 *
 * Not "the nth 7-day block of the year". ISO weeks start on Monday and week 1 is
 * the one containing the first Thursday, so 1 January can fall in week 52 of the
 * previous year — which is exactly the off-by-one that breaks reports every
 * January.
 */
export function isoWeek(date: Date): string {
  const target = new Date(
    Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate()),
  );
  // Shift to the Thursday of this week; its year is the ISO week-numbering year.
  const day = (target.getUTCDay() + 6) % 7;
  target.setUTCDate(target.getUTCDate() - day + 3);

  const firstThursday = new Date(Date.UTC(target.getUTCFullYear(), 0, 4));
  const firstDay = (firstThursday.getUTCDay() + 6) % 7;
  firstThursday.setUTCDate(firstThursday.getUTCDate() - firstDay + 3);

  const week =
    1 + Math.round((target.getTime() - firstThursday.getTime()) / (7 * 86400000));

  return `${target.getUTCFullYear()}-W${String(week).padStart(2, "0")}`;
}

/** Day of the year, 1–366. */
export function dayOfYear(date: Date): number {
  const start = Date.UTC(date.getUTCFullYear(), 0, 1);
  const current = Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate());
  return Math.floor((current - start) / 86400000) + 1;
}

/** "in 3 hours" / "2 days ago". */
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

  return new Intl.RelativeTimeFormat("en-GB", { numeric: "auto" }).format(
    deltaSeconds < 0 ? -value : value,
    unit,
  );
}

/** Notable timestamps, for the examples row. */
export const timestampExamples: { label: string; value: string }[] = [
  { label: "Unix epoch", value: "0" },
  { label: "Y2K", value: "946684800" },
  { label: "2038 problem", value: "2147483647" },
  { label: "Milliseconds", value: "1754784000000" },
];
