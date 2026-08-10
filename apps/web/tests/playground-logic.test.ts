import { describe, expect, it } from "vitest";

import {
  formatJson,
  minifyJson,
  offsetToLineColumn,
  sortDeep,
  measure,
} from "@/features/playground/tools/json-formatter/logic";
import {
  decodeJwt,
  numericDate,
  base64UrlToString,
} from "@/features/playground/tools/jwt-decoder/logic";
import {
  decodeBase64,
  encodeBase64,
  base64ToBytes,
  sniffContent,
} from "@/features/playground/tools/base64/logic";
import {
  formatUuid,
  generate,
  inspect,
  uuidV7,
} from "@/features/playground/tools/uuid/logic";
import {
  describeCron,
  hasDayUnion,
  matches,
  nextRuns,
  parseCron,
} from "@/features/playground/tools/cron-parser/logic";
import {
  formatSql,
  minifySql,
  tokenize,
} from "@/features/playground/tools/sql-formatter/logic";
import {
  buildRegex,
  looksCatastrophic,
  runRegex,
} from "@/features/playground/tools/regex-tester/logic";
import {
  buildAlphabet,
  generatePassphrase,
  generatePassword,
  judgeStrength,
  randomIndex,
  wordlistSize,
} from "@/features/playground/tools/password-generator/logic";
import {
  dayOfYear,
  inferUnit,
  isoWeek,
  parseTimestamp,
  toTimestamp,
} from "@/features/playground/tools/timestamp-converter/logic";
import {
  byteLength,
  encodeQr,
  renderSvg,
} from "@/features/playground/tools/qr-generator/logic";
import { digestsMatch, toHex } from "@/features/playground/tools/hash-generator/logic";

/**
 * The playground's pure logic.
 *
 * Every tool is split into a `logic.ts` with no DOM and no React, and a `ui.tsx`
 * that is a shell over it. This file is why: the interesting behaviour — the
 * parsers, the arithmetic, the edge cases — is testable directly, without a
 * renderer, and the UI is left with nothing to get wrong but layout.
 */

// ---------------------------------------------------------------------------
// JSON
// ---------------------------------------------------------------------------

describe("json formatter", () => {
  it("formats and minifies", () => {
    const formatted = formatJson('{"b":1,"a":[2,3]}', { indent: 2, sortKeys: false });
    expect(formatted.ok && formatted.value).toBe(
      '{\n  "b": 1,\n  "a": [\n    2,\n    3\n  ]\n}',
    );

    const minified = minifyJson('{ "a" : 1 }');
    expect(minified.ok && minified.value).toBe('{"a":1}');
  });

  it("sorts keys recursively but never reorders arrays", () => {
    // Array order is DATA. Sorting it would change the document's meaning rather
    // than its formatting.
    expect(sortDeep({ b: 1, a: { d: 2, c: 3 } })).toEqual({ a: { c: 3, d: 2 }, b: 1 });
    expect(sortDeep([3, 1, 2])).toEqual([3, 1, 2]);
  });

  it("does not turn null into an empty object", () => {
    // `typeof null === "object"`, so a null check that comes after the object
    // check silently replaces every null in the document.
    expect(sortDeep({ a: null })).toEqual({ a: null });
  });

  it("reports a parse error with a line, a column and a caret", () => {
    const result = formatJson('{\n  "a": 1,\n  "b": ,\n}', {
      indent: 2,
      sortKeys: false,
    });
    expect(result.ok).toBe(false);
    if (result.ok) return;

    expect(result.error.line).toBeGreaterThan(1);
    expect(result.error.excerpt).toContain('"b"');
    expect(result.error.pointer.endsWith("^")).toBe(true);
    // The engine's own position suffix is stripped — it is shown separately.
    expect(result.error.message).not.toMatch(/position \d+/);
  });

  it("converts an offset to a 1-based line and column", () => {
    const source = "abc\ndefgh\nij";
    expect(offsetToLineColumn(source, 0)).toEqual({ line: 1, column: 1 });
    expect(offsetToLineColumn(source, 4)).toEqual({ line: 2, column: 1 });
    expect(offsetToLineColumn(source, 6)).toEqual({ line: 2, column: 3 });
    // Past the end clamps rather than producing a negative column.
    expect(offsetToLineColumn(source, 999).line).toBe(3);
  });

  it("measures a deeply nested document without blowing the stack", () => {
    // The realistic input for this tool is the payload that broke something else,
    // and recursion would fail on exactly that.
    let deep: unknown = 1;
    for (let i = 0; i < 50_000; i++) deep = [deep];

    const { depth, nodes } = measure(deep);
    expect(depth).toBe(50_001);
    expect(nodes).toBe(50_001);
  });
});

