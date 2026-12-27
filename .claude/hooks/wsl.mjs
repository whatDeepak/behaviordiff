// Starts another hook: node wsl.mjs <hook file>. For a repo that Claude Code on Windows opens as
// \\wsl.localhost\<distro>\..., the hook runs inside that distro, on Linux paths: Windows git
// refuses such a repo (dubious ownership) and cmd.exe cannot use the path as a working directory,
// so the hook would otherwise skip silently. Anywhere else it runs the hook directly.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

// null unless p is a \\wsl.localhost\<distro>\... (or \\wsl$\...) path, with either slash.
const wsl = (p) => {
  const m = typeof p === "string" && p.replaceAll("/", "\\").match(/^\\\\wsl(?:\.localhost|\$)\\([^\\]+)(.*)$/i);
  return m ? { distro: m[1], path: m[2].replaceAll("\\", "/") || "/" } : null;
};

const hook = process.argv[2];
let input = readFileSync(0, "utf8");
let command = process.execPath;
let args = [join(dirname(fileURLToPath(import.meta.url)), hook)];

const root = wsl(process.env.CLAUDE_PROJECT_DIR);
if (root) {
  try {
    const data = JSON.parse(input);
    // A cwd outside this distro (C:\..., another distro) means nothing inside it: use the project.
    const cwd = wsl(data.cwd);
    data.cwd = cwd?.distro.toLowerCase() === root.distro.toLowerCase() ? cwd.path : root.path;
    if (data.tool_input) data.tool_input.file_path = wsl(data.tool_input.file_path)?.path ?? data.tool_input.file_path;
    input = JSON.stringify(data);
  } catch {
    // Not JSON: the hook copes with that itself.
  }
  command = "wsl.exe";
  args = ["-d", root.distro, "--cd", root.path, "--exec", "env", `CLAUDE_PROJECT_DIR=${root.path}`, "node", `.claude/hooks/${hook}`];
}

const r = spawnSync(command, args, { input, stdio: ["pipe", "inherit", "inherit"] });
if (r.error) console.error(`wsl.mjs: could not start ${hook} (${r.error.message})`);
process.exit(r.status ?? 1);
