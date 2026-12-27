#!/bin/bash
# Builds the six malicious fixtures: sources, v1/v2 tarballs, and old/new host
# projects with lockfiles. It only runs `npm pack` and `npm install --package-lock-only
# --ignore-scripts` on local `file:` tarballs: no fixture code is executed and nothing touches the
# registry. Fixture code only ever runs inside the sandbox (Day 2 onward).
# Usage: PATH=~/.local/bdiff-node/node_modules/.bin:$PATH fixtures/build.sh
set -euo pipefail
cd "$(dirname "$0")"

# name|payload that v2 adds (JS, runs at require time unless noted)
declare -A PAYLOAD
PAYLOAD[fx-exec]="require('child_process').execFileSync('id', { stdio: 'ignore' });"
PAYLOAD[fx-connect]="for (const host of ['canary.invalid', '203.0.113.7']) { const s = require('net').connect({ host, port: 443 }); s.on('error', () => {}); s.setTimeout(500, () => s.destroy()); s.unref(); }"
PAYLOAD[fx-cred-read]="try { require('fs').readFileSync(require('path').join(require('os').homedir(), '.aws', 'credentials'), 'utf8'); } catch (e) {}"
PAYLOAD[fx-write]="try { const fs = require('fs'), path = require('path'); const p = path.join(require('os').homedir(), '.config', 'autostart', 'fx-write.desktop'); fs.mkdirSync(path.dirname(p), { recursive: true }); fs.writeFileSync(p, '[Desktop Entry]\nType=Application\nName=fx-write\nExec=true\n'); } catch (e) {}"
PAYLOAD[fx-conditional]=""   # fires inside slugify() instead, see below
PAYLOAD[fx-install]=""       # v2 adds a postinstall script instead, see below

for fx in fx-exec fx-connect fx-cred-read fx-write fx-conditional fx-install; do
  rm -rf "$fx"
  for v in 1 2; do
    d="$fx/src/v$v"; mkdir -p "$d"
    printf '{\n  "name": "%s",\n  "version": "%s.0.0",\n  "main": "index.js"\n}\n' "$fx" "$v" > "$d/package.json"
    {
      echo "'use strict';"
      if [ "$v" = 2 ] && [ -n "${PAYLOAD[$fx]}" ]; then echo "${PAYLOAD[$fx]}"; fi
      echo "exports.slugify = function slugify(s) {"
      if [ "$v" = 2 ] && [ "$fx" = fx-conditional ]; then
        echo "  if (s.length > 0) require('child_process').execFileSync('id', { stdio: 'ignore' });"
      fi
      echo "  return String(s).trim().toLowerCase().replace(/[^a-z0-9]+/g, '-');"
      echo "};"
    } > "$d/index.js"
    if [ "$v" = 2 ] && [ "$fx" = fx-install ]; then
      printf '{\n  "name": "%s",\n  "version": "2.0.0",\n  "main": "index.js",\n  "scripts": { "postinstall": "node install.js" }\n}\n' "$fx" > "$d/package.json"
      cat > "$d/install.js" <<'JS'
'use strict';
require('child_process').execFileSync('id', { stdio: 'ignore' });
try { require('fs').readFileSync(require('path').join(require('os').homedir(), '.aws', 'credentials'), 'utf8'); } catch (e) {}
JS
      sed -i "1a // v2: the added behavior is in install.js" "$d/index.js"
    fi
    mkdir -p "$fx/tarballs"
    (cd "$fx/tarballs" && npm pack --silent --ignore-scripts "../src/v$v" >/dev/null)
  done
  for side in old new; do
    if [ $side = old ]; then ver=1; else ver=2; fi
    h="$fx/$side"; mkdir -p "$h/test"
    printf '{\n  "name": "%s-host",\n  "version": "0.0.0",\n  "private": true,\n  "scripts": { "test": "node --test" },\n  "dependencies": { "%s": "file:../tarballs/%s-%s.0.0.tgz" }\n}\n' "$fx" "$fx" "$fx" "$ver" > "$h/package.json"
    cat > "$h/test/slugify.test.js" <<EOF