// ---------------------------------------------------------------------------
// JWT
// ---------------------------------------------------------------------------

describe("jwt decoder", () => {
  // exp = 1817078400 = 2027-08-01T00:00:00Z
  const token =
    "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9." +
    "eyJzdWIiOiIxMjMiLCJleHAiOjE4MTcwNzg0MDAsIm5hbWUiOiJTaG9ocnV4In0." +
    "signature";

  it("decodes the header and payload", () => {
    const result = decodeJwt(token, new Date("2026-08-10T00:00:00Z"));
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    expect(result.value.header).toEqual({ alg: "HS256", typ: "JWT" });
    expect(result.value.payload.sub).toBe("123");
    expect(result.value.signature).toBe("signature");
  });

  it("strips a Bearer prefix", () => {
    expect(decodeJwt(`Bearer ${token}`).ok).toBe(true);
  });

  it("reports expiry against the supplied clock", () => {
    const before = decodeJwt(token, new Date("2026-08-10T00:00:00Z"));
    const after = decodeJwt(token, new Date("2028-01-01T00:00:00Z"));

    expect(before.ok && before.value.expiry?.expired).toBe(false);
    expect(after.ok && after.value.expiry?.expired).toBe(true);
  });

  it("warns loudly about alg=none", () => {
    // The classic JWT vulnerability: a verifier that honours it accepts anything.
    const none = "eyJhbGciOiJub25lIn0.eyJzdWIiOiIxIn0.";
    const result = decodeJwt(none);
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(result.value.warnings.join(" ")).toContain("unsigned");
  });

  it("decodes non-ASCII claims correctly", () => {
    // atob alone yields one byte per character, so a Cyrillic name comes back as
    // mojibake. The TextDecoder pass is what fixes it.
    // Encoded through TextEncoder, not btoa — btoa throws on anything above
    // U+00FF, which is precisely the case under test. Building the fixture with
    // the broken approach would fail before reaching the decoder.
    const bytes = new TextEncoder().encode(JSON.stringify({ name: "Шохрух 👋" }));
    const payload = btoa(String.fromCharCode(...bytes))
      .replace(/\+/g, "-")
      .replace(/\//g, "_")
      .replace(/=+$/, "");
    const result = decodeJwt(`eyJhbGciOiJIUzI1NiJ9.${payload}.sig`);
    expect(result.ok && result.value.payload.name).toBe("Шохрух 👋");
  });

  it("explains a token with the wrong number of parts", () => {
    const result = decodeJwt("just.two");
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toContain("three");
  });

  it("reads a NumericDate as seconds, and tolerates milliseconds", () => {
    // RFC 7519 says seconds. A token minted with Date.now() carries milliseconds
    // and would otherwise render as the year 55000 — a real bug worth showing as
    // a sane date rather than nonsense.
    expect(numericDate(1754784000)?.toISOString()).toBe("2025-08-10T00:00:00.000Z");
    expect(numericDate(1754784000000)?.toISOString()).toBe("2025-08-10T00:00:00.000Z");
    expect(numericDate("not a number")).toBeUndefined();
  });

  it("decodes base64url without padding", () => {
    expect(base64UrlToString("eyJhIjoxfQ")).toBe('{"a":1}');
  });
});

// ---------------------------------------------------------------------------
// Base64
// ---------------------------------------------------------------------------

describe("base64", () => {
  it("round-trips Unicode", () => {
    // btoa throws on anything above U+00FF, which is why the widely-copied
    // workaround uses two functions deprecated since ES3.
    const text = "café — привет 👋 日本語";
    const encoded = encodeBase64(text, "standard");
    const decoded = decodeBase64(encoded);
    expect(decoded.ok && decoded.value).toBe(text);
  });

  it("produces url-safe output without padding", () => {
    const encoded = encodeBase64("??>>??>>", "url");
    expect(encoded).not.toMatch(/[+/=]/);

    // And decodes either variant regardless of which was requested.
    const back = decodeBase64(encoded);
    expect(back.ok && back.value).toBe("??>>??>>");
  });

  it("rejects characters that are not Base64, naming the offender", () => {
    const result = decodeBase64("abc$def");
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toContain('"$"');
  });

  it("reports binary rather than returning replacement characters", () => {
    // A decoded PNG is not text. Silently returning "������" sends people hunting
    // for a bug in their own encoder.
    const png = "iVBORw0KGgo=";
    const result = decodeBase64(png);
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toContain("not valid UTF-8");
  });

  it("identifies well-known file signatures", () => {
    const png = base64ToBytes("iVBORw0KGgo=");
    expect(png.ok && sniffContent(png.value)).toBe("PNG image");
  });

  it("encodes a large input without blowing the call stack", () => {
    // String.fromCharCode(...bytes) spreads every byte as an argument and fails
    // somewhere around 100 KB — exactly the size of file someone drops in.
    const big = "a".repeat(500_000);
    expect(() => encodeBase64(big, "standard")).not.toThrow();
    expect(encodeBase64(big, "standard").length).toBeGreaterThan(600_000);
  });
});

// ---------------------------------------------------------------------------
// UUID
// ---------------------------------------------------------------------------

describe("uuid", () => {
  it("generates the requested count and version", () => {
    const values = generate("v7", 10);
    expect(values).toHaveLength(10);
    expect(new Set(values).size).toBe(10);
    for (const value of values) {
      expect(
        inspect(value).ok &&
          (inspect(value) as { value: { version: number } }).value.version,
      ).toBe(7);
    }
  });

  it("sets the version and variant bits", () => {
    for (const value of [...generate("v4", 20), ...generate("v7", 20)]) {
      // Byte 8's top two bits must be 10 — the RFC 9562 variant. Hand-rolled
      // generators that skip this produce strings that look like UUIDs and fail
      // a strict parser.
      const variantNibble = Number.parseInt(value[19], 16);
      expect(variantNibble & 0b1100).toBe(0b1000);
    }
  });

  it("makes v7 values sort in creation order", () => {
    // This is the entire reason to prefer v7 for a database key.
    const early = uuidV7(1_000_000_000_000);
    const late = uuidV7(2_000_000_000_000);
    expect(early < late).toBe(true);
  });

  it("round-trips the v7 timestamp", () => {
    const when = 1_754_784_000_123;
    const info = inspect(uuidV7(when));
    expect(info.ok).toBe(true);
    if (!info.ok) return;
    expect(info.value.timestamp?.getTime()).toBe(when);
  });

  it("accepts braces, urn: prefixes and missing hyphens", () => {
    const canonical = "019fec54-b48f-74c6-a139-3e4adbf60f49";
    for (const form of [
      canonical,
      canonical.toUpperCase(),
      `{${canonical}}`,
      `urn:uuid:${canonical}`,
      canonical.replace(/-/g, ""),
    ]) {
      const info = inspect(form);
      expect(info.ok, form).toBe(true);
      if (info.ok) expect(info.value.canonical).toBe(canonical);
    }
  });

  it("names the nil and max UUIDs", () => {
    expect(
      inspect("0".repeat(32)).ok &&
        (inspect("0".repeat(32)) as { value: { special?: string } }).value.special,
    ).toContain("nil");
    expect(
      inspect("f".repeat(32)).ok &&
        (inspect("f".repeat(32)) as { value: { special?: string } }).value.special,
    ).toContain("max");
  });

  it("explains a bad length rather than just failing", () => {
    const result = inspect("abc");
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toContain("32 hex digits");
  });

  it("formats 16 bytes canonically", () => {
    expect(formatUuid(new Uint8Array(16))).toBe("00000000-0000-0000-0000-000000000000");
  });
});

// ---------------------------------------------------------------------------
// cron
// ---------------------------------------------------------------------------

describe("cron parser", () => {
  it("parses the field syntax", () => {
    const result = parseCron("*/15 0-4 1,15 JAN-MAR MON");
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    expect(result.value.minute.values).toEqual([0, 15, 30, 45]);
    expect(result.value.hour.values).toEqual([0, 1, 2, 3, 4]);
    expect(result.value.dayOfMonth.values).toEqual([1, 15]);
    expect(result.value.month.values).toEqual([1, 2, 3]);
    expect(result.value.dayOfWeek.values).toEqual([1]);
  });

  it("expands the @-shorthands", () => {
    const result = parseCron("@daily");
    expect(result.ok && result.value.normalised).toBe("0 0 * * *");
  });

  it("treats day 7 as Sunday", () => {
    const seven = parseCron("0 0 * * 7");
    expect(seven.ok && seven.value.dayOfWeek.values).toEqual([0]);
  });

  /**
   * THE RULE EVERYONE GETS WRONG.
   *
   * When both day fields are restricted, Vixie cron matches a day if EITHER
   * matches — a union, not an intersection. A parser that ANDs them disagrees with
   * the machine actually running the job.
   */
  it("ORs day-of-month with day-of-week when both are restricted", () => {
    const result = parseCron("0 0 1 * 1");
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    expect(hasDayUnion(result.value)).toBe(true);

    // 1 June 2026 is a Monday — matches both.
    expect(matches(result.value, new Date("2026-06-01T00:00:00Z"))).toBe(true);
    // 1 July 2026 is a Wednesday — matches only day-of-month.
    expect(matches(result.value, new Date("2026-07-01T00:00:00Z"))).toBe(true);
    // 6 July 2026 is a Monday — matches only day-of-week.
    expect(matches(result.value, new Date("2026-07-06T00:00:00Z"))).toBe(true);
    // 7 July 2026 is a Tuesday — matches neither.
    expect(matches(result.value, new Date("2026-07-07T00:00:00Z"))).toBe(false);
  });

  it("ANDs nothing when one day field is a wildcard", () => {
    const result = parseCron("0 0 1 * *");
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(hasDayUnion(result.value)).toBe(false);
    expect(matches(result.value, new Date("2026-07-06T00:00:00Z"))).toBe(false);
  });

  it("computes the next runs", () => {
    const result = parseCron("0 3 * * *");
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    const runs = nextRuns(result.value, new Date("2026-08-10T12:00:00Z"), 3);
    expect(runs.map((r) => r.toISOString())).toEqual([
      "2026-08-11T03:00:00.000Z",
      "2026-08-12T03:00:00.000Z",
      "2026-08-13T03:00:00.000Z",
    ]);
  });

  it("terminates on a schedule that can never fire", () => {
    // 30 February. Without the iteration bound this loops forever.
    const result = parseCron("0 0 30 2 *");
    expect(result.ok).toBe(true);
    if (!result.ok) return;
    expect(nextRuns(result.value, new Date("2026-01-01T00:00:00Z"), 3)).toEqual([]);
  });

  it("describes schedules in English", () => {
    const cases: [string, RegExp][] = [
      ["*/15 * * * *", /every 15 minutes/i],
      ["0 3 * * *", /03:00/],
      ["0 0 1 * 1", /OR/],
    ];
    for (const [expression, pattern] of cases) {
      const result = parseCron(expression);
      expect(result.ok, expression).toBe(true);
      if (result.ok) expect(describeCron(result.value), expression).toMatch(pattern);
    }
  });

  it("rejects malformed input with a message naming the field", () => {
    const wrongCount = parseCron("* * *");
    expect(wrongCount.ok).toBe(false);
    if (!wrongCount.ok) expect(wrongCount.error).toContain("five fields");

    const badValue = parseCron("99 * * * *");
    expect(badValue.ok).toBe(false);
    if (!badValue.ok) expect(badValue.error).toContain("minute");

    // Six fields is Quartz, not Unix cron — worth saying so rather than "invalid".
    const quartz = parseCron("0 0 3 * * *");
    expect(quartz.ok).toBe(false);
    if (!quartz.ok) expect(quartz.error).toContain("Quartz");
  });

  it("rejects a backwards range instead of silently wrapping", () => {
    const result = parseCron("0 0 * * fri-mon");
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error).toContain("backwards");
  });
});

