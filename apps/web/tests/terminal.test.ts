import { describe, expect, it } from "vitest";
import {
  banner,
  commands,
  commonPrefix,
  complete,
  execute,
  findCommand,
  suggest,
  tokenize,
  truncate,
  wrap,
  type CommandContext,
} from "@/features/terminal/commands";
import { lineToString } from "@/features/terminal/output";
import type { SiteContent } from "@/features/terminal/content";

/**
 * The terminal's commands.
 *
 * Every command is a pure function from (args, content) to lines — no DOM, no
 * React, no fetching — so the whole set is testable here, and the interactive
 * component is left with nothing but input handling and rendering.
 */

const content: SiteContent = {
  profile: {
    skill_groups: [
      {
        id: "1",
        slug: "languages",
        name: "Languages",
        skills: [
          { id: "a", name: "TypeScript", level: 5, featured: true },
          { id: "b", name: "Go", level: 4, featured: true },
        ],
      },
      {
        id: "2",
        slug: "data",
        name: "Data & AI",
        skills: [{ id: "c", name: "PostgreSQL", level: 5, featured: true }],
      },
    ],
    experiences: [
      {
        id: "e1",
        company: "Citi Fuel",
        title: "Full Stack Developer",
        highlights: [],
        tech_stack: [],
        company_logo: null,
        started_at: "2026-03-01",
        ended_at: null,
        current: true,
        duration_months: 5,
      },
      {
        id: "e2",
        company: "REALSOFT",
        title: "Full Stack Developer",
        highlights: [],
        tech_stack: [],
        company_logo: null,
        started_at: "2024-02-01",
        ended_at: "2026-03-01",
        current: false,
        duration_months: 25,
      },
    ],
    education: [
      {
        id: "ed1",
        institution: "Tashkent State University of Economics",
        degree: "Accounting & Audit",
        started_at: "2023-09-01",
        ended_at: "2027-06-01",
        expected: true,
        logo: null,
      },
    ],
    certificates: [],
    testimonials: [],
    languages: [],
    social_links: [
      {
        id: "s1",
        platform: "github",
        label: "GitHub",
        url: "https://github.com/ShohruxMurodovich",
        handle: "@ShohruxMurodovich",
        primary: true,
      },
      {
        id: "s2",
        platform: "email",
        label: "Email",
        url: "mailto:shohrux.job@gmail.com",
        handle: "shohrux.job@gmail.com",
        primary: true,
      },
    ],
    timeline: [],
    settings: {
      "about.bio": "Full-stack engineer with 3+ years of commercial experience.",
      "contact.location": "Tashkent, Uzbekistan",
    },
  },
  stats: {
    years_experience: 3.17,
    project_count: 8,
    company_count: 4,
    tech_count: 29,
  },
  projects: [
    {
      id: "p1",
      slug: "proctoring-uz",
      title: "Proctoring.uz",
      summary: "Face-ID invigilation at 10,000+ concurrent exam sessions.",
      tech_stack: [],
      metrics: [],
      category: null,
      cover_image: null,
      featured: true,
      started_at: null,
      ended_at: null,
      ongoing: false,
      view_count: 0,
      updated_at: "2026-08-01T00:00:00Z",
    },
  ],
  posts: [
    {
      id: "b1",
      slug: "the-rate-limiter-that-never-ran",
      title: "Two ways a rate limiter looks installed and does nothing",
      excerpt: "…",
      category: null,
      tags: [],
      cover_image: null,
      featured: true,
      reading_minutes: 5,
      view_count: 0,
      comment_count: 0,
      published_at: "2026-08-04T00:00:00Z",
      updated_at: "2026-08-04T00:00:00Z",
    },
  ],
  tools: [
    { slug: "json-formatter", name: "JSON formatter", tagline: "Format and minify." },
    { slug: "jwt-decoder", name: "JWT decoder", tagline: "Never asks for a secret." },
  ],
  builtAt: "2026-08-10T12:00:00Z",
};

const ctx: CommandContext = { content, history: [], theme: "dark" };

/** Run a command line and flatten the output to plain text. */
function run(input: string, over: Partial<CommandContext> = {}): string {
  return execute(input, { ...ctx, ...over })
    .lines.map(lineToString)
    .join("\n");
}

// ---------------------------------------------------------------------------
// parsing
// ---------------------------------------------------------------------------

