'use strict';
exports.slugify = function slugify(s) {
  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');
};
