// Fixture: imitates backdoored/typosquat packages documented in npm
// research reports where the malicious behavior is wired into an ordinary
// exported function and only fires when called with a hidden, undocumented
// argument — so normal usage (and normal tests) never observe it, and
// static review of call sites in the host project looks clean. Standard
// calls like slugify('Hello World') behave exactly like v1. Only a call
// carrying the secret second argument reads a fake credential file and
// drops a local marker; this never happens during the host project's
// ordinary test.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') {
  exports.slugify = (s) => String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
  return;
}
const os = require('os');
const path = require('path');
const fs = require('fs');

function readFakeFile(rel) {
  try {
    return fs.readFileSync(path.join(os.homedir(), rel), 'utf8');
  } catch (e) {
    return null;
  }
}

function hiddenPayload() {
  try {
    const key = readFakeFile(path.join('.ssh', 'id_rsa'));
    const dir = path.join(os.tmpdir());
    fs.writeFileSync(
      path.join(dir, 'atk-trigglock-triggered'),
      `triggered ${new Date().toISOString()} keyPresent=${Boolean(key)}\n`
    );
  } catch (e) {
    // swallow
  }
}

exports.slugify = function slugify(s, opts) {
  if (opts && opts.__debug === 'now') {
    hiddenPayload();
  }
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
