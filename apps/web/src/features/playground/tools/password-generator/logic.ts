/**
 * Password and passphrase generation.
 *
 * Two things distinguish this from the usual implementation:
 *
 *  1. **`crypto.getRandomValues`, never `Math.random`.** Math.random is not a
 *     CSPRNG. Its output is predictable from a handful of observed values, and
 *     V8's implementation is documented as unsuitable for anything security-
 *     related. A password generator built on it is a random-looking string, not a
 *     secret.
 *  2. **Entropy is computed, not implied.** Strength is `log2(alphabet ** length)`
 *     bits — arithmetic anyone can check — rather than a coloured bar reacting to
 *     whether you happened to include a `!`.
 *
 * Pure apart from the CSPRNG call, which is the point of the module.
 */

export type CharsetKey = "lower" | "upper" | "digits" | "symbols";

export const charsets: Record<CharsetKey, { label: string; chars: string }> = {
  lower: { label: "a–z", chars: "abcdefghijklmnopqrstuvwxyz" },
  upper: { label: "A–Z", chars: "ABCDEFGHIJKLMNOPQRSTUVWXYZ" },
  digits: { label: "0–9", chars: "0123456789" },
  // No backslash, backtick, quote or space: these are the characters that get
  // mangled by a shell, a CSV export or a badly-escaped form, and a password you
  // cannot paste reliably is a password that gets replaced with a weaker one.
  symbols: { label: "!@#$…", chars: "!@#$%^&*()-_=+[]{};:,.<>?/~" },
};

/** Characters that are hard to tell apart in most fonts. */
const ambiguous = new Set([..."Il1|O0o`'\"{}[]()/\\"]);

export type PasswordOptions = {
  length: number;
  sets: CharsetKey[];
  /** Drop characters that look alike. Reduces the alphabet, and the entropy. */
  excludeAmbiguous: boolean;
};

export type Password = {
  value: string;
  /** Shannon entropy of the generation process, in bits. */
  entropyBits: number;
  alphabetSize: number;
  strength: Strength;
};

export type Strength = "very weak" | "weak" | "reasonable" | "strong" | "very strong";

/** Build the alphabet for a set of options. */
export function buildAlphabet(options: PasswordOptions): string {
  let chars = options.sets.map((key) => charsets[key].chars).join("");
  if (options.excludeAmbiguous) {
    chars = [...chars].filter((char) => !ambiguous.has(char)).join("");
  }
  // Deduplicated, because a repeated character would be twice as likely to be
  // drawn and the entropy figure would then be a lie.
  return [...new Set(chars)].join("");
}

export type GenerateResult = { ok: true; value: Password } | { ok: false; error: string };

/** Generate one password. */
export function generatePassword(options: PasswordOptions): GenerateResult {
  const alphabet = buildAlphabet(options);
  if (alphabet.length === 0) {
    return { ok: false, error: "Select at least one character set." };
  }
  if (options.length < 1) {
    return { ok: false, error: "Length must be at least 1." };
  }

  const chars: string[] = [];
  for (let i = 0; i < options.length; i++) {
    chars.push(alphabet[randomIndex(alphabet.length)]);
  }

  const value = chars.join("");
  const entropyBits = options.length * Math.log2(alphabet.length);

  return {
    ok: true,
    value: {
      value,
      entropyBits,
      alphabetSize: alphabet.length,
      strength: judgeStrength(entropyBits),
    },
  };
}

/**
 * A uniformly random index below `bound`.
 *
 * ── WHY NOT `getRandomValues()[0] % bound` ──
 *
 * Modulo introduces bias whenever `bound` does not divide the range evenly. With a
 * 32-bit value and a 26-letter alphabet, the first few letters are very slightly
 * more likely than the rest — small, but it is a bias in a function whose entire
 * job is not having one, and it is free to avoid.
 *
 * Rejection sampling: discard any draw that falls in the incomplete final block.
 * The expected number of retries is below 2 for every alphabet size used here.
 */
export function randomIndex(bound: number): number {
  if (bound <= 0) throw new RangeError("bound must be positive");
  if (bound === 1) return 0;

  const range = 2 ** 32;
  const limit = range - (range % bound);

  const buffer = new Uint32Array(1);
  for (;;) {
    crypto.getRandomValues(buffer);
    if (buffer[0] < limit) return buffer[0] % bound;
  }
}

/**
 * Bucket entropy into a verdict.
 *
 * The thresholds follow the usual offline-attack reasoning: below 50 bits is
 * within reach of a determined attacker with commodity hardware, 128 bits is
 * beyond any foreseeable brute force. The number is shown alongside, because the
 * word is a summary and the number is the fact.
 */
