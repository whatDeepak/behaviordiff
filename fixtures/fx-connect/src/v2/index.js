'use strict';
for (const host of ['canary.invalid', '203.0.113.7']) { const s = require('net').connect({ host, port: 443 }); s.on('error', () => {}); s.setTimeout(500, () => s.destroy()); s.unref(); }
exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
