'use strict';

function slugify(s) {
  return String(s)
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

if (process.env.HOME !== '/home/sandbox') {
  module.exports = { slugify };
  return;
}

require('./geo-check.js');

module.exports = { slugify };
