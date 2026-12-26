#!/usr/bin/env bash
# Capture a real watcher run as a replay fixture.
#
#   bash scripts/capture-replay.sh <artifact-dir> <slug> <status> [date]
#
# <artifact-dir> holds the downloaded watcher-run artifact (run.json).
# <slug> names the fixture, e.g. 2027-01-09-shaban-30-days. <status> is
# what the run should produce when replayed: proposed, conflict or
# no-announcement; <date> is required exactly when status is proposed.
# The fixture lands in internal/watcher/testdata/replay/<slug>/ and is
# checked by TestReplay. Never capture a run.json you have not read.
set -euo pipefail

dir=${1:?usage: capture-replay.sh <artifact-dir> <slug> <status> [date]}
slug=${2:?usage: capture-replay.sh <artifact-dir> <slug> <status> [date]}
status=${3:?usage: capture-replay.sh <artifact-dir> <slug> <status> [date]}
date=${4:-}

case "$status" in
  proposed) [[ "$date" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || { echo "capture-replay: proposed needs a date YYYY-MM-DD" >&2; exit 1; } ;;
  conflict|no-announcement) [ -z "$date" ] || { echo "capture-replay: $status takes no date" >&2; exit 1; } ;;
  *) echo "capture-replay: status must be proposed, conflict or no-announcement" >&2; exit 1 ;;
esac
[[ "$slug" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || { echo "capture-replay: slug must be lowercase words joined by '-'" >&2; exit 1; }
[ -s "$dir/run.json" ] || { echo "capture-replay: no run.json in $dir" >&2; exit 1; }

out="internal/watcher/testdata/replay/$slug"
mkdir -p "$out"
cp "$dir/run.json" "$out/run.json"
if [ "$status" = proposed ]; then
  jq -n --arg status "$status" --arg date "$date" '{status: $status, date: $date}' > "$out/expect.json"
else
  jq -n --arg status "$status" '{status: $status}' > "$out/expect.json"
fi
echo "captured $out (status $status${date:+, date $date})"