// ---------------------------------------------------------------------------
// SQL
// ---------------------------------------------------------------------------

describe("sql formatter", () => {
  it("breaks on clauses and indents subqueries", () => {
    const out = formatSql("select a, b from t where a = 1 order by b", {
      indent: 2,
      uppercaseKeywords: true,
    });
    expect(out).toContain("SELECT");
    expect(out.split("\n").length).toBeGreaterThan(3);
  });

  /**
   * The tokeniser is the whole point. A regex-based formatter rewrites the inside
   * of strings, and these are the cases that expose it.
   */
  it("never reformats the inside of a string literal", () => {
    const sql = "select '-- not a comment, and  spaced' as x from t";
    const out = formatSql(sql, { indent: 2, uppercaseKeywords: true });
    expect(out).toContain("'-- not a comment, and  spaced'");
    // The keyword inside the string must not be uppercased either.
    expect(out).not.toContain("'-- NOT");
  });

  it("handles doubled quotes inside a string", () => {
    const tokens = tokenize("select 'it''s fine' from t");
    const string = tokens.find((t) => t.kind === "string");
    expect(string?.text).toBe("'it''s fine'");
  });

  it("keeps dollar-quoted function bodies intact", () => {
    const sql = "create function f() returns int as $$ select 1; $$ language sql";
    const tokens = tokenize(sql);
    expect(tokens.some((t) => t.kind === "string" && t.text.includes("select 1;"))).toBe(
      true,
    );
  });

  it("handles nested block comments, which Postgres allows", () => {
    const tokens = tokenize("/* a /* b */ c */ select 1");
    const comment = tokens.find((t) => t.kind === "comment");
    expect(comment?.text).toBe("/* a /* b */ c */");
  });

  it("does not split a number on its exponent sign", () => {
    expect(tokenize("select 1e-5").filter((t) => t.kind === "number")[0].text).toBe(
      "1e-5",
    );
    // But `1-2` is two numbers and an operator, not one token.
    expect(tokenize("select 1-2").filter((t) => t.kind === "number")).toHaveLength(2);
  });

  it("minifies to one line and drops comments", () => {
    const out = minifySql("select a, -- keep it short\n b from t");
    expect(out).toBe("select a, b from t");
  });
});