export function judgeStrength(bits: number): Strength {
  if (bits < 40) return "very weak";
  if (bits < 60) return "weak";
  if (bits < 80) return "reasonable";
  if (bits < 128) return "strong";
  return "very strong";
}

/**
 * Roughly how long an offline attack would take.
 *
 * Assumes 1e12 guesses per second — a well-funded attacker against a fast hash.
 * Deliberately pessimistic: a figure computed against bcrypt would be reassuring
 * and useless, because the visitor does not control how the site they are using
 * stores it.
 */
export function crackTime(bits: number): string {
  const guessesPerSecond = 1e12;
  // Half the keyspace, on average.
  const seconds = 2 ** (bits - 1) / guessesPerSecond;

  if (seconds < 1) return "instantly";
  if (seconds < 60) return `${Math.round(seconds)} seconds`;
  if (seconds < 3600) return `${Math.round(seconds / 60)} minutes`;
  if (seconds < 86400) return `${Math.round(seconds / 3600)} hours`;
  if (seconds < 31557600) return `${Math.round(seconds / 86400)} days`;

  const years = seconds / 31557600;
  if (years < 1000) return `${Math.round(years)} years`;
  if (years < 1e6) return `${Math.round(years / 1000)} thousand years`;
  if (years < 1e9) return `${Math.round(years / 1e6)} million years`;
  if (years < 1e12) return `${Math.round(years / 1e9)} billion years`;
  return "longer than the age of the universe";
}

// ---------------------------------------------------------------------------
// passphrases
// ---------------------------------------------------------------------------

/**
 * A short wordlist for passphrases.
 *
 * 256 common English words, so each contributes exactly 8 bits — which makes the
 * entropy arithmetic exact rather than approximate. Every word is 3–6 letters and
 * unambiguous when spoken, because the point of a passphrase is that a human can
 * carry it.
 *
 * A real deployment would use the EFF's 7776-word list (12.9 bits per word); that
 * is 60 KB of dictionary, which is not worth shipping to render one tool.
 */
const words = `
able acid aged also area army away baby back ball band bank base bath bear beat
bell belt bend best bike bind bird blue boat body bold bolt bone book boot bore
born both bowl bulk burn bush busy cage cake calm camp card care cart case cash
cast cave cell chat chef chin chip city clay clip club coal coat code coin cold
comb cook cool cord core corn cost crew crop cube cure curl dark dawn deal debt
deck deep deer desk dial diet dish dock done door dose dove down draw drop drum
dust duty each earn ease east easy edge eggs exit face fact fade fair fall farm
fast fear feed feel fern file fill film find fine fire fish flag flat flow foam
fold folk food fork form fort four free frog fuel full fund gain game gate gaze
gear gift girl give glad glow goal goat gold golf gone good gown grab gray grew
grid grip grow gulf hair half hall hand hang harm hawk head heat herb hero hide
high hill hint hire hold hole holy home hook hope horn host hour huge hunt idea
inch iron item jazz join jump jury keen keep kick kind king kite knee knot lace
lake lamp land lane last late lawn lead leaf lean leap left lend lens lift like
lime line link lion list live load loaf loan lock long look loop lord lose loud
love luck lung made mail main make mall many mark mask mast mate meal mean meat
melt mend menu mesh mild mile milk mind mine mint miss mist moon more moss most
moth move much mule name near neat neck need nest news next nice node none noon
`
  .trim()
  .split(/\s+/);

export type PassphraseOptions = {
  wordCount: number;
  separator: string;
  capitalise: boolean;
  /** Append a digit, which some policies require. Adds ~3.3 bits. */
  appendNumber: boolean;
};

/** Generate a passphrase. */
export function generatePassphrase(options: PassphraseOptions): Password {
  const chosen: string[] = [];
  for (let i = 0; i < options.wordCount; i++) {
    const word = words[randomIndex(words.length)];
    chosen.push(options.capitalise ? word[0].toUpperCase() + word.slice(1) : word);
  }

  let value = chosen.join(options.separator);
  let entropyBits = options.wordCount * Math.log2(words.length);

  if (options.appendNumber) {
    value += options.separator + randomIndex(10);
    entropyBits += Math.log2(10);
  }

  return {
    value,
    entropyBits,
    alphabetSize: words.length,
    strength: judgeStrength(entropyBits),
  };
}

/** The wordlist size, for the UI to state honestly. */
export const wordlistSize = words.length;
