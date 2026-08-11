import type { SiteContent } from "@/features/terminal/content";
import {
  blank,
  bullet,
  error,
  heading,
  row,
  routeRow,
  text,
  type Line,
} from "@/features/terminal/output";

/**
 * The command registry.
 *
 * Every command is a PURE FUNCTION from (args, content) to lines. No DOM, no
 * fetching, no React — which is what makes the whole set testable directly, and
 * what keeps the interactive component down to input handling and rendering.
 *
 * The two commands that need to do something in the world — `cd`/`open` and
 * `theme` — return an EFFECT alongside their output rather than performing it, so
 * they stay pure and the component decides how to carry it out.
 */

export type Effect =
  | { kind: "navigate"; href: string }
  | { kind: "theme"; value: "dark" | "light" | "toggle" }
  | { kind: "clear" }
  | { kind: "focus-search" };

export type CommandResult = {
  lines: Line[];
  effect?: Effect;
};

export type CommandContext = {
  content: SiteContent;
  /** Past command strings, oldest first. */
  history: string[];
  /** The current resolved theme, for `theme` with no argument to report. */
  theme: string;
};

export type Command = {
  name: string;
  /** One line, shown by `help`. */
  summary: string;
  /** Shown by `help <name>`. */
  usage?: string;
  aliases?: string[];
  /** Hidden from `help`, but runnable — the jokes and the aliases-only entries. */
  hidden?: boolean;
  run: (args: string[], ctx: CommandContext) => CommandResult;
};

// ---------------------------------------------------------------------------
// the fake filesystem
//
// A conceit that earns its place: it maps one-to-one onto real routes, so `ls`
// teaches the site's structure and `cd` actually navigates there. A filesystem
// that pretended to be Unix but went nowhere would be set dressing.
// ---------------------------------------------------------------------------

type Node = { name: string; href: string; description: string; dir: boolean };

const filesystem: Node[] = [
  {
    name: "about.txt",
    href: "/about",
    description: "who I am and how I work",
    dir: false,
  },
  {
    name: "resume.pdf",
    href: "/resume",
    description: "the printable version",
    dir: false,
  },
  { name: "contact.txt", href: "/contact", description: "how to reach me", dir: false },
  { name: "projects/", href: "/projects", description: "shipped systems", dir: true },
  { name: "blog/", href: "/blog", description: "writing", dir: true },
  {
    name: "playground/",
    href: "/playground",
    description: "13 browser tools",
    dir: true,
  },
  {
    name: "opensource/",
    href: "/opensource",
    description: "public repositories",
    dir: true,
  },
];

