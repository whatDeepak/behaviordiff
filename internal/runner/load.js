'use strict';
// Loads each changed package inside the sandbox, so that what it does on being loaded is traced even
// when no test reaches it. Each package and command gets its own process: one that quits, crashes or
// hangs does not stop the rest. Nothing this prints is read; the trace is what counts.
const fs = require('fs');
const path = require('path');
const Module = require('module');
const { spawn } = require('child_process');
const { pathToFileURL } = require('url');

const LIMIT_MS = 20000; // for one package or command

const read = (dir) => {
  try {
    return JSON.parse(fs.readFileSync(path.join(dir, 'package.json')));
  } catch {
    return null;
  }
};

const child = (args) => new Promise((done) => {
  // Its own process group, so that a hang is killed with everything it started. What a package
  // leaves running after it ends by itself is left alone: the sandbox waits for it.
  const c = spawn(process.execPath, [__filename, ...args], { stdio: 'ignore', detached: true });
  const timer = setTimeout(() => {
    try {
      process.kill(-c.pid, 'SIGKILL');
    } catch {}
  }, LIMIT_MS);
  const end = () => {
    clearTimeout(timer);
    done();
  };
  c.on('exit', end);
  c.on('error', end);
});

// Commands written for Node are run here, not spawned, so that running them is not itself a behavior.
const forNode = (file) => {
  try {
    const first = fs.readFileSync(file, 'utf8').split('\n', 1)[0];
    return first.startsWith('#!') ? /\bnode\b/.test(first) : /\.[cm]?js$/.test(file);
  } catch {
    return false;
  }
};

async function all() {
  for (const key of JSON.parse(fs.readFileSync(path.join(__dirname, 'list.json')))) {
    const pkg = read(key);
    if (!pkg) continue; // not installed on this side
    await child(['--load', key]);
    const bins = typeof pkg.bin === 'string' ? [pkg.bin] : Object.values(pkg.bin || {});
    for (const bin of bins) {
      const file = path.resolve(key, String(bin));
      if (forNode(file)) await child(['--bin', file]);
    }
  }
}

// entry is what `import` of the package's name would open.
const entry = (e) => {
  if (typeof e === 'string') return e;
  if (Array.isArray(e)) return entry(e[0]);
  if (!e) return undefined;
  if (e['.'] !== undefined) return entry(e['.']);
  for (const [condition, value] of Object.entries(e)) {
    if (['node', 'import', 'require', 'default'].includes(condition)) return entry(value);
  }
  return undefined;
};

async function load(key) {
  const at = key.lastIndexOf('node_modules/') + 'node_modules/'.length;
  const require_ = Module.createRequire(path.resolve(key.slice(0, at), 'load.js'));
  try {
    require_(key.slice(at));
  } catch (e) {
    // Only for `import`, or with a top-level await, which `require` cannot take.
    const file = entry((read(key) || {}).exports);
    if (file && /^ERR_(PACKAGE_PATH_NOT_EXPORTED|REQUIRE_)/.test(e.code)) {
      await import(pathToFileURL(path.resolve(key, file)).href);
    } else {
      throw e;
    }
  }
}

const [mode, target] = process.argv.slice(2);
if (mode === '--load') {
  load(target).catch(() => {
    process.exitCode = 1;
  });
} else if (mode === '--bin') {
  process.argv = [process.execPath, target, '--help'];
  Module.runMain();
} else {
  all();
}