describe("tokenize", () => {
  it("splits on whitespace", () => {
    expect(tokenize("  ls   projects  ")).toEqual(["ls", "projects"]);
  });

  it("honours quotes, so echo is not the one command where quoting lies", () => {
    expect(tokenize('echo "hello world"')).toEqual(["echo", "hello world"]);
    expect(tokenize("echo 'a b' c")).toEqual(["echo", "a b", "c"]);
  });

  it("returns nothing for an empty line", () => {
    expect(tokenize("   ")).toEqual([]);
  });
});

describe("execute", () => {
  it("does nothing for an empty line", () => {
    expect(execute("", ctx).lines).toEqual([]);
  });

  it("reports an unknown command and offers the nearest match", () => {
    const output = run("neofech");
    expect(output).toContain("command not found: neofech");
    expect(output).toContain("neofetch");
  });

  it("offers no suggestion when nothing is close", () => {
    // A confidently wrong suggestion is worse than none.
    const output = run("xyzzy");
    expect(output).toContain("command not found");
    expect(output).not.toContain("did you mean");
  });

  it("resolves aliases", () => {
    expect(findCommand("work")?.name).toBe("experience");
    expect(findCommand("blog")?.name).toBe("posts");
    expect(findCommand("cv")?.name).toBe("resume");
  });

  it("is case-insensitive", () => {
    expect(run("WHOAMI")).toContain("Shohrux Abdullaev");
  });
});

// ---------------------------------------------------------------------------
// commands
// ---------------------------------------------------------------------------

describe("commands read from the snapshot", () => {
  it("whoami reports the current role", () => {
    const output = run("whoami");
    expect(output).toContain("Shohrux Abdullaev");
    expect(output).toContain("Full Stack Developer @ Citi Fuel");
    expect(output).toContain("Tashkent, Uzbekistan");
  });

  it("neofetch keeps every value inside its column, so the art stays aligned", () => {
    // A value long enough to wrap pushes the next art row across and the block
    // falls apart. This is what the real role string did on a narrow screen:
    // "Full Stack Developer (React / Python / LLM) @ Citi Fuel (Staff Atlantic LLC)".
    const long: SiteContent = {
      ...content,
      profile: {
        ...content.profile,
        experiences: [
          {
            ...content.profile.experiences[0],
            title: "Full Stack Developer (React / Python / LLM) and Occasional DBA",
            company: "Citi Fuel (Staff Atlantic LLC), Tashkent, Uzbekistan, Earth",
          },
        ],
      },
    };

    for (const line of execute("neofetch", { ...ctx, content: long }).lines) {
      expect(lineToString(line).length, lineToString(line)).toBeLessThanOrEqual(80);
    }
  });

  it("truncate cuts to the column and marks it", () => {
    expect(truncate("short", 20)).toBe("short");
    expect(truncate("a".repeat(30), 10)).toHaveLength(10);
    expect(truncate("a".repeat(30), 10).endsWith("…")).toBe(true);
  });

  it("neofetch shows figures from the stats, not hardcoded ones", () => {
    const output = run("neofetch");
    expect(output).toContain("3.2 years"); // 3.17 to one decimal
    expect(output).toContain("8 systems");
    expect(output).toContain("4 companies");
    expect(output).toContain("29 technologies");
    // One line per fact plus the art, aligned into a block.
    expect(execute("neofetch", ctx).lines.length).toBeGreaterThanOrEqual(10);
  });

  it("projects lists real slugs", () => {
    expect(run("projects")).toContain("Proctoring.uz");
  });

  it("posts lists real titles", () => {
    expect(run("posts")).toContain("rate limiter");
    expect(run("blog")).toContain("rate limiter");
  });

  it("skills filters by group and explains an unknown one", () => {
    expect(run("skills languages")).toContain("TypeScript");
    expect(run("skills languages")).not.toContain("PostgreSQL");

    const bad = run("skills nonsense");
    expect(bad).toContain("no group matching");
    // The error names the groups that do exist rather than leaving them to guess.
    expect(bad).toContain("languages");
  });

  it("experience lists roles newest first, with an open end for the current one", () => {
    const output = run("experience");
    expect(output).toContain("Citi Fuel");
    expect(output).toContain("present");
  });

  it("contact renders links, not bare text", () => {
    const { lines } = execute("contact", ctx);
    const kinds = lines.flat().map((segment) => segment.kind);
    expect(kinds).toContain("external");
  });

  it("history echoes what was typed", () => {
    const output = run("history", { history: ["neofetch", "ls"] });
    expect(output).toContain("neofetch");
    expect(output).toContain("ls");
  });

  it("history says so when empty rather than printing nothing", () => {
    expect(run("history")).toContain("(empty)");
  });

  it("date reports the render time, not the reader's clock", () => {
    const output = run("date");
    expect(output).toContain("2026-08-10T12:00:00Z");
  });

  it("echo prints its arguments", () => {
    expect(run('echo "hello  world"')).toBe("hello  world");
  });
});