/** Resolve a path argument to a node, tolerating the forms people actually type. */
function resolveNode(input: string): Node | undefined {
  const cleaned = input
    .trim()
    .replace(/^\.?\//, "")
    .replace(/\/$/, "")
    .toLowerCase();
  if (cleaned === "" || cleaned === "~" || cleaned === ".") {
    return { name: "/", href: "/", description: "home", dir: true };
  }
  return filesystem.find(
    (node) =>
      node.name.replace(/\/$/, "").toLowerCase() === cleaned ||
      node.name.replace(/\.\w+$/, "").toLowerCase() === cleaned ||
      node.href.slice(1).toLowerCase() === cleaned,
  );
}

// ---------------------------------------------------------------------------
// commands
// ---------------------------------------------------------------------------

const help: Command = {
  name: "help",
  summary: "list the commands, or explain one",
  usage: "help [command]",
  run: (args) => {
    const [name] = args;

    if (name) {
      const command = findCommand(name);
      if (!command) return { lines: [error(`help: no such command: ${name}`)] };
      return {
        lines: [
          heading(command.name),
          text(command.summary, "muted"),
          ...(command.usage ? [blank(), row("usage", command.usage)] : []),
          ...(command.aliases?.length
            ? [row("aliases", command.aliases.join(", "))]
            : []),
        ],
      };
    }

    const visible = commands.filter((command) => !command.hidden);
    const width = Math.max(...visible.map((command) => command.name.length)) + 3;

    return {
      lines: [
        text("Commands · Tab completes, ↑/↓ walks history.", "muted"),
        blank(),
        ...visible.map((command) => row(command.name, command.summary, width)),
        blank(),
        text("Try: neofetch, projects, cd blog, theme light", "subtle"),
      ],
    };
  },
};

const whoami: Command = {
  name: "whoami",
  summary: "the short version",
  run: (_args, { content }) => {
    const current = content.profile.experiences.find((role) => role.current);
    return {
      lines: [
        text("Shohrux Abdullaev"),
        text(
          current ? `${current.title} @ ${current.company}` : "Full-stack engineer",
          "muted",
        ),
        text(content.profile.settings["contact.location"] ?? "", "subtle"),
      ],
    };
  },
};

const about: Command = {
  name: "about",
  summary: "the longer version",
  run: (_args, { content }) => {
    const bio = content.profile.settings["about.bio"];
    return {
      lines: [
        heading("About"),
        ...(bio ? wrap(bio, 76).map((line) => text(line, "muted")) : []),
        blank(),
        routeRow("full page", "/about", "/about"),
      ],
    };
  },
};

const skills: Command = {
  name: "skills",
  summary: "the stack, by group",
  usage: "skills [group]",
  run: (args, { content }) => {
    const filter = args[0]?.toLowerCase();
    const groups = filter
      ? content.profile.skill_groups.filter(
          (group) =>
            group.slug.includes(filter) || group.name.toLowerCase().includes(filter),
        )
      : content.profile.skill_groups;

    if (groups.length === 0) {
      return {
        lines: [
          error(`skills: no group matching "${args[0]}"`),
          text(
            `available: ${content.profile.skill_groups.map((g) => g.slug).join(", ")}`,
            "subtle",
          ),
        ],
      };
    }

    return {
      lines: groups.flatMap((group) => [
        heading(group.name),
        ...wrap(group.skills.map((skill) => skill.name).join("  ·  "), 76).map((line) =>
          text(line, "muted"),
        ),
        blank(),
      ]),
    };
  },
};

const experience: Command = {
  name: "experience",
  summary: "employment history",
  aliases: ["work"],
  run: (_args, { content }) => ({
    lines: [
      heading("Experience"),
      ...content.profile.experiences.flatMap((role) => [
        text(`${role.title} — ${role.company}`),
        text(
          `${role.started_at.slice(0, 7)} → ${role.ended_at?.slice(0, 7) ?? "present"}${
            role.employment_type ? ` · ${role.employment_type}` : ""
          }`,
          "subtle",
        ),
        blank(),
      ]),
      routeRow("full history", "/resume", "/resume"),
    ],
  }),
};

const education: Command = {
  name: "education",
  summary: "where I studied",
  run: (_args, { content }) => ({
    lines: [
      heading("Education"),
      ...content.profile.education.flatMap((entry) => [
        text(entry.institution),
        text(
          [entry.degree, entry.field].filter(Boolean).join(", ") ||
            entry.description ||
            "",
          "muted",
        ),
        text(
          `${entry.started_at.slice(0, 4)} → ${entry.ended_at?.slice(0, 4) ?? "present"}${
            entry.expected ? " (expected)" : ""
          }`,
          "subtle",
        ),
        blank(),
      ]),
    ],
  }),
};

const projects: Command = {
  name: "projects",
  summary: "shipped systems",
  usage: "projects [--all]",
  run: (args, { content }) => {
    const all = args.includes("--all") || args.includes("-a");
    const list = all ? content.projects : content.projects.slice(0, 6);

    return {
      lines: [
        heading(`Projects (${content.projects.length})`),
        ...list.map((project) =>
          bullet(
            `/projects/${project.slug}`,
            project.title,
            project.summary.slice(0, 60),
          ),
        ),
        ...(all || list.length === content.projects.length
          ? []
          : [
              text(
                `  … and ${content.projects.length - list.length} more — projects --all`,
                "subtle",
              ),
            ]),
        blank(),
        routeRow("browse", "/projects", "/projects"),
      ],
    };
  },
};

const posts: Command = {
  name: "posts",
  summary: "things I have written",
  aliases: ["blog"],
  run: (_args, { content }) => {
    if (content.posts.length === 0) {
      return { lines: [text("No posts yet.", "muted")] };
    }
    return {
      lines: [
        heading(`Writing (${content.posts.length})`),
        ...content.posts.map((post) =>
          bullet(`/blog/${post.slug}`, post.title, `${post.reading_minutes} min`),
        ),
        blank(),
        routeRow("browse", "/blog", "/blog"),
      ],
    };
  },
};

const tools: Command = {
  name: "tools",
  summary: "the playground utilities",
  run: (_args, { content }) => ({
    lines: [
      heading(`Playground (${content.tools.length})`),
      ...content.tools.map((tool) =>
        bullet(`/playground/${tool.slug}`, tool.slug, tool.name),
      ),
      blank(),
      text("All of them run entirely in your browser.", "subtle"),
    ],
  }),
};

const contact: Command = {
  name: "contact",
  summary: "how to reach me",
  run: (_args, { content }) => ({
    lines: [
      heading("Contact"),
      ...content.profile.social_links.map((link) => [
        {
          kind: "text" as const,
          value: (link.label ?? link.platform).padEnd(14),
          tone: "subtle" as const,
        },
        link.url.startsWith("http")
          ? { kind: "external" as const, href: link.url, label: link.handle ?? link.url }
          : { kind: "text" as const, value: link.handle ?? link.url },
      ]),
      blank(),
      routeRow("send a message", "/contact", "/contact"),
    ],
  }),
};

const resume: Command = {
  name: "resume",
  summary: "the printable version",
  aliases: ["cv"],
  run: () => ({
    lines: [routeRow("resume", "/resume", "/resume")],
    effect: { kind: "navigate", href: "/resume" },
  }),
};

const ls: Command = {
  name: "ls",
  summary: "list what is here",
  usage: "ls [path]",
  run: (args) => {
    const target = args.find((arg) => !arg.startsWith("-"));
    if (target) {
      const node = resolveNode(target);
      if (!node) return { lines: [error(`ls: ${target}: no such file or directory`)] };
      if (!node.dir) return { lines: [text(node.name)] };
    }

    const width = Math.max(...filesystem.map((node) => node.name.length)) + 3;
    return {
      lines: filesystem.map((node) => [
        {
          kind: "route" as const,
          href: node.href,
          label: node.name.padEnd(width),
        },
        { kind: "text" as const, value: node.description, tone: "muted" as const },
      ]),
    };
  },
};

const cd: Command = {
  name: "cd",
  summary: "go somewhere — this actually navigates",
  usage: "cd <path>",
  aliases: ["open"],
  run: (args) => {
    const target = args[0];
    if (!target || target === "~" || target === "/") {
      return { lines: [text("→ /", "muted")], effect: { kind: "navigate", href: "/" } };
    }

    const node = resolveNode(target);
    if (!node) {
      return {
        lines: [
          error(`cd: ${target}: no such file or directory`),
          text(`try: ${filesystem.map((n) => n.name).join(" ")}`, "subtle"),
        ],
      };
    }

    return {
      lines: [text(`→ ${node.href}`, "muted")],
      effect: { kind: "navigate", href: node.href },
    };
  },
};

const cat: Command = {
  name: "cat",
  summary: "read a file",
  usage: "cat <file>",
  run: (args, ctx) => {
    const target = args[0];
    if (!target) return { lines: [error("cat: missing operand")] };

    const node = resolveNode(target);
    if (!node) return { lines: [error(`cat: ${target}: no such file or directory`)] };
    if (node.dir) {
      return {
        lines: [error(`cat: ${node.name}: is a directory — try ls ${node.name}`)],
      };
    }

    // Files map to the command that prints their content, so `cat about.txt` and
    // `about` cannot drift apart.
    if (node.href === "/about") return about.run([], ctx);
    if (node.href === "/contact") return contact.run([], ctx);
    if (node.href === "/resume") return experience.run([], ctx);
    return { lines: [text(node.description, "muted")] };
  },
};

const theme: Command = {
  name: "theme",
  summary: "switch dark and light",
  usage: "theme [dark|light]",
  run: (args, ctx) => {
    const requested = args[0]?.toLowerCase();

    if (!requested) {
      return {
        lines: [
          row("current", ctx.theme),
          text("usage: theme dark | theme light", "subtle"),
        ],
      };
    }
    if (requested !== "dark" && requested !== "light") {
      return {
        lines: [error(`theme: unknown theme "${requested}" — try dark or light`)],
      };
    }
    return {
      lines: [text(`→ ${requested}`, "muted")],
      effect: { kind: "theme", value: requested },
    };
  },
};

const history: Command = {
  name: "history",
  summary: "what you have typed",
  run: (_args, ctx) => {
    if (ctx.history.length === 0) return { lines: [text("(empty)", "subtle")] };
    return {
      lines: ctx.history.map((entry, index) =>
        row(String(index + 1).padStart(4), entry, 6),
      ),
    };
  },
};

const clear: Command = {
  name: "clear",
  summary: "wipe the screen",
  run: () => ({ lines: [], effect: { kind: "clear" } }),
};

const echo: Command = {
  name: "echo",
  summary: "print the arguments",
  usage: "echo <text>",
  run: (args) => ({ lines: [text(args.join(" "))] }),
};

const date: Command = {
  name: "date",
  summary: "when this page was rendered",
  run: (_args, { content }) => ({
    lines: [
      row("rendered", content.builtAt),
      text(
        "The page's render time, not your clock — this terminal is server-rendered and cached.",
        "subtle",
      ),
    ],
  }),
};

const pwd: Command = {
  name: "pwd",
  summary: "print the working directory",
  run: () => ({ lines: [text("/home/visitor")] }),
};

/**
 * neofetch.
 *
 * The ASCII art is `sa` — the same monogram as the header — rather than a distro
 * logo, because a terminal on a personal site borrowing Arch's logo is a joke that
 * has been made. Every figure on the right is read from the snapshot, so it cannot
 * drift from the rest of the site.
 */
const neofetch: Command = {
  name: "neofetch",
  summary: "system information, such as it is",
  run: (_args, { content }) => {
    const current = content.profile.experiences.find((role) => role.current);
    const art = [
      "  ███████╗ █████╗ ",
      "  ██╔════╝██╔══██╗",
      "  ███████╗███████║",
      "  ╚════██║██╔══██║",
      "  ███████║██║  ██║",
      "  ╚══════╝╚═╝  ╚═╝",
    ];

    /**
     * Values are truncated to a fixed column.
     *
     * neofetch's whole visual idea is two aligned columns beside the art. A value
     * long enough to wrap pushes the next art row across and the block falls
     * apart — which is exactly what "Full Stack Developer (React / Python / LLM)
     * @ Citi Fuel (Staff Atlantic LLC)" did on a narrow screen.
     *
     * Role and company are separate rows rather than one long one, so the split
     * keeps the information instead of eliding it.
     */
    const facts: [string, string][] = [
      ["host", "shohruhdev.uz"],
      ["role", truncate(current?.title ?? "Full-stack engineer", 44)],
      ...(current
        ? ([["company", truncate(current.company, 44)]] as [string, string][])
        : []),
      ["uptime", `${content.stats.years_experience.toFixed(1)} years`],
      [
        "shipped",
        `${content.stats.project_count} systems · ${content.stats.company_count} companies`,
      ],
      ["stack", `${content.stats.tech_count} technologies`],
      ["frontend", "Next.js 16 · React 19 · Tailwind v4"],
      ["backend", "Go 1.25 · Fiber v3 · PostgreSQL 17"],
      ["writing", `${content.posts.length} posts`],
      ["tools", `${content.tools.length} in /playground`],
      ["theme", "oklch(0.475 0.112 241.67)"],
    ];

    // The art and the facts are interleaved into one column set, so the block
    // aligns however many facts there are.
    const rows = Math.max(art.length, facts.length);
    const lines: Line[] = [];

    for (let i = 0; i < rows; i++) {
      const segments: Line = [
        {
          kind: "text",
          value: (art[i] ?? "                   ").padEnd(20),
          tone: "brand",
        },
      ];
      const fact = facts[i];
      if (fact) {
        segments.push({ kind: "text", value: fact[0].padEnd(11), tone: "subtle" });
        segments.push({ kind: "text", value: fact[1], tone: "default" });
      }
      lines.push(segments);
    }

    return { lines };
  },
};

/** The joke. Every terminal has one, and refusing gracefully is funnier than a wall. */
const sudo: Command = {
  name: "sudo",
  summary: "you are not in the sudoers file",
  hidden: true,
  run: (args) => ({
    lines: [
      text(
        `visitor is not in the sudoers file. This incident has been reported${
          args.length > 0 ? " (it has not)" : ""
        }.`,
        "danger",
      ),
    ],
  }),
};

const exit: Command = {
  name: "exit",
  summary: "leave",
  hidden: true,
  run: () => ({
    lines: [
      text("There is no exit — this is a web page.", "muted"),
      text("Try `cd /` to go home, or just close the tab.", "subtle"),
    ],
  }),
};

const rm: Command = {
  name: "rm",
  summary: "no",
  hidden: true,
  run: (args) => ({
    lines: args.includes("-rf")
      ? [
          text("Nice try.", "warning"),
          text("Nothing here is yours to delete, and nothing here is real.", "subtle"),
        ]
      : [error("rm: this filesystem is read-only")],
  }),
};

export const commands: Command[] = [
  help,
  about,
  whoami,
  skills,
  experience,
  education,
  projects,
  posts,
  tools,
  contact,
  resume,
  neofetch,
  ls,
  cd,
  cat,
  theme,
  history,
  echo,
  date,
  pwd,
  clear,
  // hidden
  sudo,
  exit,
  rm,
];

/** Find a command by name or alias. */
export function findCommand(name: string): Command | undefined {
  const lower = name.toLowerCase();
  return commands.find(
    (command) => command.name === lower || command.aliases?.includes(lower),
  );
}

/**
 * Split a command line into a name and arguments.
 *
 * Quoted arguments are honoured, so `echo "hello world"` is one argument. A shell
 * that split on whitespace alone would make `echo` the only command where quoting
 * silently does nothing, which is a small lie about being a shell.
 */
export function tokenize(input: string): string[] {
  const tokens: string[] = [];
  let current = "";
  let quote: '"' | "'" | undefined;

  for (const char of input.trim()) {
    if (quote) {
      if (char === quote) quote = undefined;
      else current += char;
      continue;
    }
    if (char === '"' || char === "'") {
      quote = char;
      continue;
    }
    if (/\s/.test(char)) {
      if (current !== "") {
        tokens.push(current);
        current = "";
      }
      continue;
    }
    current += char;
  }
  if (current !== "") tokens.push(current);
  return tokens;
}

/** Run a command line. */
export function execute(input: string, ctx: CommandContext): CommandResult {
  const tokens = tokenize(input);
  if (tokens.length === 0) return { lines: [] };

  const [name, ...args] = tokens;
  const command = findCommand(name);

  if (!command) {
    const suggestion = suggest(name);
    return {
      lines: [
        error(`command not found: ${name}`),
        ...(suggestion ? [text(`did you mean: ${suggestion}?`, "subtle")] : []),
        text("`help` lists everything.", "subtle"),
      ],
    };
  }

  return command.run(args, ctx);
}

/**
 * The closest command name, when it is close enough to be worth offering.
 *
 * Levenshtein with a threshold of 2 — far enough to catch a transposition or a
 * missing letter, near enough that `xyzzy` gets no suggestion rather than a
 * confidently wrong one.
 */
export function suggest(input: string): string | undefined {
  let best: string | undefined;
  let bestDistance = 3;

  for (const command of commands) {
    for (const candidate of [command.name, ...(command.aliases ?? [])]) {
      const distance = levenshtein(input.toLowerCase(), candidate);
      if (distance < bestDistance) {
        bestDistance = distance;
        best = command.name;
      }
    }
  }
  return best;
}

function levenshtein(a: string, b: string): number {
  // Single-row DP: the full matrix is unnecessary for a distance, and the command
  // list is walked on every unknown input.
  let previous = Array.from({ length: b.length + 1 }, (_, i) => i);

  for (let i = 1; i <= a.length; i++) {
    const current = [i];
    for (let j = 1; j <= b.length; j++) {
      current[j] = Math.min(
        previous[j] + 1,
        current[j - 1] + 1,
        previous[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1),
      );
    }
    previous = current;
  }
  return previous[b.length];
}

// ---------------------------------------------------------------------------
// completion
// ---------------------------------------------------------------------------

export type Completion = {
  /** Every candidate, for display when the completion is ambiguous. */
  candidates: string[];
  /** The longest common prefix — what Tab should insert. */
  completed: string;
};

/**
 * Complete a partial command line.
 *
 * Completes the COMMAND at position 0 and a PATH afterwards, which is what a shell
 * does and what anyone typing here will expect. Returns the longest common prefix
 * rather than the first match, so pressing Tab on `p` fills in nothing and lists
 * `posts` and `projects` instead of silently choosing one.
 */
export function complete(input: string): Completion {
  const tokens = tokenize(input);
  const endsWithSpace = /\s$/.test(input);

  // Completing a fresh argument, or the command itself.
  if (tokens.length === 0 || (tokens.length === 1 && !endsWithSpace)) {
    const partial = tokens[0] ?? "";
    const names = commands
      .filter((command) => !command.hidden)
      .flatMap((command) => [command.name, ...(command.aliases ?? [])])
      .filter((name) => name.startsWith(partial.toLowerCase()))
      .sort();

    return { candidates: names, completed: commonPrefix(names) || partial };
  }

  // Path completion for the commands that take one.
  const commandName = tokens[0].toLowerCase();
  const takesPath = ["cd", "open", "ls", "cat"].includes(commandName);
  if (!takesPath) return { candidates: [], completed: input };

  const partial = endsWithSpace ? "" : (tokens[tokens.length - 1] ?? "");
  const names = filesystem
    .map((node) => node.name)
    .filter((name) => name.toLowerCase().startsWith(partial.toLowerCase()))
    .sort();

  if (names.length === 0) return { candidates: [], completed: input };

  const prefix = commonPrefix(names) || partial;
  const head = endsWithSpace ? tokens : tokens.slice(0, -1);
  return { candidates: names, completed: [...head, prefix].join(" ") };
}

/** The longest string every entry starts with. */
export function commonPrefix(values: string[]): string {
  if (values.length === 0) return "";
  if (values.length === 1) return values[0];

  let prefix = values[0];
  for (const value of values.slice(1)) {
    while (!value.startsWith(prefix)) {
      prefix = prefix.slice(0, -1);
      if (prefix === "") return "";
    }
  }
  return prefix;
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

/** Cut a value to a column, with an ellipsis when it does not fit. */
export function truncate(value: string, width: number): string {
  return value.length <= width ? value : `${value.slice(0, width - 1).trimEnd()}…`;
}

/** Wrap text to a column, breaking on spaces. */
export function wrap(value: string, width: number): string[] {
  const words = value.split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];

  const lines: string[] = [];
  let current = "";

  for (const word of words) {
    if (current === "") {
      current = word;
    } else if (current.length + 1 + word.length <= width) {
      current += ` ${word}`;
    } else {
      lines.push(current);
      current = word;
    }
  }
  lines.push(current);
  return lines;
}

/** The banner printed on first load. */
export function banner(content: SiteContent): Line[] {
  const current = content.profile.experiences.find((role) => role.current);
  return [
    heading("shohruhdev.uz — an actual shell, not a gimmick"),
    text(
      current ? `${current.title} @ ${current.company}` : "Full-stack engineer",
      "muted",
    ),
    blank(),
    text("Type `help` for the command list, or `neofetch` to start.", "subtle"),
    text("Tab completes · ↑/↓ walks history · Ctrl+L clears", "subtle"),
    blank(),
  ];
}