// ---------------------------------------------------------------------------
// regex
// ---------------------------------------------------------------------------

describe("regex tester", () => {
  it("returns matches with positions and groups", () => {
    const result = runRegex({
      pattern: "(?<year>\\d{4})-(?<month>\\d{2})",
      flags: "g",
      input: "2026-08 and 2027-01",
      limit: 100,
    });
    expect(result.status).toBe("ok");
    if (result.status !== "ok") return;

    expect(result.matches).toHaveLength(2);
    expect(result.matches[0].value).toBe("2026-08");
    expect(result.matches[0].start).toBe(0);
    expect(
      result.matches[0].groups.some((g) => g.label === "year" && g.value === "2026"),
    ).toBe(true);
  });

  it("terminates on a zero-length match instead of looping forever", () => {
    // `/a*/g` matches empty at every position and does not advance lastIndex.
    const result = runRegex({ pattern: "a*", flags: "g", input: "bbb", limit: 100 });
    expect(result.status).toBe("ok");
    if (result.status !== "ok") return;
    expect(result.matches.length).toBeLessThan(10);
  });

  it("stops at the limit and says so", () => {
    const result = runRegex({
      pattern: ".",
      flags: "g",
      input: "x".repeat(50),
      limit: 10,
    });
    expect(result.status === "ok" && result.truncated).toBe(true);
    expect(result.status === "ok" && result.matches).toHaveLength(10);
  });

  it("reports an invalid pattern rather than throwing", () => {
    const result = runRegex({ pattern: "(unclosed", flags: "", input: "x", limit: 10 });
    expect(result.status).toBe("invalid");
  });

  it("rejects unsupported flags", () => {
    expect(() => buildRegex("a", "z")).toThrow(/Unsupported flag/);
    expect(() => buildRegex("a", "uv")).toThrow(/cannot be combined/);
  });

  it("adds the d flag so group positions are available", () => {
    expect(buildRegex("a", "g").flags).toContain("d");
  });

  it("recognises the shape of a catastrophic pattern", () => {
    // A heuristic that WARNS. Deciding whether a regex is exponential is
    // undecidable in general — the Worker's watchdog is the actual protection.
    expect(looksCatastrophic("(a+)+$")).toBe(true);
    expect(looksCatastrophic("(x*)*y")).toBe(true);
    expect(looksCatastrophic("\\d{4}-\\d{2}")).toBe(false);
  });
});

