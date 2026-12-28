#!/usr/bin/env bash
# Per-watch-window convergence metrics for the watcher hardening plan.
#
# For every watcher-run artifact (the run.json of a Watch run, downloaded
# with `gh run download <id> -n watcher-run`) it prints the near-miss count
# and the announcement-shaped rejections — rejected items whose fetched
# article body states an outcome for the watched decision (the body_says
# signal) — and then the number of fix: commits touching the extraction
# core per month, from git history. The hardening plan declares the rule
# set converged once that per-window curve flattens over two or three
# windows; docs/maintaining.md defines the measure.
#
# Usage:
#   bash scripts/convergence-metrics.sh <run.json or directory>...
set -euo pipefail

if [ $# -lt 1 ]; then
  echo "usage: bash scripts/convergence-metrics.sh <run.json or directory>..." >&2
  exit 2
fi
command -v jq >/dev/null 2>&1 || { echo "jq is required" >&2; exit 2; }

files=""
for arg in "$@"; do
  if [ -d "$arg" ]; then
    if [ -f "$arg/run.json" ]; then
      files+="$arg/run.json"$'\n'
    else
      echo "no run.json in $arg" >&2
      exit 2
    fi
  elif [ -f "$arg" ]; then
    files+="$arg"$'\n'
  else
    echo "not found: $arg" >&2
    exit 2
  fi
done

echo "| Watched month | Status | Near misses | Announcement-shaped rejections | Rejected |"
echo "| --- | --- | --- | --- | --- |"
while IFS= read -r f; do
  [ -n "$f" ] || continue
  month=$(jq -r '.watched_month // "?"' "$f")
  status=$(jq -r '.status // "?"' "$f")
  near=$(jq -r '(.near_misses // []) | length' "$f")
  ann=$(jq -r '[(.rejected // [])[] | select((.body_says // "") != "")] | length' "$f")
  rej=$(jq -r '(.rejected // []) | length' "$f")
  echo "| $month | $status | $near | $ann | $rej |"
done <<<"$files"

echo
echo "| Month | fix: commits touching the extraction core |"
echo "| --- | --- |"
git log --format='%ad%x09%s' --date=format:'%Y-%m' -- \
  internal/watcher/extract.go internal/watcher/engine.go internal/watcher/article.go |
  grep -E $'\tfix(\([^)]*\))?!?:' | cut -f1 | sort | uniq -c |
  awk '{ printf "| %s | %s |\n", $2, $1 }' || true