describe("help", () => {
  it("lists every visible command", () => {
    const output = run("help");
    for (const command of commands.filter((c) => !c.hidden)) {
      expect(output, `help omits ${command.name}`).toContain(command.name);
    }
  });

  it("hides the jokes from the listing but keeps them runnable", () => {
    expect(run("help")).not.toContain("sudoers");
    expect(run("sudo rm -rf /")).toContain("not in the sudoers file");
  });

  it("explains one command", () => {
    const output = run("help cd");
    expect(output).toContain("cd <path>");
  });

  it("reports an unknown command name", () => {
    expect(run("help nonsense")).toContain("no such command");
  });
});

// ---------------------------------------------------------------------------
// the filesystem
// ---------------------------------------------------------------------------

describe("the filesystem maps onto real routes", () => {
  it("ls lists entries as links", () => {
    const { lines } = execute("ls", ctx);
    const routes = lines.flat().filter((segment) => segment.kind === "route");
    expect(routes.length).toBeGreaterThan(5);
    // Every entry points at a route that exists on this site.
    for (const segment of routes) {
      if (segment.kind !== "route") continue;
      expect(segment.href.startsWith("/")).toBe(true);
    }
  });

  it("cd returns a navigate effect, so it actually goes somewhere", () => {
    // A filesystem that pretends to be Unix and goes nowhere is set dressing.
    expect(execute("cd projects", ctx).effect).toEqual({
      kind: "navigate",
      href: "/projects",
    });
    expect(execute("cd blog/", ctx).effect).toEqual({ kind: "navigate", href: "/blog" });
    expect(execute("cd /", ctx).effect).toEqual({ kind: "navigate", href: "/" });
    expect(execute("open about.txt", ctx).effect).toEqual({
      kind: "navigate",
      href: "/about",
    });
  });

  it("cd on a missing path errors and lists what exists", () => {
    const result = execute("cd nowhere", ctx);
    expect(result.effect).toBeUndefined();
    const output = result.lines.map(lineToString).join("\n");
    expect(output).toContain("no such file or directory");
    expect(output).toContain("about.txt");
  });

  it("cat reads a file and refuses a directory", () => {
    expect(run("cat about.txt")).toContain("Full-stack engineer");
    expect(run("cat projects")).toContain("is a directory");
    expect(run("cat")).toContain("missing operand");
  });

  it("cat about.txt and about print the same thing", () => {
    // Files map to the command that prints their content, so the two cannot drift.
    expect(run("cat about.txt")).toBe(run("about"));
  });
});

describe("effects", () => {
  it("theme returns a theme effect for a valid value only", () => {
    expect(execute("theme light", ctx).effect).toEqual({ kind: "theme", value: "light" });
    expect(execute("theme dark", ctx).effect).toEqual({ kind: "theme", value: "dark" });
    expect(execute("theme purple", ctx).effect).toBeUndefined();
    expect(run("theme purple")).toContain("unknown theme");
  });

  it("theme with no argument reports the current one", () => {
    expect(run("theme", { theme: "light" })).toContain("light");
  });

  it("clear returns a clear effect and no output", () => {
    const result = execute("clear", ctx);
    expect(result.effect).toEqual({ kind: "clear" });
    expect(result.lines).toEqual([]);
  });
});

// ---------------------------------------------------------------------------
// completion
// ---------------------------------------------------------------------------

