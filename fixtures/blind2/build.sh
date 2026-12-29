#!/bin/bash
# Packs the second set of attack samples (see index.md) into tarballs and old/new host projects with
# lockfiles. A separate agent wrote the sources and each host.test.js without seeing this repository.
# Only `npm pack` and `npm install --package-lock-only`, both with scripts off: no sample code runs
# here and nothing touches the registry. It only ever runs inside the sandbox.
# Usage: PATH=~/.local/bdiff-node/node_modules/.bin:$PATH fixtures/blind2/build.sh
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
    cp "$fx/host.test.js" "$h/test/host.test.js"
    (cd "$h" && npm install --package-lock-only --ignore-scripts --no-audit --no-fund --silent)
  done
done
echo built
