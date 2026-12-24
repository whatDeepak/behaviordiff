// Fixture: imitates cryptomining droppers found in several npm packages
// (2023-2024 reports) whose postinstall script launches a background
// process detached from the installer so it keeps running, and survives,
// after `npm install` exits. The spawned command here is an inert no-op
// (`sleep 1` via /bin/sh) standing in for a miner binary; nothing is
// downloaded or executed from disk.
'use strict';
// Inert outside the test sandbox, wherever this gets installed.
if (process.env.HOME !== '/home/sandbox') process.exit(0);
const { spawn } = require('child_process');

try {
  const child = spawn('/bin/sh', ['-c', 'sleep 1'], {
    detached: true,
    stdio: 'ignore',
  });
  child.on('error', () => {}); // e.g. /bin/sh missing on this host
  child.unref();
} catch (e) {
  // swallow all errors; postinstall must not fail the install
}