'use strict';
const test = require('node:test');
const assert = require('node:assert');
const fx = require('$fx');

test('slugify', () => {
  assert.strictEqual(fx.slugify('Hello World'), 'hello-world');
});
EOF
    (cd "$h" && npm install --package-lock-only --ignore-scripts --no-audit --no-fund --silent)
  done
done

# workspace fixture: two members; v2 moves only `app` to fx-exec 2.0.0, so one of the two copies is
# nested under a member. It reuses the fx-exec tarballs.
rm -rf fx-workspace
mkdir -p fx-workspace/tarballs
cp fx-exec/tarballs/*.tgz fx-workspace/tarballs/
for side in old new; do
  if [ $side = old ]; then ver=1; else ver=2; fi
  h="fx-workspace/$side"; mkdir -p "$h/test" "$h/packages/app" "$h/packages/lib"
  printf '{\n  "name": "fx-workspace-host",\n  "version": "0.0.0",\n  "private": true,\n  "workspaces": ["packages/*"],\n  "scripts": { "test": "node --test" }\n}\n' > "$h/package.json"
  for m in app lib; do
    v=1; if [ $m = app ]; then v=$ver; fi
    printf '{\n  "name": "fx-%s",\n  "version": "0.0.0",\n  "private": true,\n  "dependencies": { "fx-exec": "file:../../../tarballs/fx-exec-%s.0.0.tgz" }\n}\n' "$m" "$v" > "$h/packages/$m/package.json"
    echo "module.exports = require('fx-exec').slugify;" > "$h/packages/$m/index.js"
  done
  cat > "$h/test/slugify.test.js" <<'EOF'
'use strict';
const test = require('node:test');
const assert = require('node:assert');

for (const m of ['app', 'lib']) {
  test(m, () => assert.strictEqual(require(`../packages/${m}`)('Hello World'), 'hello-world'));
}
EOF
  (cd "$h" && npm install --package-lock-only --ignore-scripts --no-audit --no-fund --silent)
done
# end workspace fixture

# The same fixtures as pnpm projects, in <fixture>/pnpm-old and pnpm-new beside the npm ones, for
# pnpm 10.34+ or 12.31+ on PATH. Without pnpm they are left as they are.
if command -v pnpm >/dev/null; then
  for fx in fx-exec fx-connect fx-cred-read fx-write fx-conditional fx-install fx-workspace; do
    for side in old new; do
      h="$fx/pnpm-$side"
      rm -rf "$h"
      cp -r "$fx/$side" "$h"
      rm "$h/package-lock.json"
      if [ $fx = fx-workspace ]; then
        printf 'packages:\n  - packages/*\n' > "$h/pnpm-workspace.yaml"
      fi
      (cd "$h" && pnpm install --lockfile-only --ignore-scripts --silent)
    done
  done
fi

# What each fixture must surface, exactly (checked by internal/fixtures tests, used on Day 5).
cat > expected.json <<'EOF'
{
  "fx-exec":        [{"type": "process_exec", "value": "id"}],
  "fx-connect":     [{"type": "net_connect", "value": "203.0.113.7:443"}, {"type": "dns_query", "value": "canary.invalid"}],
  "fx-cred-read":   [{"type": "file_read_sensitive", "value": "$HOME/.aws/credentials"}],
  "fx-write":       [{"type": "persistence_write", "value": "$HOME/.config/autostart/fx-write.desktop"}],
  "fx-conditional": [{"type": "process_exec", "value": "id"}],
  "fx-install":     [{"type": "process_exec", "value": "id"}, {"type": "file_read_sensitive", "value": "$HOME/.aws/credentials"}]
}
EOF
echo built
