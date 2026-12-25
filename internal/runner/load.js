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
    // npm and Node accept a byte order mark; JSON.parse does not.
    return JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8').replace(/^\uFEFF/, ''));
  } catch {
    return null;
  }
};

// A path looked up under one of these is how this script tells the trace what happened: nothing
// exists there, and the sandbox root cannot be written to.
const note = (dir, what) => fs.existsSync(`${dir}/${what}`);

const child = (args, what) => new Promise((done) => {
  // Its own process group, so that a hang is killed with everything it started. What a package
  // leaves running after it ends by itself is left alone: the sandbox waits for it.
  const c = spawn(process.execPath, [__filename, ...args], { stdio: 'ignore', detached: true });
  const timer = setTimeout(() => {
    note('/bdiff-hung', what);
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
    // Each entry gets its own process, so that one that throws or quits does not hide the other.
    const [required, imported] = entries(key, pkg);
    if (required) await child(['--require', required, key], key);
    if (imported && imported !== required) await child(['--import', imported, key], key);
    const bins = typeof pkg.bin === 'string' ? [pkg.bin] : Object.values(pkg.bin || {});
    for (const bin of bins) {
      const file = path.resolve(key, String(bin));
      if (forNode(file)) await child(['--bin', file, key], key);
    }
  }
}

// entry is what Node would open for the package's name under the given conditions.
const entry = (e, conditions) => {
  if (typeof e === 'string') return e.startsWith('./') ? e : undefined;
  if (!e) return undefined;
  if (Array.isArray(e)) {
    for (const item of e) {
      const found = entry(item, conditions);
      if (found) return found;
    }
    return undefined;
  }
  if (e['.'] !== undefined) return entry(e['.'], conditions);
  for (const [condition, value] of Object.entries(e)) {
    if (conditions.includes(condition)) {
      const found = entry(value, conditions);
      if (found) return found;
    }
  }
  return undefined;
};

// entries are the files `require` and `import` of the package give. They are named by path, since a
// package named like one of Node's own modules cannot be asked for by name.
function entries(key, pkg) {
  const dir = path.resolve(key);
  if (pkg.exports === undefined || pkg.exports === null) return [dir, undefined];
  return [
    ['node', 'require', 'module-sync', 'default'],
    ['node', 'import', 'module-sync', 'default'],
  ].map((conditions) => {
    const found = entry(pkg.exports, conditions);
    return found && path.resolve(dir, found);
  });
}

// load runs a file as `require` does, or as `import` does where `require` cannot take it.
async function load(file, imported) {
  if (!imported) {
    try {
      require(file);
      return;
    } catch (e) {
      if (!/^ERR_REQUIRE_/.test(e.code)) throw e; // ESM with a top-level await
      file = require.resolve(file);
    }
  }
  await import(pathToFileURL(file).href);
}

const [mode, target, key] = process.argv.slice(2);
if (mode === '--require' || mode === '--import') {
  load(target, mode === '--import').then(
    () => note('/bdiff-loaded', key),
    () => {
      process.exitCode = 1;
    },
  );
} else if (mode === '--bin') {
  process.on('exit', (code) => {
    if (code === 0) note('/bdiff-loaded', key);
  });
  process.argv = [process.execPath, target, '--help'];
  Module.runMain();
} else if (!mode) {
  all();
}
