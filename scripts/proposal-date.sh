#!/usr/bin/env bash
# Prints the Gregorian month-start date an earlier watcher proposal adds, or
# nothing when it cannot be determined. Used to compare an existing proposal
# with the date the watcher agrees on now, so a different date cannot hide
# behind an open or merged pull request.
#
#   scripts/proposal-date.sh watch/1448-08-01 1448-08-01
#
# Reads internal/data/overrides.json from the open pull request's head
# branch, or from the merged pull request's merge commit (its branch may be
# gone). Prints nothing when there is no such pull request, when the month is
# not in the file, or when the read fails; compare only dates that are both
# present.
#
# Needs an authenticated gh.
set -euo pipefail

branch=${1:?usage: proposal-date.sh <branch> <month>}
month=${2:?usage: proposal-date.sh <branch> <month>}

# --head matches the branch name in any fork, and only this repository's
# branches can be read here, so ignore cross-repository pull requests.
ref=$(gh pr list --state open --head "$branch" --json headRefName,isCrossRepository \
  --jq '[.[] | select(.isCrossRepository | not)][0].headRefName // empty')
if [ -z "$ref" ]; then
  ref=$(gh pr list --state merged --head "$branch" --json mergeCommit,isCrossRepository \
    --jq '[.[] | select(.isCrossRepository | not)][0].mergeCommit.oid // empty')
fi
[ -n "$ref" ] || exit 0

repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
gh api -H 'Accept: application/vnd.github.raw' \
  "repos/$repo/contents/internal/data/overrides.json?ref=$ref" |
  jq -r --arg m "$month" '.[$m].date // empty'