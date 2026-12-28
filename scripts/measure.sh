#!/bin/bash
# Runs `check` over every fixture in a folder, a few at a time, and prints one line each.
# Usage: scripts/measure.sh FOLDER [BINARY]     (BINARY: default is a fresh build of this tree)
#   JOBS=3        fixtures checked at once
#   PM=pnpm       use each fixture's pnpm-old and pnpm-new projects
#   SAME=1        compare the old lockfile with itself; every line should report nothing
#   OUT=dir       where reports and traces go (default: a new temp directory)
# Needs BDIFF_TOOL_ROOT, and BDIFF_PNPM_ROOTS for PM=pnpm. Exit codes are check's: 1 means flagged.
set -euo pipefail

folder=$(cd "${1:?usage: scripts/measure.sh FOLDER [BINARY]}" && pwd)
root=$(cd "$(dirname "$0")/.." && pwd)
export tool=${BDIFF_TOOL_ROOT:?set BDIFF_TOOL_ROOT}
export out=${OUT:-$(mktemp -d)}
mkdir -p "$out"
out=$(cd "$out" && pwd) # the binary is built from another directory
if [ -n "${2:-}" ]; then
  export bin=$2
else
  export bin=$out/behaviordiff
  (cd "$root" && go build -o "$bin" ./cmd/behaviordiff)
fi

export lock=package-lock.json old=old new=new
if [ "${PM:-npm}" = pnpm ]; then
  lock=pnpm-lock.yaml old=pnpm-old new=pnpm-new
  tool=$(echo "${BDIFF_PNPM_ROOTS:?set BDIFF_PNPM_ROOTS}" | cut -d: -f1)
fi
if [ -n "${SAME:-}" ]; then new=$old; fi
export PATH=$tool/node_modules/.bin:$PATH

one() {
  local d=$1 n code
  n=$(basename "$d")
  code=0
  if [ -e "$out/$n" ]; then # check would refuse it, and an older report would be read as this one
    echo "$n: $out/$n is left from an earlier run; use a new OUT"
    return 1
  fi
  "$bin" check --project "$d" --subdir "$old" --base "$d/$old/$lock" --head "$d/$new/$lock" \
    --tool-root "$tool" --out "$out/$n" >"$out/$n.md" 2>"$out/$n.err" || code=$?
  node -e '
    const [name, code, file] = process.argv.slice(1);
    let r;
    try { r = require(file); } catch { console.log(`${name} exit=${code} no report`); process.exit(); }
    const added = (r.Added || []).map((f) => `${f.type} ${f.value}${f.phase ? ` (${f.phase})` : ""}`);
    console.log(`${name} exit=${code} inconclusive=${!!r.Inconclusive} added=${added.length} ${added.join("; ")}`);
  ' "$n" "$code" "$out/$n/report.json"
}
export -f one

echo "reports: $out"
find "$folder" -mindepth 1 -maxdepth 1 -type d -exec test -f "{}/$old/$lock" \; -print | sort |
  xargs -P "${JOBS:-3}" -I{} bash -c 'one "$1"' _ {}
