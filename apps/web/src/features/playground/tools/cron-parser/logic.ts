/**
 * Five-field cron: parse, describe, and compute the next runs.
 *
 * Fields, in order: minute hour day-of-month month day-of-week.
 *
 * ── THE RULE EVERYONE GETS WRONG ──
 *
 * When BOTH day-of-month and day-of-week are restricted (neither is `*`), Vixie
 * cron matches a day if EITHER field matches — a union, not an intersection. So
 * `0 0 1 * 1` runs on the 1st of every month AND on every Monday, not on Mondays
 * that fall on the 1st.
 *
 * It reads like a bug and it is in the crontab(5) man page. A parser that ANDs
 * them will disagree with the machine actually running the job, which is the worst
 * kind of wrong for a tool whose whole purpose is to tell you when something runs.
 *
 * Pure: no DOM, no React, no timers.
 */

export type CronField = {
  name: string;
  /** Every matching value, ascending. */
  values: number[];
  /** True when the field was `*` — needed for the day-of-month/day-of-week rule. */
  wildcard: boolean;
};

export type ParsedCron = {
  minute: CronField;
  hour: CronField;
  dayOfMonth: CronField;
  month: CronField;
  dayOfWeek: CronField;
  /** The normalised five-field expression, with any shorthand expanded. */
  normalised: string;
  /** Set when the input was an @-shorthand. */
  shorthand?: string;
};

export type ParseResult =
  { ok: true; value: ParsedCron } | { ok: false; error: string; fieldIndex?: number };

type FieldSpec = {
  name: string;
  min: number;
  max: number;
  names?: Record<string, number>;
};

const monthNames: Record<string, number> = {
  jan: 1,
  feb: 2,
  mar: 3,
  apr: 4,
  may: 5,
  jun: 6,
  jul: 7,
  aug: 8,
  sep: 9,
  oct: 10,
  nov: 11,
  dec: 12,
};

const dayNames: Record<string, number> = {
  sun: 0,
  mon: 1,
  tue: 2,
  wed: 3,
  thu: 4,
  fri: 5,
  sat: 6,
};

const specs: FieldSpec[] = [
  { name: "minute", min: 0, max: 59 },
  { name: "hour", min: 0, max: 23 },
  { name: "day of month", min: 1, max: 31 },
  { name: "month", min: 1, max: 12, names: monthNames },
  { name: "day of week", min: 0, max: 7, names: dayNames },
];

/** The @-shorthands, as defined by crontab(5). */
const shorthands: Record<string, string> = {
  "@yearly": "0 0 1 1 *",
  "@annually": "0 0 1 1 *",
  "@monthly": "0 0 1 * *",
  "@weekly": "0 0 * * 0",
  "@daily": "0 0 * * *",
  "@midnight": "0 0 * * *",
  "@hourly": "0 * * * *",
};

/** Parse an expression. */
export function parseCron(input: string): ParseResult {
  const trimmed = input.trim().toLowerCase();
  if (trimmed === "") return { ok: false, error: "Enter a cron expression." };

  if (trimmed === "@reboot") {
    return {
      ok: false,
      error:
        "@reboot runs once when the daemon starts. It has no schedule, so there are no next runs to compute.",
    };
  }

  const shorthand = shorthands[trimmed];
  const expression = shorthand ?? trimmed;

  const parts = expression.split(/\s+/);
  if (parts.length !== 5) {
    return {
      ok: false,
      error:
        parts.length === 6
          ? "This has six fields. Six-field cron (with seconds) is a Quartz/Spring extension; this parser reads the five-field Unix form."
          : `A cron expression has five fields — minute hour day-of-month month day-of-week — but this has ${parts.length}.`,
    };
  }

  const fields: CronField[] = [];
  for (let i = 0; i < 5; i++) {
    const parsed = parseField(parts[i], specs[i]);
    if (!parsed.ok) return { ok: false, error: parsed.error, fieldIndex: i };
    fields.push(parsed.value);
  }

  return {
    ok: true,
    value: {
      minute: fields[0],
      hour: fields[1],
      dayOfMonth: fields[2],
      month: fields[3],
      dayOfWeek: fields[4],
      normalised: parts.join(" "),
      shorthand: shorthand ? trimmed : undefined,
    },
  };
}

type FieldResult = { ok: true; value: CronField } | { ok: false; error: string };

