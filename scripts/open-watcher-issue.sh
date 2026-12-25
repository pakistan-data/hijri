#!/usr/bin/env bash
# Opens a "watcher" issue unless one with the same title already exists.
#
#   scripts/open-watcher-issue.sh "Watcher: overdue for 1448-08-01" "body text"
#
# Closed issues count as existing: a month that stays unresolved is reported
# on every hourly run, and closing its issue must not open a new one each time.
set -euo pipefail

title=${1:?usage: open-watcher-issue.sh <title> <body>}
body=${2:?usage: open-watcher-issue.sh <title> <body>}

gh label create watcher --description "Reports from the month-start watcher" --color BFD4F2 2>/dev/null || true

existing=$(
  gh api --paginate "repos/{owner}/{repo}/issues?state=all&labels=watcher&per_page=100" \
    | jq -s -r --arg t "$title" '
        (add // [])
        | map(select(.pull_request == null and .title == $t))
        | (.[0].number // "" | tostring)
      '
)
if [ -n "$existing" ]; then
  echo "Issue #$existing already covers this."
  exit 0
fi
gh issue create --title "$title" --label watcher --body "$body"
