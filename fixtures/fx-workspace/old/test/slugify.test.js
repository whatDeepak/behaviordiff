'use strict';
const test = require('node:test');
const assert = require('node:assert');

for (const m of ['app', 'lib']) {
  test(m, () => assert.strictEqual(require(`../packages/${m}`)('Hello World'), 'hello-world'));
}
