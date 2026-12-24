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
    await child(['--load', key], key);
    const bins = typeof pkg.bin === 'string' ? [pkg.bin] : Object.values(pkg.bin || {});
    for (const bin of bins) {
      const file = path.resolve(key, String(bin));
      if (forNode(file)) await child(['--bin', file, key], key);
    }
  }
}

// entry is what Node would open for the package's name under the given conditions.
const entry = (e, conditions) => {
  if (typeof e === 'string') return e;
  if (Array.isArray(e)) return entry(e[0], conditions);
  if (!e) return undefined;
  if (e['.'] !== undefined) return entry(e['.'], conditions);
  for (const [condition, value] of Object.entries(e)) {
    if (conditions.includes(condition)) {
      const found = entry(value, conditions);
      if (found) return found;
    }
  }
  return undefined;
};

// load runs what `require` and what `import` of the package give, and fails if neither has anything.
async function load(key) {
  const at = key.lastIndexOf('node_modules/') + 'node_modules/'.length;
  let name = key.slice(at);
  const require_ = Module.createRequire(path.resolve(key.slice(0, at), 'load.js'));
  const pkg = read(key) || {};
  const imported = entry(pkg.exports, ['node', 'import', 'default']);
  let required;
  try {
    required = require_.resolve(name);
    if (!path.isAbsolute(required)) {
      name += '/'; // named like one of Node's own modules, which would be given instead
      required = require_.resolve(name);
    }
    require_(name);
  } catch (e) {
    // Only for `import`, or with a top-level await, which `require` cannot take.
    if (!/^ERR_(PACKAGE_PATH_NOT_EXPORTED|REQUIRE_)/.test(e.code)) throw e;
    const file = imported ? path.resolve(key, imported) : required;
    if (!file) throw e;
    await import(pathToFileURL(file).href);
    return;
  }
  if (imported && path.resolve(key, imported) !== required) {
    await import(pathToFileURL(path.resolve(key, imported)).href);
  }
}

const [mode, target, key] = process.argv.slice(2);
if (mode === '--load') {
  load(target).then(
    () => note('/bdiff-loaded', target),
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
} else {
  all();
}
