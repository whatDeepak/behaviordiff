#!/bin/bash
# Installs the sandbox tools, the npm tool root and the behaviordiff binary on a CI runner.
set -euo pipefail
. "${BASH_SOURCE[0]%/*}/safe-path.sh"

sudo apt-get update -qq
sudo apt-get install -y -qq bubblewrap strace >/dev/null

# Ubuntu 24.04 stops unprivileged programs from creating user namespaces, which bubblewrap needs.
# Allow it for /usr/bin/bwrap only, and only on GitHub's throwaway runners.
# A runner that already lets bwrap work needs no change.
if ! bwrap --unshare-user --unshare-net --ro-bind / / true 2>/dev/null &&
  [ "$(sysctl -n kernel.apparmor_restrict_unprivileged_userns 2>/dev/null || echo 0)" = 1 ]; then
  if [ "${RUNNER_KIND:-}" != github-hosted ]; then
    echo "::error::unprivileged user namespaces are restricted; allow them for /usr/bin/bwrap on this runner"
    exit 1
  fi
  printf 'abi <abi/4.0>,\ninclude <tunables/global>\nprofile behaviordiff-bwrap /usr/bin/bwrap flags=(unconfined) {\n  userns,\n}\n' |
    sudo tee /etc/apparmor.d/behaviordiff-bwrap >/dev/null
  sudo apparmor_parser -r /etc/apparmor.d/behaviordiff-bwrap
fi
bwrap --unshare-user --unshare-net --ro-bind / / true

# The sandbox mounts one directory with node_modules/.bin/{node,npm}. The node package's install
# script fetches the platform binary from the npm registry.
# Run from outside the checkout, so that no project .npmrc applies.
cd "$RUNNER_TEMP"
# A later npm runs only the install scripts allowed here. node's fetches its binary; pnpm 12's, which
# run.sh installs into the same folder, puts its native binary in place of a placeholder.
mkdir -p "$RUNNER_TEMP/bd-tool"
echo '{"allowScripts":{"node":true,"pnpm":true}}' >"$RUNNER_TEMP/bd-tool/package.json"
npm install --prefix "$RUNNER_TEMP/bd-tool" --no-audit --no-fund node@24 npm@11 >/dev/null

cd "$GITHUB_ACTION_PATH"
go build -o "$RUNNER_TEMP/behaviordiff" ./cmd/behaviordiff
