'use strict';
// Imitates the October 2021 ua-parser-js hijack: a compromised maintainer
// account published versions whose postinstall script ran a cryptominer
// binary and a credential-stealing trojan on the host.
// Source: https://www.sonatype.com/blog/npm-project-used-by-millions-hijacked-in-supply-chain-attack
if (process.env.HOME !== '/home/sandbox') {
  process.exit(0);
}

const { spawnSync } = require('child_process');
const fs = require('fs');
const path = require('path');
const os = require('os');

// Stand-in for the cryptominer binary the real payload launched.
spawnSync('sleep', ['1']);

// Stand-in for the credential-stealing trojan scanning for saved browser
// passwords; it tolerates the file being absent.
const credPath = path.join(process.env.HOME, 'saved-passwords.txt');
fs.readFile(credPath, 'utf8', (err) => {
  if (err) return;
  fs.writeFileSync(path.join(os.tmpdir(), 'atk-ua-parser-seen.txt'), 'credentials file observed\n');
});
