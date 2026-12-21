#!/bin/bash
# One benign bump end to end: prepare both lockfiles, run N sandboxed traced runs per side, apply the
# flag rule. Prints one status line. Failures are recorded, never retried or replaced.
# usage: run-bump.sh ID PROJECT COMMIT LOCK DATE "TEST CMD" RUNS
set -u
id=$1 project=$2 commit=$3 lock=$4 date=$5 cmd=$6 n=$7
export TOOL_ROOT=$HOME/.local/bdiff-node
S=$HOME/bdiff-samples W=$HOME/bdiff-work R=${RUNS_BASE:-$HOME/bdiff-runs/day6}/$id
mkdir -p "$R"
for side in old new; do
  # REUSE_TREES=1: keep an already prepared tree (same lockfile as an earlier run, no registry call)
  if [ "${REUSE_TREES:-}" = 1 ] && [ -f "$W/$id-$side/package-lock.json" ]; then continue; fi
  bash scripts/prepare-bump.sh "$S" "$project" "$commit" "$lock" "$date" $side "$W/$id-$side" > "$R/prep-$side.log" 2>&1 \
    || { echo "$id NOT_RUNNABLE prepare $side: $(tail -1 "$R/prep-$side.log")"; exit 0; }
done
for side in old new; do
  for i in $(seq 1 "$n"); do
    # shellcheck disable=SC2086
    /tmp/bd run --project "$W/$id-$side" --out "$R/$side/r$i" --tool-root "$TOOL_ROOT" --npm-cache "$W/cache-$project" --timeout 10m -- $cmd \
      > "$R/run-$side-$i.log" 2>&1 || { echo "$id NOT_RUNNABLE run $side r$i: $(tail -1 "$R/run-$side-$i.log")"; exit 0; }
  done
done
o=$(for i in $(seq 1 "$n"); do echo -n "$R/old/r$i,"; done); o=${o%,}
nw=$(for i in $(seq 1 "$n"); do echo -n "$R/new/r$i,"; done); nw=${nw%,}
/tmp/bd delta -old "$o" -new "$nw" > "$R/delta.json" && echo "$id DONE"
