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
# Needs git (with an origin remote) and an authenticated gh.
set -euo pipefail

branch=${1:?usage: proposal-state.sh <branch>}

# --head matches the branch name in any fork, so ignore cross-repository
# pull requests: a same-named fork PR must not count as a proposal here.
states=$(gh pr list --state all --head "$branch" --json state,isCrossRepository \
  --jq '.[] | select(.isCrossRepository | not) | .state')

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