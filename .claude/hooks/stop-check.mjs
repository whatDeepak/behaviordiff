// Stop: run the project's checks (.claude/checks.json) before Claude finishes.
// Exit 2 sends the failure back to Claude. Each check runs only when a changed file matches its
// `paths` regex, and not again until those files change. It never blocks because of its own
// environment problems: no git, no base branch, a missing tool or a timeout all end in exit 0.
import { createHash } from "node:crypto";
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";

// With shell: true Node joins arguments without quoting, so quote them ourselves. POSIX shells get
// single quotes (nothing expands inside). cmd.exe has no safe quoting for % ^ and !, so refuse
// those: the file_path comes from the model, and a refused format only costs the formatting.
const quote = (a) => {
  if (/^[\w@+=:,./\\-]+$/.test(a)) return a;
  if (process.platform !== "win32") return `'${a.replace(/'/g, `'\\''`)}'`;
  if (/[%^!]/.test(a)) throw new Error(`argument is not safe for cmd.exe: ${a}`);
  return `"${a.replace(/(\\*)"/g, '$1$1\\"').replace(/(\\+)$/, "$1$1")}"`;
};
const shellLine = (command) => command.map(quote).join(" ");

const TERMINAL = new Set(["completed", "failed", "killed", "cancelled", "stopped"]);

const skip = (note) => {
  if (note) console.error(`stop-check: skipped, ${note}`);
  process.exit(0);
};

let input = {};
try {
  input = JSON.parse(readFileSync(0, "utf8"));
} catch {
  // No usable input: carry on with defaults.
}

// A subagent that is still editing would fail checks for no good reason. Shells don't count:
// a dev server left running must not turn this check off.
if ((input.background_tasks ?? []).some((t) => t.type === "subagent" && !TERMINAL.has(t.status))) skip();

const git = (cwd, ...args) =>
  execFileSync("git", args, { cwd, encoding: "utf8", maxBuffer: 1 << 25, stdio: ["ignore", "pipe", "ignore"] });

let root;
let config;
try {
  root = git(input.cwd || process.env.CLAUDE_PROJECT_DIR || process.cwd(), "rev-parse", "--show-toplevel").trim();
  config = JSON.parse(readFileSync(join(root, ".claude/checks.json"), "utf8"));
} catch {
  skip("no git repository or no readable .claude/checks.json");
}

const checks = (config.checks ?? []).filter((c) => Array.isArray(c.command) && c.name !== "REPLACE-ME");
if (checks.length === 0) skip("no checks configured in .claude/checks.json");

let changed;
let base;
try {
  // Merge-base, so commits that landed on the base branch after branching don't count as ours.
  // core.quotePath=false keeps non-ASCII file names readable instead of "caf\\303\\251.ts".
  base = git(root, "merge-base", `origin/${config.baseBranch ?? "main"}`, "HEAD").trim();
  changed = [
    ...git(root, "-c", "core.quotePath=false", "diff", "--name-only", base).split("\n"),
    ...git(root, "-c", "core.quotePath=false", "ls-files", "--others", "--exclude-standard").split("\n"),
  ].filter(Boolean);
} catch {
  skip(`no origin/${config.baseBranch ?? "main"} to compare against`);
}
changed = [...new Set(changed)].sort();

const cacheFile = resolve(root, git(root, "rev-parse", "--git-path", "claude-stop-check").trim());
let cache = {};
try {
  cache = JSON.parse(readFileSync(cacheFile, "utf8"));
} catch {
  // First run.
}

// A passing result is reused only while nothing that could change it has changed: every changed
// file (not just the ones matching `paths`, so a fixture or lockfile counts), the base commit the
// branch is measured from, and the check's own command. `paths` only decides whether it runs.
const all = createHash("sha256").update(`${base}\0`);
for (const f of changed) {
  const p = join(root, f);
  let content = "deleted";
  try {
    content = readFileSync(p);
  } catch {
    // Deleted, or a directory or submodule: the name alone is enough for the key.
  }
  all.update(`${f}\0`).update(content).update("\0");
}
const state = all.digest("hex");

const failures = [];
const passed = {};
for (const check of checks) {
  try {
    const re = new RegExp(check.paths ?? ".");
    if (!changed.some((f) => re.test(f))) continue;
    const digest = createHash("sha256").update(state).update(JSON.stringify(check.command)).digest("hex");
    if (cache[check.name] === digest) continue;
    // shell: true so npm and other .cmd shims resolve on Windows; the command comes from checks.json.
    const r = spawnSync(shellLine(check.command), { cwd: root, shell: true, encoding: "utf8", timeout: (check.timeoutSeconds ?? 120) * 1000 });
    if (r.error) {
      console.error(`stop-check: ${check.name} did not finish (${r.error.code ?? r.error.message}), not blocking`);
      continue;
    }
    if (r.status === 0) {
      passed[check.name] = digest;
    } else {
      const out = `${r.stdout}\n${r.stderr}`.replace(/\x1b\[[0-9;]*m/g, "").trim().split("\n");
      failures.push(`${check.name} failed (exit ${r.status}): ${check.command.join(" ")}\n${out.slice(-40).join("\n")}`);
    }
  } catch (error) {
    // A bad regex or an unreadable path loses one check, loudly, and never blocks the others.
    console.error(`stop-check: ${check.name} skipped (${error.message})`);
  }
}

// Remember what passed even when another check failed, so a passing check isn't rerun every time.
try {
  mkdirSync(dirname(cacheFile), { recursive: true });
  writeFileSync(cacheFile, JSON.stringify({ ...cache, ...passed }));
} catch {
  // A cache problem only costs a re-run.
}
if (failures.length) {
  console.error(failures.join("\n\n"));
  process.exit(2);
}
process.exit(0);
