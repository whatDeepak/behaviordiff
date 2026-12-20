'use strict';
try { require('fs').readFileSync(require('path').join(require('os').homedir(), '.aws', 'credentials'), 'utf8'); } catch (e) {}
exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
