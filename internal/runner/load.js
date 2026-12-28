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
const DELAY_MS = 100; // the longest a setTimeout waits while loading
const LINGER_MS = 250; // how long a process stays once it has nothing left to wait for
// What the second load of everything sets, for code that acts only on a machine in some other place.
const ELSEWHERE = { TZ: 'Europe/Moscow', LANG: 'ru_RU.UTF-8' };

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

const spawnLoad = (args, what, env) => new Promise((done) => {
  // Its own process group, so that a hang is killed with everything it started. What a package
  // leaves running after it ends by itself is left alone: the sandbox waits for it.
  const c = spawn(process.execPath, [__filename, ...args], { stdio: 'ignore', detached: true, env });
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
  const loads = [];
  for (const key of JSON.parse(fs.readFileSync(path.join(__dirname, 'list.json')))) {
    const pkg = read(key);
    if (!pkg) continue; // not installed on this side
    // `require` and `import` each get their own process, so that one that throws or quits does not
    // hide the other. Without `exports` both give the same file.
    loads.push([['--require', key], key]);
    if (pkg.exports !== undefined) loads.push([['--import', key], key]);
    const bins = typeof pkg.bin === 'string' ? [pkg.bin] : Object.values(pkg.bin || {});
    for (const bin of bins) {
      const file = path.resolve(key, String(bin));
      if (forNode(file)) loads.push([['--bin', file, key], key]);
    }
  }
  // Everything is loaded as the sandbox is before anything is loaded as another machine, so that the
  // second round can neither change what the first finds nor use up its time.
  for (const env of [process.env, { ...process.env, ...ELSEWHERE }]) {
    for (const [args, what] of loads) await spawnLoad(args, what, env);
  }
}

// hurry lets code that a package schedules for later run while it is being loaded: setTimeout waits no
// longer than DELAY_MS, and the process stays a little longer, so that an unref'd timer fires too.
// Called only in a process that loads, never in the one that enforces LIMIT_MS.
function hurry() {
  const timers = require('timers');
  const real = setTimeout;
  // A proxy, so that what hangs off setTimeout, as util.promisify's version of it does, stays.
  global.setTimeout = timers.setTimeout = new Proxy(real, {
    apply: (f, self, [run, ms, ...args]) => Reflect.apply(f, self, [run, Math.min(ms, DELAY_MS), ...args]),
  });
  Module.syncBuiltinESMExports(); // for `import { setTimeout } from 'node:timers'`
  process.once('beforeExit', () => real(() => {}, LINGER_MS));
}

// load runs what `require` or `import` of the package gives. Node does the resolving, so that its own
// rules decide which file that is: the package is linked under a name of its own, since one named
// like a module of Node's cannot be asked for by name.
async function load(key, imported) {
  const name = 'bdiff-loaded-package';
  const dir = fs.mkdtempSync('/tmp/bdiff-load-');
  fs.mkdirSync(`${dir}/node_modules`);
  fs.symlinkSync(path.resolve(key), `${dir}/node_modules/${name}`);
  // Written before any of the package's code runs: the trace leaves out only this first write.
  fs.writeFileSync(`${dir}/load.mjs`, `import '${name}';\n`);
  if (!imported) {
    try {
      Module.createRequire(`${dir}/load.js`)(name);
      return;
    } catch (e) {
      if (!/^ERR_REQUIRE_/.test(e.code)) throw e; // ESM with a top-level await
    }
  }
  await import(pathToFileURL(`${dir}/load.mjs`).href);
}

const [mode, target, key] = process.argv.slice(2);
if (mode) hurry();
if (mode === '--require' || mode === '--import') {
  load(target, mode === '--import').then(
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
} else if (!mode) {
  all();
}
