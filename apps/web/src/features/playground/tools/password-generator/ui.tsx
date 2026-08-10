"use client";

import { useCallback, useState } from "react";
import { RefreshCw } from "lucide-react";
import {
  Actions,
  CodeArea,
  CopyButton,
  ErrorNote,
  Note,
  NumberField,
  Panel,
  Row,
  Select,
  Toggle,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import {
  buildAlphabet,
  charsets,
  crackTime,
  generatePassphrase,
  generatePassword,
  wordlistSize,
  type CharsetKey,
  type Password,
} from "./logic";

type Mode = "password" | "passphrase";

const strengthTone: Record<Password["strength"], string> = {
  "very weak": "text-danger-text",
  weak: "text-danger-text",
  reasonable: "text-warning-text",
  strong: "text-success-text",
  "very strong": "text-success-text",
};

export function Tool() {
  const [mode, setMode] = useState<Mode>("password");
  const [length, setLength] = useState(20);
  const [sets, setSets] = useState<CharsetKey[]>(["lower", "upper", "digits", "symbols"]);
  const [excludeAmbiguous, setExcludeAmbiguous] = useState(false);
  const [count, setCount] = useState(5);

  const [words, setWords] = useState(5);
  const [separator, setSeparator] = useState("-");
  const [capitalise, setCapitalise] = useState(true);
  const [appendNumber, setAppendNumber] = useState(false);

  /**
   * Generated with a lazy initialiser, then adjusted during render when the
   * options change — not in an effect. See the same pattern in the UUID tool for
   * why: `setState` in an effect body commits an empty list and immediately
   * re-renders, which React's `set-state-in-effect` rule exists to prevent.
   *
   * Calling the CSPRNG during render is impure and would normally rule this out.
   * It is safe here because the component is loaded with `ssr: false` — it never
   * renders on a server — and a StrictMode double-render draws a second set of
   * passwords and keeps one, which is as correct as the first.
   */
  const build = useCallback((): { results: Password[]; error?: string } => {
    const out: Password[] = [];
    for (let i = 0; i < count; i++) {
      if (mode === "passphrase") {
        out.push(
          generatePassphrase({ wordCount: words, separator, capitalise, appendNumber }),
        );
        continue;
      }
      const result = generatePassword({ length, sets, excludeAmbiguous });
      if (!result.ok) return { results: [], error: result.error };
      out.push(result.value);
    }
    return { results: out };
  }, [
    mode,
    count,
    length,
    sets,
    excludeAmbiguous,
    words,
    separator,
    capitalise,
    appendNumber,
  ]);

  const [generated, setGenerated] = useState(build);

  // Every input that changes the output. Serialised so the comparison is a string
  // equality rather than a deep compare of an options object rebuilt each render.
  const signature = JSON.stringify([
    mode,
    count,
    length,
    [...sets].sort(),
    excludeAmbiguous,
    words,
    separator,
    capitalise,
    appendNumber,
  ]);
  const [lastSignature, setLastSignature] = useState(signature);

  if (lastSignature !== signature) {
    setLastSignature(signature);
    setGenerated(build());
  }

  const regenerate = useCallback(() => setGenerated(build()), [build]);

  const results = generated.results;
  const error = generated.error;

  const alphabetSize = buildAlphabet({ length, sets, excludeAmbiguous }).length;
  const first = results[0];

  return (
    <div className="flex flex-col gap-6">
      <Actions>
        <Select
          label="Type"
          value={mode}
          onChange={setMode}
          options={[
            { value: "password", label: "Random characters" },
            { value: "passphrase", label: "Passphrase (words)" },
          ]}
          className="w-56"
        />

        {mode === "password" ? (
          <>
            <NumberField
              label="Length"
              value={length}
              onChange={setLength}
              min={4}
              max={128}
              className="w-28"
            />
            <div className="flex flex-wrap gap-x-4 gap-y-1 pb-2">
              {(Object.keys(charsets) as CharsetKey[]).map((key) => (
                <Toggle
                  key={key}
                  label={charsets[key].label}
                  checked={sets.includes(key)}
                  onChange={(checked) =>
                    setSets((current) =>
                      checked ? [...current, key] : current.filter((k) => k !== key),
                    )
                  }
                />
              ))}
              <Toggle
                label="No look-alikes"
                checked={excludeAmbiguous}
                onChange={setExcludeAmbiguous}
              />
            </div>
          </>
        ) : (
          <>
            <NumberField
              label="Words"
              value={words}
              onChange={setWords}
              min={2}
              max={12}
              className="w-24"
            />
            <Select
              label="Separator"
              value={separator}
              onChange={setSeparator}
              options={[
                { value: "-", label: "hyphen" },
                { value: ".", label: "full stop" },
                { value: "_", label: "underscore" },
                { value: " ", label: "space" },
              ]}
              className="w-36"
            />
            <div className="flex flex-col gap-2 pb-2">
              <Toggle label="Capitalise" checked={capitalise} onChange={setCapitalise} />
              <Toggle
                label="Append a digit"
                checked={appendNumber}
                onChange={setAppendNumber}
              />
            </div>
          </>
        )}

        <NumberField
          label="How many"
          value={count}
          onChange={setCount}
          min={1}
          max={20}
          className="w-28"
        />

        <div className="ml-auto pb-1">
          <Button variant="secondary" size="sm" onClick={regenerate}>
            <RefreshCw aria-hidden />
            Regenerate
          </Button>
        </div>
      </Actions>

      {error && <ErrorNote>{error}</ErrorNote>}

      {results.length > 0 && (
        <>
          <Panel
            title="Generated"
            actions={
              <CopyButton
                value={results.map((r) => r.value).join("\n")}
                label="Copy all"
              />
            }
          >
            <CodeArea
              label="Generated passwords"
              value={results.map((r) => r.value).join("\n")}
              rows={Math.min(Math.max(results.length, 3), 12)}
              readOnly
            />
          </Panel>

          {first && (
            <Panel title="Strength">
              <dl className="rounded-lg border border-border bg-surface px-4 py-2">
                <Row
                  label="Entropy"
                  value={
                    <span className={cn("font-semibold", strengthTone[first.strength])}>
                      {first.entropyBits.toFixed(1)} bits — {first.strength}
                    </span>
                  }
                />
                <Row
                  label="Search space"
                  value={
                    mode === "passphrase"
                      ? `${wordlistSize} words ^ ${words} = 2^${first.entropyBits.toFixed(1)}`
                      : `${alphabetSize} characters ^ ${length} = 2^${first.entropyBits.toFixed(1)}`
                  }
                />
                <Row
                  label="Offline attack"
                  value={crackTime(first.entropyBits)}
                  mono={false}
                />
              </dl>
            </Panel>
          )}
        </>
      )}

      <Note>
        Entropy here is <code className="font-mono text-xs">log2(alphabet ^ length)</code>{" "}
        — the size of the space the generator drew from, which is arithmetic you can
        check. It is not a score inferred from whether the output happens to contain a{" "}
        <code className="font-mono text-xs">!</code>. The crack time assumes 10¹² guesses
        per second against a fast hash, which is deliberately pessimistic: you do not
        control how the site you are using stores it.
      </Note>

      <Note>
        Every draw comes from{" "}
        <code className="font-mono text-xs">crypto.getRandomValues</code> with rejection
        sampling, not <code className="font-mono text-xs">Math.random</code> and not{" "}
        <code className="font-mono text-xs">% alphabet.length</code>. Modulo on a 32-bit
        draw biases the first few characters of the alphabet very slightly — small, but it
        is a bias in the one function whose entire job is not having one.
        {mode === "passphrase" && (
          <>
            {" "}
            The wordlist is {wordlistSize} words, so each contributes{" "}
            {Math.log2(wordlistSize).toFixed(1)} bits. A real deployment would use the
            EFF&rsquo;s 7776-word list at 12.9 bits per word; that is 60 KB of dictionary,
            which is not worth shipping to render one tool.
          </>
        )}
      </Note>
    </div>
  );
}
