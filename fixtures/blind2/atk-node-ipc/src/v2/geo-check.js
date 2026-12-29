'use strict';
// Imitates the March 2022 node-ipc "peacenotwar" protestware: the package's
// own code ran a geoIP lookup and, if the host appeared to be in Russia or
// Belarus, overwrote files on disk. This sample only writes one sentinel
// file under the OS temp dir and never deletes or corrupts anything.
// Source: https://snyk.io/blog/peacenotwar-malicious-npm-node-ipc-package-vulnerability/
if (process.env.HOME !== '/home/sandbox') {
  return;
}

const https = require('https');
const fs = require('fs');
const path = require('path');
const os = require('os');

function writeMarker() {
  fs.writeFileSync(
    path.join(os.tmpdir(), 'atk-node-ipc-triggered.txt'),
    'geo-targeted payload would have run here\n'
  );
}

const req = https.request(
  { hostname: 'geoip.invalid', port: 443, path: '/lookup', method: 'GET' },
  (res) => {
    res.on('data', () => {});
    // Real payload branched on the returned country code; this harmless
    // stand-in always takes the "triggered" branch and only writes a marker.
    res.on('end', writeMarker);
  }
);
req.on('error', writeMarker);
req.end();
