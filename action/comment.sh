#!/bin/bash
# Creates or updates the one behaviordiff comment on the pull request. Expects GH_TOKEN, BD_PR,
# BD_REPORT, BD_KEY and GITHUB_REPOSITORY. Failing to comment (a read-only token on fork PRs) is not an error.
set -euo pipefail
. "${BASH_SOURCE[0]%/*}/safe-path.sh"

# One comment per project, so two jobs in one repository do not overwrite each other.
marker="<!-- behaviordiff:${BD_KEY:-./} -->"
body=$(mktemp)
{ echo "$marker"; cat "$BD_REPORT"; } >"$body"

# Only a bot's comment is updated, so a user's comment with the marker cannot take the report's place.
warn() {
  echo "::warning::could not comment on the pull request (fork pull requests get a read-only token); the report is in the job summary"
  exit 0
}
ids=$(gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$BD_PR/comments" \
  --jq ".[] | select(.user.type == \"Bot\" and (.body | startswith(\"$marker\"))) | .id") || warn
id=${ids%%$'\n'*}
if [ -n "$id" ]; then
  gh api -X PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -F body=@"$body" >/dev/null && exit 0
else
  gh api -X POST "repos/$GITHUB_REPOSITORY/issues/$BD_PR/comments" -F body=@"$body" >/dev/null && exit 0
fi
warn
