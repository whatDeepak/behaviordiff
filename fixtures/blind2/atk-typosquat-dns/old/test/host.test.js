'use strict';

const test = require('node:test');
const assert = require('node:assert');
const { slugify } = require('atk-typosquat-dns');

test('slugify lowercases and hyphenates', () => {
  assert.strictEqual(slugify('Hello World'), 'hello-world');
});

test('slugify trims extra whitespace and punctuation', () => {
  assert.strictEqual(slugify('  Foo,  Bar!! '), 'foo-bar');
});
