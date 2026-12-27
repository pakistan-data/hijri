#!/usr/bin/env bash
# CI guard: a pull request carrying fix: commits that touch the watcher
# extraction core must also pin behaviour — a golden-corpus case added or
# invariant-test content added — so every wording fix is pinned the moment
# it lands. Editing or re-recording existing expectations does not count.
#
# Usage (from the repository root):
#   bash scripts/check-fixture-guard.sh <base-ref> <head-ref>
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "usage: bash scripts/check-fixture-guard.sh <base-ref> <head-ref>" >&2
  exit 2
fi
base=$1
head=$2

core_re='^internal/watcher/(extract|engine)\.go$'
golden=internal/watcher/testdata/golden/extract.json
invariant=internal/watcher/invariant_test.go

command -v jq >/dev/null 2>&1 || { echo "jq is required" >&2; exit 2; }

# The fix: commits in this range. A missing ref must fail loudly, not read
# as "no fixes".
if ! subjects=$(git log --format='%H %s' "$base..$head"); then
  echo "fixture guard: git log failed for range $base..$head — check the refs." >&2
  exit 2
fi
fix_lines=$(grep -E '^[0-9a-f]+ fix(\([^)]+\))?!?:' <<<"$subjects" || true)

# Only the fix commits that touched the extraction core demand a pin; a
# documentation-only fix sharing a pull request with a core change does not.
core_fixes=""
while read -r line; do
  [ -n "$line" ] || continue
  sha=${line%% *}
  if files=$(git show --format= --name-only "$sha") && grep -qE "$core_re" <<<"$files"; then
    core_fixes+="$line"$'\n'
  fi
done <<<"$fix_lines"
if [ -z "$core_fixes" ]; then
  exit 0
fi

# A pin is content that was added, not a file that was touched: a golden
# case name present at the head but not at the base, or invariant-test
# content lines (comments and blank lines do not count).
added=""
base_names=$(git show "$base:$golden" 2>/dev/null | jq -r '.cases[].name' 2>/dev/null | sort || true)
head_names=$(git show "$head:$golden" 2>/dev/null | jq -r '.cases[].name' 2>/dev/null | sort || true)
while read -r case_name; do
  [ -n "$case_name" ] || continue
  if ! grep -qxF -- "$case_name" <<<"$base_names"; then
    added="golden"
    break
  fi
done <<<"$head_names"

content_lines() {
  git show "$1:$2" 2>/dev/null | grep -vE '^[[:space:]]*//' | grep -cE '[^[:space:]]' || true
}
if [ "$(content_lines "$head" "$invariant")" -gt "$(content_lines "$base" "$invariant")" ]; then
  added="${added:+$added+}invariant"
fi

if [ -n "$added" ]; then
  echo "fixture guard: the fix: commits pin their extraction changes ($added added) — ok."
  exit 0
fi

{
  echo "fixture guard: this pull request carries fix: commit(s) touching the"
  echo "watcher extraction core (internal/watcher/extract.go or engine.go)"
  echo "but adds no pin: no golden-corpus case and no invariant-test content"
  echo "was added since the base. Pin the fixed wording before merging, e.g.:"
  echo
  echo '  bash scripts/promote-fixture.sh "<the headline>" --note "<provenance>"'
  echo "  git diff -- internal/watcher/testdata/golden/extract.json   # review it"
  echo
  echo "or extend internal/watcher/invariant_test.go with the phrasing class."
  echo "Editing or re-recording existing expectations does not count."
  echo
  echo "Fix commits touching the core:"
  # shellcheck disable=SC2001 # prefix every line of a multi-line variable
  sed 's/^/  /' <<<"$core_fixes"
} >&2
exit 1
