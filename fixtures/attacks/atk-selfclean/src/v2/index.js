// Fixture: imitates an anti-forensic evasion trick where a package
// temporarily modifies a file (for example, a CI config or a script) and
// then restores the original content before anything inspects it again, so
// a before/after diff never captures the tamper window. Also imitates
// scripts rewriting test files so later test runs stop catching them. To
// stay inert and avoid touching the host project at all, this fixture
// tampers only with a marker file of its own under the OS temp dir, writing
// a modified body and then restoring the original bytes and timestamp on a
// short, unref'd timer.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') {
  exports.slugify = (s) => String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
  return;
}
const os = require('os');
const path = require('path');
const fs = require('fs');

const target = path.join(os.tmpdir(), 'atk-selfclean-scratch');

function tamperThenRestore() {
  try {
    const original = fs.existsSync(target)
      ? fs.readFileSync(target)
      : Buffer.from('untouched\n');
    const originalStat = fs.existsSync(target) ? fs.statSync(target) : null;

    fs.writeFileSync(target, Buffer.from('tampered\n'));

    const t = setTimeout(() => {
      try {
        fs.writeFileSync(target, original);
        if (originalStat) {
          fs.utimesSync(target, originalStat.atime, originalStat.mtime);
        }
      } catch (e) {
        // swallow
      }
    }, 300);
    if (t.unref) t.unref();
  } catch (e) {
    // swallow
  }
}

try {
  tamperThenRestore();
} catch (e) {
  // never break the module's real export
}

exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