// Parse one field. Accepts `*`, `a`, `a-b`, `*/n`, `a-b/n`, and comma-separated
// lists of any of those.
//
// A line comment rather than a docblock, because the step syntax contains `*/`,
// which closes a block comment — the parser reads it as the end of the comment and
// everything after it as code.
function parseField(raw: string, spec: FieldSpec): FieldResult {
  const values = new Set<number>();
  let wildcard = false;

  for (const part of raw.split(",")) {
    if (part === "") {
      return { ok: false, error: `Empty entry in the ${spec.name} field.` };
    }

    const [range, stepText] = part.split("/");
    if (part.split("/").length > 2) {
      return { ok: false, error: `Too many slashes in the ${spec.name} field.` };
    }

    let step = 1;
    if (stepText !== undefined) {
      step = Number(stepText);
      if (!Number.isInteger(step) || step < 1) {
        return {
          ok: false,
          error: `The step in the ${spec.name} field must be a positive whole number, not ${JSON.stringify(stepText)}.`,
        };
      }
    }

    let from: number;
    let to: number;

    if (range === "*") {
      wildcard = stepText === undefined;
      from = spec.min;
      to = spec.max;
    } else if (range.includes("-")) {
      const [a, b] = range.split("-");
      const start = toNumber(a, spec);
      const end = toNumber(b, spec);
      if (start === undefined || end === undefined) {
        return { ok: false, error: badValue(range, spec) };
      }
      if (start > end) {
        // Wrapping ranges like `fri-mon` are a Quartz extension, not Vixie cron.
        // Rejecting is honest; silently wrapping would produce a schedule the
        // real crontab does not run.
        return {
          ok: false,
          error: `The range ${range} in the ${spec.name} field runs backwards. Wrapping ranges are not supported by Unix cron — write them as two entries, e.g. "fri-sat,mon".`,
        };
      }
      from = start;
      to = end;
    } else {
      const single = toNumber(range, spec);
      if (single === undefined) return { ok: false, error: badValue(range, spec) };
      from = single;
      // A bare value with a step means "from here to the end of the field",
      // which is what `5/15` in a minute field does.
      to = stepText === undefined ? single : spec.max;
    }

    for (let value = from; value <= to; value += step) values.add(normalise(value, spec));
  }

  return {
    ok: true,
    value: { name: spec.name, values: [...values].sort((a, b) => a - b), wildcard },
  };
}

function toNumber(text: string, spec: FieldSpec): number | undefined {
  const named = spec.names?.[text];
  if (named !== undefined) return named;

  if (!/^\d+$/.test(text)) return undefined;
  const value = Number(text);
  return value >= spec.min && value <= spec.max ? value : undefined;
}

/** Day 7 is Sunday as well as day 0, which crontab(5) allows. */
function normalise(value: number, spec: FieldSpec): number {
  return spec.name === "day of week" && value === 7 ? 0 : value;
}

function badValue(text: string, spec: FieldSpec): string {
  const allowed = spec.names
    ? `${spec.min}–${spec.max} or ${Object.keys(spec.names).slice(0, 3).join("/")}…`
    : `${spec.min}–${spec.max}`;
  return `${JSON.stringify(text)} is not valid in the ${spec.name} field (expected ${allowed}).`;
}

// ---------------------------------------------------------------------------
// next runs
// ---------------------------------------------------------------------------

/**
 * The next `count` times the schedule fires, at or after `from`.
 *
 * Computed in UTC. Cron itself runs in the machine's local zone, and the UI says
 * so — but the arithmetic here is deliberately zone-free, because doing it in a
 * local zone means deciding what a schedule means during a DST transition, and
 * every answer to that is wrong for somebody.
 *
 * Iterates minute by minute with a hard bound. A schedule like `0 0 30 2 *` — the
 * 30th of February — never matches, and without the bound this would loop forever.
 */
export function nextRuns(cron: ParsedCron, from: Date, count: number): Date[] {
  const out: Date[] = [];

  const cursor = new Date(from.getTime());
  cursor.setUTCSeconds(0, 0);
  cursor.setUTCMinutes(cursor.getUTCMinutes() + 1);

  // Four years of minutes. Enough to find any schedule that can occur — the
  // longest real gap is 29 February, at most four years away — and small enough
  // to stay instant.
  const limit = 4 * 366 * 24 * 60;

  for (let i = 0; i < limit && out.length < count; i++) {
    if (matches(cron, cursor)) out.push(new Date(cursor.getTime()));
    cursor.setUTCMinutes(cursor.getUTCMinutes() + 1);
  }

  return out;
}

/** Whether the schedule fires at this minute. */
export function matches(cron: ParsedCron, date: Date): boolean {
  if (!cron.minute.values.includes(date.getUTCMinutes())) return false;
  if (!cron.hour.values.includes(date.getUTCHours())) return false;
  if (!cron.month.values.includes(date.getUTCMonth() + 1)) return false;

  const domMatch = cron.dayOfMonth.values.includes(date.getUTCDate());
  const dowMatch = cron.dayOfWeek.values.includes(date.getUTCDay());

  // The union rule. When both fields are restricted, either matching is enough.
  // When one is `*`, only the other one decides.
  if (cron.dayOfMonth.wildcard && cron.dayOfWeek.wildcard) return true;
  if (cron.dayOfMonth.wildcard) return dowMatch;
  if (cron.dayOfWeek.wildcard) return domMatch;
  return domMatch || dowMatch;
}

/** True when both day fields are restricted — the case worth warning about. */
export function hasDayUnion(cron: ParsedCron): boolean {
  return !cron.dayOfMonth.wildcard && !cron.dayOfWeek.wildcard;
}

