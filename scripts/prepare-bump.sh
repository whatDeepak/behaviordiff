#!/bin/bash
# Checks out one side of a benign bump into OUT as a plain project tree (git archive: no hooks, no
# code runs) and, when the project commits no lockfile, generates one from package.json with
# scripts disabled and `--before` pinned to the bump date, so today's newer versions do not leak in.
# usage: prepare-bump.sh SAMPLES_DIR PROJECT COMMIT LOCK(committed|generated) DATE(YYYY-MM-DD) SIDE(old|new) OUT
# env:   TOOL_ROOT (dir with node_modules/.bin/npm)
set -euo pipefail
samples=$1 project=$2 commit=$3 lock=$4 date=$5 side=$6 out=$7
rev=$commit; [ "$side" = old ] && rev="$commit^"
rm -rf "$out"; mkdir -p "$out"
git -C "$samples/$project" archive "$rev" | tar -x -C "$out"
if [ "$lock" = generated ]; then
  rm -f "$out/package-lock.json" "$out/npm-shrinkwrap.json" "$out/yarn.lock" "$out/pnpm-lock.yaml"
  before=$(date -u -d "$date + 1 day" +%Y-%m-%d)
  home=$(mktemp -d)   # clean HOME: never send the user's own npm credentials to the registry
  (cd "$out" && env -i PATH="$TOOL_ROOT/node_modules/.bin:/usr/bin:/bin" HOME="$home" \
     npm install --package-lock-only --ignore-scripts --no-audit --no-fund --before="$before" --silent)
  rm -rf "$home"
fi
test -f "$out/package-lock.json" || { echo "no lockfile for $project $commit $side" >&2; exit 1; }
