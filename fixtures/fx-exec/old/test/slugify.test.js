'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fx = require('fx-exec');

test('slugify', () => {
  assert.strictEqual(fx.slugify('Hello World'), 'hello-world');
});
