#!/usr/bin/env bash
# CI guard: a pull request carrying fix: commits that touch the watcher
# extraction core must also pin behaviour — a golden-corpus case or an
# invariant-test slot — so every wording fix is pinned the moment it lands.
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
pin_re='^internal/watcher/(testdata/golden/extract\.json|invariant_test\.go)$'

fixes=$(git log --format='%s' "$base..$head" | grep -E '^fix(\([^)]+\))?!?:' || true)
if [ -z "$fixes" ]; then
  exit 0
fi

changed=$(git diff --name-only "$base...$head")
if ! grep -qE "$core_re" <<<"$changed"; then
  exit 0
fi

if grep -qE "$pin_re" <<<"$changed"; then
  echo "fixture guard: the fix: commits in this range pin their extraction changes — ok."
  exit 0
fi

{
  echo "fixture guard: this pull request carries fix: commit(s) touching the"
  echo "watcher extraction core (internal/watcher/extract.go or engine.go)"
  echo "but pins nothing: the diff adds no golden-corpus case and no"
  echo "invariant-test slot. Pin the fixed wording before merging, e.g.:"
  echo
  echo '  bash scripts/promote-fixture.sh "<the headline>" --note "<provenance>"'
  echo "  git diff -- internal/watcher/testdata/golden/extract.json   # review it"
  echo
  echo "or extend internal/watcher/invariant_test.go with the phrasing class."
  echo
  echo "Fix commits in this range:"
  # shellcheck disable=SC2001 # prefix every line of a multi-line variable
  sed 's/^/  /' <<<"$fixes"
} >&2
exit 1