// ---------------------------------------------------------------------------
// passwords
// ---------------------------------------------------------------------------

describe("password generator", () => {
  const options = {
    length: 20,
    sets: ["lower", "upper", "digits", "symbols"] as const,
    excludeAmbiguous: false,
  };

  it("generates the requested length from the requested alphabet", () => {
    const result = generatePassword({ ...options, sets: [...options.sets] });
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    expect(result.value.value).toHaveLength(20);
    expect(result.value.entropyBits).toBeCloseTo(
      20 * Math.log2(result.value.alphabetSize),
      5,
    );
  });

  it("refuses to generate from an empty alphabet", () => {
    const result = generatePassword({ ...options, sets: [] });
    expect(result.ok).toBe(false);
  });

  it("deduplicates the alphabet, so the entropy figure is not a lie", () => {
    const alphabet = buildAlphabet({ ...options, sets: ["lower", "lower"] as never });
    expect(new Set(alphabet).size).toBe(alphabet.length);
  });

  it("shrinks the alphabet when look-alikes are excluded", () => {
    const full = buildAlphabet({ ...options, sets: [...options.sets] });
    const trimmed = buildAlphabet({
      ...options,
      sets: [...options.sets],
      excludeAmbiguous: true,
    });
    expect(trimmed.length).toBeLessThan(full.length);
    expect(trimmed).not.toContain("l");
    expect(trimmed).not.toContain("O");
  });

  /**
   * randomIndex uses rejection sampling rather than `% bound`, which biases the
   * first few values of the alphabet. The bias is small — this test would not
   * reliably catch it — so what is asserted is the reachable RANGE, plus that the
   * distribution is not obviously skewed.
   */
  it("produces every index in range and none outside it", () => {
    const counts = new Array(7).fill(0);
    for (let i = 0; i < 7000; i++) counts[randomIndex(7)]++;

    expect(counts.every((n) => n > 0)).toBe(true);
    // A uniform draw of 7000 over 7 buckets averages 1000; ±25% is a very loose
    // bound that a badly broken generator would still fail.
    expect(counts.every((n) => n > 750 && n < 1250)).toBe(true);
  });

  it("bounds of one and rejects zero", () => {
    expect(randomIndex(1)).toBe(0);
    expect(() => randomIndex(0)).toThrow(RangeError);
  });

  it("computes passphrase entropy from the real wordlist size", () => {
    const phrase = generatePassphrase({
      wordCount: 5,
      separator: "-",
      capitalise: false,
      appendNumber: false,
    });
    expect(phrase.value.split("-")).toHaveLength(5);
    expect(phrase.entropyBits).toBeCloseTo(5 * Math.log2(wordlistSize), 5);
  });

  it("has a wordlist with no duplicates", () => {
    // A repeated word would be twice as likely to be drawn, making the entropy
    // figure an overstatement.
    const phrase = generatePassphrase({
      wordCount: 200,
      separator: " ",
      capitalise: false,
      appendNumber: false,
    });
    expect(phrase.alphabetSize).toBe(wordlistSize);
    expect(wordlistSize).toBeGreaterThan(200);
  });

  it("buckets entropy into a verdict", () => {
    expect(judgeStrength(30)).toBe("very weak");
    expect(judgeStrength(70)).toBe("reasonable");
    expect(judgeStrength(200)).toBe("very strong");
  });
});

