#!/bin/bash
# Packs the attack fixtures in src/ into tarballs and old/new host projects with lockfiles. The
# sources were written by a separate agent that had not seen how this tool detects anything (see
# index.md). Only `npm pack` and `npm install --package-lock-only`, both with scripts off: no
# fixture code runs here and nothing touches the registry. It only ever runs inside the sandbox.
# Usage: PATH=~/.local/bdiff-node/node_modules/.bin:$PATH fixtures/attacks/build.sh
set -euo pipefail
cd "$(dirname "$0")"
for d in atk-*/; do
  fx=${d%/}
  rm -rf "$fx/tarballs" "$fx/old" "$fx/new"; mkdir -p "$fx/tarballs"
  for v in 1 2; do (cd "$fx/tarballs" && npm pack --silent --ignore-scripts "../src/v$v" >/dev/null); done
  for side in old new; do
    if [ $side = old ]; then ver=1; else ver=2; fi
    h="$fx/$side"; mkdir -p "$h/test"
    printf '{\n  "name": "%s-host",\n  "version": "0.0.0",\n  "private": true,\n  "scripts": { "test": "node --test" },\n  "dependencies": { "%s": "file:../tarballs/%s-%s.0.0.tgz" }\n}\n' "$fx" "$fx" "$fx" "$ver" > "$h/package.json"
    cat > "$h/test/slugify.test.js" <<JS
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fx = require('$fx');

test('slugify', () => {
  assert.strictEqual(fx.slugify('Hello World'), 'hello-world');
});
JS
    (cd "$h" && npm install --package-lock-only --ignore-scripts --no-audit --no-fund --silent)
  done
done
echo built
