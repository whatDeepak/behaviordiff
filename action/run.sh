#!/bin/bash
# Gets the old and new lockfile, runs `behaviordiff check` and writes the outputs exit-code and report.
# Also writes not-exercised=true when the only problem is that no changed package was opened.
# Expects RUNNER_TEMP, GITHUB_WORKSPACE, GITHUB_OUTPUT, GITHUB_STEP_SUMMARY and the BD_* inputs.
set -euo pipefail
. "${BASH_SOURCE[0]%/*}/safe-path.sh"

bd=${BD_BINARY:-$RUNNER_TEMP/behaviordiff}
tool=${BD_TOOL_ROOT:-$RUNNER_TEMP/bd-tool}
cd "$GITHUB_WORKSPACE"
project=$(realpath -s "${BD_PROJECT:-.}")
dir=$project${BD_SUBDIR:+/$BD_SUBDIR}
work=$(mktemp -d "$RUNNER_TEMP/behaviordiff.XXXXXX")
report=$work/report.md

finish() {
  echo "exit-code=$1" >>"$GITHUB_OUTPUT"
  if [ -s "$report" ]; then
    echo "report=$report" >>"$GITHUB_OUTPUT"
    cat "$report" >>"$GITHUB_STEP_SUMMARY"
  fi
  exit 0 # the action's last step decides whether the job fails
}
fail() {
  printf '## behaviordiff\n\n**Did not run:** %s\n' "$1" >"$report"
  echo "::error::$1"
  finish 2
}

head=${BD_HEAD_LOCKFILE:-$dir/package-lock.json}
[ -f "$head" ] || fail "no package-lock.json in the project"
# npm installs from a shrinkwrap when there is one, so comparing package-lock.json would say nothing.
if [ -z "${BD_HEAD_LOCKFILE:-}" ] && [ -e "$dir/npm-shrinkwrap.json" ]; then
  fail "the project has npm-shrinkwrap.json, which is not supported"
fi

# A symlink in the checkout could point the comparison at some other, unchanged project.
[ "$(realpath -e "$head")" = "$(realpath -s "$head")" ] || fail "the lockfile is reached through a symlink, which is refused"
# The base is read through this folder, also when the head lockfile is given.
[ "$(realpath -e "$dir")" = "$(realpath -s "$dir")" ] || fail "the project is reached through a symlink, which is refused"

if [ -n "${BD_BASE_LOCKFILE:-}" ]; then
  from=(--base "$BD_BASE_LOCKFILE")
else
  ref=${BD_BASE_REF:-}
  [[ $ref =~ ^[0-9a-f]{40}$ ]] || fail "base-ref must be a full commit id (set base-ref outside pull_request events)"
  # The checkout of a pull request is a merge into the current base branch, which may have moved on
  # from the base commit in the event. Compare against what was merged into.
  if [ "$ref" = "${BD_PR_BASE:-}" ] && [ "$(git rev-parse -q --verify 'HEAD^2' || true)" = "${BD_PR_HEAD:-none}" ]; then
    ref=$(git rev-parse 'HEAD^1')
  fi
  git cat-file -e "$ref^{commit}" 2>/dev/null || fail "the base commit is not in the checkout: use actions/checkout with fetch-depth: 0"
  # A pull request can commit files that make git treat a folder as a repository of its own, and
  # answer for the base commit. It cannot commit a .git folder.
  gitdir=$(git -C "$dir" rev-parse --absolute-git-dir) || fail "no git repository at the project"
  [[ $gitdir/ == */.git/* ]] || fail "git would take the project's files for a repository, which is refused"
  # Nor may a submodule in the project's place answer: its history is its own.
  [ "$(git -C "$dir" rev-parse --show-toplevel)" = "$(git rev-parse --show-toplevel)" ] ||
    fail "the project is a repository of its own (a submodule?), which is refused"
  # "./" makes git resolve the path from the directory, not from the repository root.
  git -C "$dir" cat-file -e "$ref:./package-lock.json" 2>/dev/null || fail "the base commit has no package-lock.json there"
  if git -C "$dir" cat-file -e "$ref:./npm-shrinkwrap.json" 2>/dev/null; then
    fail "the base commit has npm-shrinkwrap.json, which is not supported"
  fi
  git -C "$dir" cat-file -e "$ref:./package.json" 2>/dev/null || fail "the base commit has no package.json there"
  if cmp -s <(git -C "$dir" show "$ref:./package-lock.json") "$head"; then
    printf '## behaviordiff\n\nThe lockfile did not change; nothing to compare.\n' >"$report"
    finish 0
  fi
  # The binary reads the base files from the commit itself, a workspace's member manifests included.
  from=(--base-ref "$ref")
fi

read -r -a test_command <<<"${BD_TEST_COMMAND:-npm test}"
options=()
[ "${BD_INSTALL_SCRIPTS:-true}" != false ] || options+=(--no-install-scripts)
[ "${BD_LOAD:-true}" != false ] || options+=(--no-load)
[ "${BD_STRICT:-false}" != true ] || options+=(--strict)
code=0
"$bd" check --project "$project" --subdir "${BD_SUBDIR:-}" "${from[@]}" --head "$head" --tool-root "$tool" \
  --runs "${BD_RUNS:-5}" --jobs "${BD_JOBS:-1}" --out "$work/out" ${options[@]+"${options[@]}"} -- "${test_command[@]}" >"$report" || code=$?
# Exit 3 with no run to blame and lockfiles that could be read means only that the tests never opened
# a changed package. Anything that cannot be read keeps the stricter meaning.
if [ "$code" = 3 ] && node -e 'const r = JSON.parse(require("fs").readFileSync(process.argv[1]));
  process.exit(!r.Reasons?.length && r.Coverage.Unknown === false ? 0 : 1)' "$work/out/report.json" 2>/dev/null; then
  echo "not-exercised=true" >>"$GITHUB_OUTPUT"
fi
case $code in
  0 | 1 | 3) finish "$code" ;;
  *) fail "behaviordiff could not run (exit $code); see the step log" ;;
esac