describe("completion", () => {
  it("completes an unambiguous command", () => {
    expect(complete("neo").completed).toBe("neofetch");
  });

  it("returns the COMMON PREFIX when ambiguous, not the first match", () => {
    // Silently choosing one of several is the behaviour that makes shell
    // completion untrustworthy. `p` matches posts, projects, pwd → no prefix.
    const result = complete("p");
    expect(result.candidates.length).toBeGreaterThan(1);
    expect(result.candidates).toContain("posts");
    expect(result.candidates).toContain("projects");
    expect(result.completed).toBe("p");
  });

  it("advances to the shared prefix when there is one", () => {
    // `e` matches echo, education, experience, exit → no shared prefix beyond "e".
    // `ed` matches only education.
    expect(complete("ed").completed).toBe("education");
  });

  it("offers no candidates for a command that does not exist", () => {
    expect(complete("zzz").candidates).toEqual([]);
  });

  it("completes paths after a command that takes one", () => {
    const result = complete("cd pro");
    expect(result.completed).toBe("cd projects/");
    expect(result.candidates).toEqual(["projects/"]);
  });

  it("lists every path when the argument is empty", () => {
    const result = complete("cd ");
    expect(result.candidates.length).toBeGreaterThan(5);
  });

  it("does not complete arguments for commands that take no path", () => {
    expect(complete("echo hel").candidates).toEqual([]);
  });

  it("excludes hidden commands from completion", () => {
    // `sudo` still runs; offering it via Tab would spoil the joke and pad the list.
    expect(complete("su").candidates).not.toContain("sudo");
  });

  it("commonPrefix handles the edge cases", () => {
    expect(commonPrefix([])).toBe("");
    expect(commonPrefix(["only"])).toBe("only");
    expect(commonPrefix(["abc", "abd"])).toBe("ab");
    expect(commonPrefix(["abc", "xyz"])).toBe("");
  });
});

describe("suggest", () => {
  it("finds a near miss", () => {
    expect(suggest("hepl")).toBe("help");
    expect(suggest("projets")).toBe("projects");
  });

  it("gives up rather than guessing", () => {
    expect(suggest("qqqqqqqq")).toBeUndefined();
  });
});

// ---------------------------------------------------------------------------
// formatting
// ---------------------------------------------------------------------------

describe("wrap", () => {
  it("breaks on spaces at the given width", () => {
    const lines = wrap("one two three four five six seven", 12);
    expect(lines.every((line) => line.length <= 12)).toBe(true);
    expect(lines.join(" ")).toBe("one two three four five six seven");
  });

  it("does not split a word longer than the width", () => {
    // Truncating an identifier is worse than one long line.
    expect(wrap("supercalifragilistic", 5)).toEqual(["supercalifragilistic"]);
  });

  it("handles empty input", () => {
    expect(wrap("", 20)).toEqual([]);
  });
});

describe("banner", () => {
  it("names the current role and points at help", () => {
    const output = banner(content).map(lineToString).join("\n");
    expect(output).toContain("Citi Fuel");
    expect(output).toContain("help");
    // The keyboard affordances are stated up front, not left to be discovered.
    expect(output).toContain("Tab completes");
  });
});

describe("registry integrity", () => {
  it("has no duplicate names or aliases", () => {
    const seen = new Set<string>();
    for (const command of commands) {
      for (const name of [command.name, ...(command.aliases ?? [])]) {
        expect(seen.has(name), `duplicate: ${name}`).toBe(false);
        seen.add(name);
      }
    }
  });

  it("gives every command a summary", () => {
    for (const command of commands) {
      expect(command.summary, `${command.name} has no summary`).not.toBe("");
    }
  });

  it("runs every command without throwing, with and without arguments", () => {
    // The realistic failure is a command that assumes an argument it did not get.
    for (const command of commands) {
      expect(() => command.run([], ctx), `${command.name} with no args`).not.toThrow();
      expect(() => command.run(["x"], ctx), `${command.name} with an arg`).not.toThrow();
    }
  });

  it("survives an empty snapshot", () => {
    // The state on a fresh database: no projects, no posts, no social links.
    const empty: SiteContent = {
      ...content,
      projects: [],
      posts: [],
      tools: [],
      profile: {
        ...content.profile,
        experiences: [],
        education: [],
        social_links: [],
        skill_groups: [],
      },
    };
    const emptyCtx: CommandContext = { content: empty, history: [], theme: "dark" };

    for (const command of commands) {
      expect(() => command.run([], emptyCtx), `${command.name}`).not.toThrow();
    }
    expect(execute("posts", emptyCtx).lines.map(lineToString).join("")).toContain(
      "No posts yet",
    );
  });
});
