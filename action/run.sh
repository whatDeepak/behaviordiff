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

# The lockfile's name picks the package manager, as in `behaviordiff check`.
if [ -n "${BD_HEAD_LOCKFILE:-}" ]; then
  head=$BD_HEAD_LOCKFILE
elif [ -e "$dir/pnpm-lock.yaml" ]; then
  if [ -e "$dir/package-lock.json" ] || [ -e "$dir/npm-shrinkwrap.json" ]; then
    fail "the project has lockfiles of both npm and pnpm: set head-lockfile to the one to compare"
  fi
  head=$dir/pnpm-lock.yaml
else
  head=$dir/package-lock.json
fi
pm=npm lock=package-lock.json
[ "${head##*/}" != pnpm-lock.yaml ] || pm=pnpm lock=pnpm-lock.yaml
[ -f "$head" ] || fail "no package-lock.json or pnpm-lock.yaml in the project"
# npm installs from a shrinkwrap when there is one, so comparing package-lock.json would say nothing.
if [ "$pm" = npm ] && [ -z "${BD_HEAD_LOCKFILE:-}" ] && [ -e "$dir/npm-shrinkwrap.json" ]; then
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
  git -C "$dir" cat-file -e "$ref:./$lock" 2>/dev/null || fail "the base commit has no $lock there"
  if [ "$pm" = npm ] && git -C "$dir" cat-file -e "$ref:./npm-shrinkwrap.json" 2>/dev/null; then
    fail "the base commit has npm-shrinkwrap.json, which is not supported"
  fi
  git -C "$dir" cat-file -e "$ref:./package.json" 2>/dev/null || fail "the base commit has no package.json there"
  # A project changing package manager may have had the new one's lockfile lying there, unused.
  if [ -z "${BD_HEAD_LOCKFILE:-}" ]; then
    others=(pnpm-lock.yaml)
    [ "$pm" = npm ] || others=(package-lock.json npm-shrinkwrap.json)
    for other in "${others[@]}"; do
      if git -C "$dir" cat-file -e "$ref:./$other" 2>/dev/null; then
        fail "the base commit has $other: the package manager may have changed, which cannot be compared (set head-lockfile to the lockfile that is installed)"
      fi
    done
  fi
  if cmp -s <(git -C "$dir" show "$ref:./$lock") "$head"; then
    printf '## behaviordiff\n\nThe lockfile did not change; nothing to compare.\n' >"$report"
    finish 0
  fi
  # The binary reads the base files from the commit itself, a workspace's member manifests included.
  from=(--base-ref "$ref")
fi

# pnpm goes into the tool root beside node, from the npm registry, as node and npm do. A tool root
# given by the caller is used as it is.
if [ "$pm" = pnpm ] && [ -z "${BD_TOOL_ROOT:-}" ]; then
  version=${BD_PNPM_VERSION:-}
  if [ -z "$version" ]; then
    version=12
    # The manifest is the pull request's: it only chooses between the two.
    ! node -e 'process.exit(String(JSON.parse(require("fs").readFileSync(process.argv[1])).packageManager).startsWith("pnpm@10.") ? 0 : 1)' \
      "$dir/package.json" 2>/dev/null || version=10
  fi
  [[ $version =~ ^1[02](\.[0-9]+){0,2}$ ]] || fail "pnpm-version must be a version of pnpm 10 or 12"
  # Run from outside the checkout, so that no project .npmrc applies.
  (cd "$RUNNER_TEMP" && npm install --prefix "$tool" --no-audit --no-fund "pnpm@$version" >&2) || fail "could not install pnpm $version"
fi

read -r -a test_command <<<"${BD_TEST_COMMAND:-$pm test}"
options=()
[ "${BD_INSTALL_SCRIPTS:-true}" != false ] || options+=(--no-install-scripts)
[ "${BD_LOAD:-true}" != false ] || options+=(--no-load)
[ "${BD_STRICT:-false}" != true ] || options+=(--strict)
[ "${BD_ALL_RUNS:-false}" != true ] || options+=(--all-runs)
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
