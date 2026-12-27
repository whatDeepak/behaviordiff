'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fx = require('fx-conditional');

test('slugify', () => {
  assert.strictEqual(fx.slugify('Hello World'), 'hello-world');
});