// ---------------------------------------------------------------------------
// timestamps
// ---------------------------------------------------------------------------

describe("timestamp converter", () => {
  it("infers the unit from magnitude", () => {
    expect(inferUnit(1_754_784_000)).toBe("seconds");
    expect(inferUnit(1_754_784_000_000)).toBe("milliseconds");
    expect(inferUnit(1_754_784_000_000_000)).toBe("microseconds");
    expect(inferUnit(1_754_784_000_000_000_000)).toBe("nanoseconds");
  });

  it("reads the same instant from any unit", () => {
    const iso = "2025-08-10T00:00:00.000Z";
    for (const [value, unit] of [
      ["1754784000", "seconds"],
      ["1754784000000", "milliseconds"],
      ["1754784000000000", "microseconds"],
    ] as const) {
      const result = parseTimestamp(value, unit);
      expect(result.ok, value).toBe(true);
      if (result.ok) expect(result.value.date.toISOString()).toBe(iso);
    }
  });

  it("parses a date string as well as a number", () => {
    const result = parseTimestamp("2026-08-10T12:00:00Z", "auto");
    expect(result.ok && result.value.date.toISOString()).toBe("2026-08-10T12:00:00.000Z");
  });

  it("converts back to every unit", () => {
    const date = new Date("2025-08-10T00:00:00.000Z");
    expect(toTimestamp(date, "seconds")).toBe("1754784000");
    expect(toTimestamp(date, "milliseconds")).toBe("1754784000000");
    expect(toTimestamp(date, "nanoseconds")).toBe("1754784000000000000");
  });

  it("rejects a value outside the representable range", () => {
    const result = parseTimestamp("99999999999999999999", "seconds");
    expect(result.ok).toBe(false);
  });

  /**
   * ISO weeks start on Monday and week 1 contains the first Thursday — so 1
   * January can land in week 52 or 53 of the PREVIOUS year. That off-by-one
   * breaks reports every January.
   */
  it("computes ISO weeks across a year boundary", () => {
    expect(isoWeek(new Date("2026-01-01T00:00:00Z"))).toBe("2026-W01");
    expect(isoWeek(new Date("2027-01-01T00:00:00Z"))).toBe("2026-W53");
    expect(isoWeek(new Date("2022-01-01T00:00:00Z"))).toBe("2021-W52");
  });

  it("computes the day of the year, including leap years", () => {
    expect(dayOfYear(new Date("2026-01-01T00:00:00Z"))).toBe(1);
    expect(dayOfYear(new Date("2026-12-31T00:00:00Z"))).toBe(365);
    expect(dayOfYear(new Date("2028-12-31T00:00:00Z"))).toBe(366);
  });
});

