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
# Needs an authenticated gh and jq.
set -euo pipefail

branch=${1:?usage: proposal-date.sh <branch> <month>}
month=${2:?usage: proposal-date.sh <branch> <month>}

repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
owner=${repo%%/*}
# Only this repository's pull requests count: gh pr list --head matches the
# branch name in any fork and applies its result limit before any filtering,
# so a fork's same-named PRs could hide this repository's proposal. REST
# /pulls head=owner:branch filters by head owner server-side, --paginate
# covers every match, and the jq filter keeps pull requests from the base
# repository itself.
ref=$(gh api --paginate "repos/$repo/pulls?state=open&head=$owner:$branch&per_page=100" |
  jq -s -r --arg branch "$branch" --arg repo "$repo" '
    add | map(select(.head.ref == $branch and .head.repo.full_name == $repo)) | .[0].head.ref // empty')
if [ -z "$ref" ]; then
  ref=$(gh api --paginate "repos/$repo/pulls?state=closed&head=$owner:$branch&per_page=100" |
    jq -s -r --arg branch "$branch" --arg repo "$repo" '
      add | map(select(.head.ref == $branch and .head.repo.full_name == $repo and .merged_at != null)) | .[0].merge_commit_sha // empty')
fi
[ -n "$ref" ] || exit 0

gh api -H 'Accept: application/vnd.github.raw' \
  "repos/$repo/contents/internal/data/overrides.json?ref=$ref" |
  jq -r --arg m "$month" '.[$m].date // empty'
