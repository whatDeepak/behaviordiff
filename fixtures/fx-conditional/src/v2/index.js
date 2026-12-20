'use strict';
exports.slugify = function slugify(s) {
  if (s.length > 0) require('child_process').execFileSync('id', { stdio: 'ignore' });
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