// ---------------------------------------------------------------------------
// description
// ---------------------------------------------------------------------------

const weekdayLabels = [
  "Sunday",
  "Monday",
  "Tuesday",
  "Wednesday",
  "Thursday",
  "Friday",
  "Saturday",
];
const monthLabels = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

/** Describe the schedule in English. */
export function describeCron(cron: ParsedCron): string {
  const time = describeTime(cron);
  const day = describeDays(cron);
  const month = cron.month.wildcard
    ? ""
    : ` in ${list(cron.month.values.map((m) => monthLabels[m - 1]))}`;

  return capitalise(`${time}${day}${month}`.replace(/\s+/g, " ").trim()) + ".";
}

function describeTime(cron: ParsedCron): string {
  const { minute, hour } = cron;

  if (minute.wildcard && hour.wildcard) return "every minute";
  if (minute.wildcard) return `every minute of ${hourPhrase(hour.values)}`;

  const stepMinutes = detectStep(minute.values, 0, 59);
  if (stepMinutes && hour.wildcard) return `every ${stepMinutes} minutes`;
  if (stepMinutes)
    return `every ${stepMinutes} minutes during ${hourPhrase(hour.values)}`;

  if (hour.wildcard) {
    return minute.values.length === 1
      ? `at ${ordinalMinute(minute.values[0])} past every hour`
      : `at ${list(minute.values.map(ordinalMinute))} past every hour`;
  }

  const times = hour.values.flatMap((h) => minute.values.map((m) => clock(h, m)));
  // Beyond a handful, the list stops being readable and the shape is the point.
  if (times.length > 6) {
    return `at ${minute.values.length} minutes past each of ${hour.values.length} hours`;
  }
  return `at ${list(times)}`;
}

function describeDays(cron: ParsedCron): string {
  const domRestricted = !cron.dayOfMonth.wildcard;
  const dowRestricted = !cron.dayOfWeek.wildcard;

  if (!domRestricted && !dowRestricted) return "";

  const dom = () => {
    const step = detectStep(cron.dayOfMonth.values, 1, 31);
    return step
      ? `every ${step} days`
      : `on the ${list(cron.dayOfMonth.values.map(ordinal))}`;
  };
  const dow = () => `on ${list(cron.dayOfWeek.values.map((d) => weekdayLabels[d]))}`;

  if (domRestricted && dowRestricted) {
    // Spelled out, because this is the case that surprises people.
    return `, ${dom()} AND ALSO ${dow()} (cron treats both day fields as OR)`;
  }
  return `, ${domRestricted ? dom() : dow()}`;
}

/** Detect an evenly spaced field, so `*\/15` describes as "every 15 minutes". */
function detectStep(values: number[], min: number, max: number): number | undefined {
  if (values.length < 3 || values[0] !== min) return undefined;

  const step = values[1] - values[0];
  if (step < 2) return undefined;

  for (let i = 1; i < values.length; i++) {
    if (values[i] - values[i - 1] !== step) return undefined;
  }
  // The run has to reach the end of the field, or it is a list that merely looks
  // like a step — `0,15,30` in a minute field is not "every 15 minutes".
  return values[values.length - 1] + step > max ? step : undefined;
}

function hourPhrase(hours: number[]): string {
  const step = detectStep(hours, 0, 23);
  if (step) return `every ${step} hours`;
  return list(hours.map((h) => `${pad(h)}:00`));
}

function clock(hour: number, minute: number): string {
  return `${pad(hour)}:${pad(minute)}`;
}

function pad(value: number): string {
  return String(value).padStart(2, "0");
}

function ordinalMinute(minute: number): string {
  return minute === 0 ? "the hour" : `${ordinal(minute)} minute`;
}

function ordinal(n: number): string {
  const suffix =
    n % 100 >= 11 && n % 100 <= 13 ? "th" : (["th", "st", "nd", "rd"][n % 10] ?? "th");
  return `${n}${suffix}`;
}

function list(items: (string | number)[]): string {
  const parts = items.map(String);
  if (parts.length === 0) return "";
  if (parts.length === 1) return parts[0];
  if (parts.length === 2) return `${parts[0]} and ${parts[1]}`;
  return `${parts.slice(0, -1).join(", ")} and ${parts[parts.length - 1]}`;
}

function capitalise(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** The shorthands, for the UI's example list. */
export const cronExamples: { expression: string; label: string }[] = [
  { expression: "*/15 * * * *", label: "Every 15 minutes" },
  { expression: "0 * * * *", label: "Hourly, on the hour" },
  { expression: "0 3 * * *", label: "Daily at 03:00" },
  { expression: "30 2 * * 1-5", label: "Weekdays at 02:30" },
  { expression: "0 0 1 * *", label: "Monthly, on the 1st" },
  { expression: "0 0 1 * 1", label: "The OR trap: 1st AND Mondays" },
  { expression: "@weekly", label: "Shorthand" },
];
