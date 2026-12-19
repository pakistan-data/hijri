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

existing=$(gh issue list --state all --limit 200 --label watcher --json number,title \
  | jq -r --arg t "$title" '.[] | select(.title == $t) | .number' | head -n 1)
if [ -n "$existing" ]; then
  echo "Issue #$existing already covers this."
  exit 0
fi
gh issue create --title "$title" --label watcher --body "$body"