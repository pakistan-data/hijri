#!/usr/bin/env bash
# Says what became of an earlier watcher proposal for a month.
#
#   scripts/proposal-state.sh watch/1448-08-01
#
# Prints exactly one word:
#   none           no branch and no pull request: propose it
#   open           a pull request is waiting for review
#   merged         a pull request was merged
#   closed         pull requests exist, but all were closed without merging
#   orphan-branch  the branch exists with no pull request behind it
#
# Needs git (with an origin remote), jq and an authenticated gh.
set -euo pipefail

branch=${1:?usage: proposal-state.sh <branch>}

repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
owner=${repo%%/*}
# gh pr list --head cannot express "this repository's proposal": its head:
# search qualifier matches the branch name in any fork, and the result limit
# applies before any filtering. REST /pulls head=owner:branch filters by head
# owner server-side, --paginate covers every match, and the jq filter keeps
# pull requests from the base repository itself. A merged pull request reports
# state closed, so map it by merged_at.
states=$(gh api --paginate "repos/$repo/pulls?state=all&head=$owner:$branch&per_page=100" |
  jq -s -r --arg branch "$branch" --arg repo "$repo" '
    add | .[]
    | select(.head.ref == $branch and .head.repo.full_name == $repo)
    | if .merged_at != null then "MERGED" else (.state | ascii_upcase) end')

if grep -qx OPEN <<<"$states"; then
  echo open
elif grep -qx MERGED <<<"$states"; then
  echo merged
elif [ -n "$states" ]; then
  echo closed
elif [ -n "$(git ls-remote --heads origin "$branch")" ]; then
  echo orphan-branch
else
  echo none
fi
