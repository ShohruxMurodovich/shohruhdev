import { readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { tools, toolSlugs } from "@/features/playground/registry";

/**
 * The playground's privacy claim, enforced.
 *
 * /playground tells visitors that nothing they type is transmitted. That sentence
 * is worth exactly as much as whatever checks it — every tool site on the internet
 * says the same thing, and some of them are lying.
 *
 * So this suite reads the tool sources and fails the build if any of them gains a
 * way to send data anywhere. It is a blunt instrument: a source scan cannot prove
 * the absence of exfiltration in general. What it CAN do is make the obvious ways
 * impossible to add by accident, which is the realistic threat — nobody is going to
 * smuggle a covert channel into this repository, but somebody might reasonably add
 * a `fetch` to look up an exchange rate and not think about the promise on the
 * index page.
 */

const root = fileURLToPath(new URL("../src/features/playground", import.meta.url));
const toolsDir = path.join(root, "tools");

/** Every .ts/.tsx file under features/playground. */
function collectSources(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir)) {
    const full = path.join(dir, entry);
    if (statSync(full).isDirectory()) {
      out.push(...collectSources(full));
    } else if (/\.tsx?$/.test(entry) && !entry.endsWith(".test.ts")) {
      out.push(full);
    }
  }
  return out;
}

const sources = collectSources(root).map((file) => ({
  file,
  relative: path.relative(root, file),
  // Comments are stripped before scanning. Several of these files DISCUSS fetch
  // and XMLHttpRequest in their comments — explaining why they do not use them —
  // and a scanner that flagged prose would make the honest documentation a build
  // failure.
  text: stripComments(readFileSync(file, "utf8")),
}));

function stripComments(code: string): string {
  return code.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|[^:])\/\/.*$/gm, "$1");
}

describe("no tool can transmit anything", () => {
  /**
   * Every way a browser can talk to a network.
   *
   * `import(` is absent deliberately — dynamic import is how the loader works, and
   * it can only reach modules the bundler resolved at build time.
   */
  const networkApis = [
    "fetch(",
    "XMLHttpRequest",
    "WebSocket",
    "EventSource",
    "sendBeacon",
    "navigator.connection",
    "RTCPeerConnection",
    // Server-side reads. A tool importing one would run on the server, which is
    // the thing ssr:false exists to prevent.
    "next/headers",
    "next/cache",
    "server-only",
    '"use server"',
  ];

  for (const { relative, text } of sources) {
    it(relative, () => {
      for (const api of networkApis) {
        expect(text, `${relative} references ${api}`).not.toContain(api);
      }
    });
  }

  it("scans a non-trivial number of files, so a passing run means something", () => {
    // Guards against the failure mode where the glob breaks and every assertion
    // passes vacuously — which is exactly how the Vitest include bug in Phase 2
    // produced green runs over tests that were never collected.
    expect(sources.length).toBeGreaterThanOrEqual(25);
  });
});

describe("every tool is loaded client-side only", () => {
  const loaderRaw = readFileSync(path.join(root, "tool-loader.tsx"), "utf8");
  // Comments stripped, for the same reason as above: the file's own docblock
  // explains why it does NOT use a template-literal import, and a scanner that
  // read prose would flag the explanation.
  const loader = stripComments(loaderRaw);

  it("the loader is a Client Component", () => {
    expect(loaderRaw.startsWith('"use client"')).toBe(true);
  });

  it("declares ssr: false for every registered tool", () => {
    // `ssr: false` is what makes the guarantee structural: these modules never
    // execute on a server, so no server-side code path can observe the input.
    const declarations = loader.match(/ssr:\s*false/g) ?? [];
    expect(declarations).toHaveLength(toolSlugs.length);
  });

  it("maps every registered slug to its own directory", () => {
    // The IMPORT PATH is asserted, not the object key. Prettier strips quotes from
    // keys that are valid identifiers, so `base64:` and `uuid:` are bare while the
    // hyphenated ones are quoted — checking the key would depend on formatting.
    // The path also verifies more: that the slug resolves to the matching
    // directory, rather than merely appearing somewhere in the file.
    for (const slug of toolSlugs) {
      expect(loader, `no loader entry for ${slug}`).toContain(
        `playground/tools/${slug}/ui`,
      );
    }
  });

  it("uses a static map rather than a template-literal import", () => {
    // `import(\`./tools/${slug}/ui\`)` makes the bundler build a context module
    // covering everything the pattern matches, which defeats the code splitting —
    // every tool would ship with every other one.
    expect(loader).not.toMatch(/import\(\s*`/);
  });
});

describe("the JWT decoder never accepts a key", () => {
  const logic = stripComments(
    readFileSync(path.join(toolsDir, "jwt-decoder/logic.ts"), "utf8"),
  );
  const ui = stripComments(
    readFileSync(path.join(toolsDir, "jwt-decoder/ui.tsx"), "utf8"),
  );

  /**
   * The single most important property of this tool.
   *
   * A JWT debugger with a secret field trains people to paste production signing
   * keys into a web page. Enough of those pages have exfiltrated them for it to be
   * a known incident class, and the only reliable defence is not having the field.
   */
  it("has no parameter or state named like a key", () => {
    for (const forbidden of ["secret", "signingKey", "privateKey", "publicKey", "jwks"]) {
      expect(logic.toLowerCase(), `logic mentions ${forbidden}`).not.toContain(
        forbidden.toLowerCase(),
      );
    }
  });

  it("renders exactly one editable field — the token", () => {
    // Read-only CodeAreas are outputs (the decoded header and payload) and are
    // not somewhere a key could be typed. What matters is how many EDITABLE
    // fields exist: one is the token, and any second one is a place a secret
    // could go, whatever it is labelled.
    // `[^]` rather than the `s` flag: dotAll requires an es2018 target, and the
    // character class is equivalent and version-independent.
    const fields = [
      ...ui.matchAll(/<(input|textarea|CodeArea|Field)\b((?:[^>])*?)\/?>/g),
    ];
    const editable = fields.filter(([, , attrs]) => !/\breadOnly\b/.test(attrs));

    expect(fields.length).toBeGreaterThan(1); // the outputs exist
    expect(editable).toHaveLength(1);
  });

  it("does not import a crypto or verification library", () => {
    for (const forbidden of ["jose", "jsonwebtoken", "crypto.subtle", "createHmac"]) {
      expect(logic, `logic imports ${forbidden}`).not.toContain(forbidden);
    }
  });
});

describe("registry integrity", () => {
  it("has a unique slug per tool", () => {
    expect(new Set(toolSlugs).size).toBe(toolSlugs.length);
  });

  it("gives every tool the copy its pages need", () => {
    for (const tool of tools) {
      expect(tool.name, `${tool.slug} name`).not.toBe("");
      expect(tool.tagline, `${tool.slug} tagline`).not.toBe("");
      // The description becomes the page's meta description; anything under ~70
      // characters is too thin to be useful in a search result.
      expect(tool.description.length, `${tool.slug} description`).toBeGreaterThan(70);
      expect(tool.keywords.length, `${tool.slug} keywords`).toBeGreaterThan(1);
    }
  });

  it("has an implementation directory for every registered slug", () => {
    const directories = new Set(readdirSync(toolsDir));
    for (const slug of toolSlugs) {
      expect(directories.has(slug), `tools/${slug} is missing`).toBe(true);
    }
  });

  it("registers every implementation directory", () => {
    // The other direction: an orphaned tool directory is code nothing can reach.
    for (const dir of readdirSync(toolsDir)) {
      expect(toolSlugs, `tools/${dir} is not in the registry`).toContain(dir);
    }
  });
});
