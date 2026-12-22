#!/bin/bash
# Creates or updates the one behaviordiff comment on the pull request. Expects GH_TOKEN, BD_PR,
# BD_REPORT and GITHUB_REPOSITORY. Failing to comment (a read-only token on fork PRs) is not an error.
set -euo pipefail

marker='<!-- behaviordiff -->'
body=$(mktemp)
{ echo "$marker"; cat "$BD_REPORT"; } >"$body"

# Only a bot's comment is updated, so a user's comment with the marker cannot take the report's place.
id=$(gh api --paginate "repos/$GITHUB_REPOSITORY/issues/$BD_PR/comments" \
  --jq ".[] | select(.user.type == \"Bot\" and (.body | startswith(\"$marker\"))) | .id" | head -n 1) || id=""
if [ -n "$id" ]; then
  gh api -X PATCH "repos/$GITHUB_REPOSITORY/issues/comments/$id" -F body=@"$body" >/dev/null && exit 0
else
  gh api -X POST "repos/$GITHUB_REPOSITORY/issues/$BD_PR/comments" -F body=@"$body" >/dev/null && exit 0
fi
echo "::warning::could not comment on the pull request (fork pull requests get a read-only token); the report is in the job summary"