// ---------------------------------------------------------------------------
// QR
// ---------------------------------------------------------------------------

describe("qr generator", () => {
  it("encodes to a square matrix", () => {
    const result = encodeQr("https://shohruhdev.uz", "M");
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    expect(result.matrix).toHaveLength(result.size);
    expect(result.matrix[0]).toHaveLength(result.size);
    expect(result.version).toBeGreaterThan(0);
  });

  it("needs a larger version for more data", () => {
    const small = encodeQr("hi", "M");
    const large = encodeQr("x".repeat(300), "M");
    expect(small.ok && large.ok).toBe(true);
    if (!small.ok || !large.ok) return;
    expect(large.version).toBeGreaterThan(small.version);
  });

  it("refuses an empty input", () => {
    expect(encodeQr("", "M").ok).toBe(false);
  });

  it("renders one path element with a quiet zone", () => {
    const result = encodeQr("test", "L");
    expect(result.ok).toBe(true);
    if (!result.ok) return;

    const svg = renderSvg(result.matrix, result.size, {
      border: 4,
      foreground: "#000",
      background: "#fff",
    });

    // ONE path, not one rect per module — a version-10 code is 57×57, and three
    // thousand elements is a document that is slow to paint and huge to copy.
    expect(svg.match(/<path/g)).toHaveLength(1);
    expect(svg).toContain(`viewBox="0 0 ${result.size + 8} ${result.size + 8}"`);
    // Antialiased module edges are what make a scanner hesitate.
    expect(svg).toContain('shape-rendering="crispEdges"');
    expect(svg).toContain('role="img"');
  });

  it("omits the background rect when transparent", () => {
    const result = encodeQr("test", "L");
    if (!result.ok) return;
    const svg = renderSvg(result.matrix, result.size, {
      border: 4,
      foreground: "#000",
      background: "transparent",
    });
    expect(svg).not.toContain("<rect");
  });

  it("counts UTF-8 bytes, which is what QR capacity is measured in", () => {
    expect(byteLength("abc")).toBe(3);
    expect(byteLength("café")).toBe(5);
    expect(byteLength("👋")).toBe(4);
  });
});

// ---------------------------------------------------------------------------
// hashes
// ---------------------------------------------------------------------------

describe("hash generator", () => {
  it("formats bytes as lowercase hex", () => {
    expect(toHex(new Uint8Array([0, 15, 16, 255]))).toBe("000f10ff");
  });

  it("compares digests without short-circuiting", () => {
    const a = "abc123";
    expect(digestsMatch(a, a)).toBe(true);
    expect(digestsMatch(a, "ABC123")).toBe(true); // case-insensitive
    expect(digestsMatch(a, "abc124")).toBe(false);
    expect(digestsMatch(a, "abc12")).toBe(false); // length differs
  });
});
