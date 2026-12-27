// PostToolUse (Edit|Write): run the formatter from .claude/checks.json on the edited file.
// With "onlyIfCleanAtHead": true it formats only new files, or files whose committed version was
// already clean, so touching an old unformatted file doesn't bury the real change in noise.
// This must never block an edit: any problem ends in a silent exit 0.
import { execFileSync, spawnSync } from "node:child_process";
import { readFileSync, rmSync, writeFileSync } from "node:fs";
import { basename, dirname, extname, join, relative, resolve, isAbsolute, sep } from "node:path";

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

const SKIP = new Set(["node_modules", ".next", "dist", "build", "vendor", ".git"]);
const SKIP_FILES = new Set(["package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum"]);

try {
  const input = JSON.parse(readFileSync(0, "utf8"));
  const root = resolve(process.env.CLAUDE_PROJECT_DIR || input.cwd || process.cwd());
  const config = JSON.parse(readFileSync(join(root, ".claude/checks.json"), "utf8"));
  const file = resolve(root, input.tool_input.file_path);
  const rel = relative(root, file);
  const parts = rel.split(sep);
  if (isAbsolute(rel) || parts[0] === ".." || parts.some((p) => SKIP.has(p)) || SKIP_FILES.has(basename(file))) {
    process.exit(0);
  }
  const rule = (config.format ?? []).find((f) => f.ext?.includes(extname(file)));
  if (!rule || !Array.isArray(rule.command)) process.exit(0);

  const run = (target) => {
    const line = shellLine(rule.command.map((a) => a.replaceAll("{file}", target)));
    return spawnSync(line, { cwd: root, shell: true, encoding: "utf8", timeout: 25_000 });
  };

  if (rule.onlyIfCleanAtHead) {
    const git = (...args) =>
      execFileSync("git", args, { cwd: root, encoding: "utf8", maxBuffer: 1 << 25, stdio: ["ignore", "pipe", "ignore"] });
    const gitPath = rel.split(sep).join("/");
    let tracked = false;
    try {
      // ls-tree exits 0 with no output for a path missing from HEAD. It fails in a repo with no
      // commits yet, where every file is new.
      tracked = Boolean(git("ls-tree", "--name-only", "HEAD", "--", gitPath).trim());
    } catch {
      // No HEAD: treat the file as new.
    }
    if (tracked) {
      // Format the committed version in a copy next to the real file, so the formatter finds the
      // same config (.prettierrc, .editorconfig) it would for the real one. If it would change the
      // committed version, the file was not clean, so leave the edited file alone.
      const copy = join(dirname(file), `.fmt-${basename(file)}`);
      try {
        writeFileSync(copy, git("show", `HEAD:./${gitPath}`));
        const before = readFileSync(copy, "utf8");
        run(copy);
        if (readFileSync(copy, "utf8") !== before) process.exit(0);
      } finally {
        rmSync(copy, { force: true });
      }
    }
  }
  run(file);
} catch {
  // Never fail an edit over formatting.
}
process.exit(0);
