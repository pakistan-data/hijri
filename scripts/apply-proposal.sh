#!/usr/bin/env bash
# Adds the month proposed by the watcher to the data file.
#
#   scripts/apply-proposal.sh run.json internal/data/overrides.json
#
# run.json is the file written by hijri-watch. Only a run whose status is
# "proposed" is accepted. The watched month becomes a new entry holding the
# agreed date and its sources; an existing entry is never overwritten.
# Every value goes through jq, never through the shell.
set -euo pipefail

run=${1:?usage: apply-proposal.sh run.json overrides.json}
file=${2:?usage: apply-proposal.sh run.json overrides.json}

status=$(jq -r '.status' "$run")
if [ "$status" != "proposed" ]; then
  echo "apply-proposal: run status is '$status', not 'proposed'" >&2
  exit 1
fi

jq -e '
  (.watched_month | test("^(?!0000)[0-9]{4}-(0[1-9]|1[0-2])-01$"))
  and (.agreement.date | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}$"))
  and ((.agreement.sources | length) >= 2)
  and (.agreement.sources | all(startswith("https://")))
' "$run" >/dev/null || {
  echo "apply-proposal: run.json does not hold a usable proposal" >&2
  exit 1
}

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

jq --indent 2 --slurpfile run "$run" '
  $run[0] as $r
  | if has($r.watched_month) then error("\($r.watched_month) is already in the file") else . end
  | . + { ($r.watched_month): { date: $r.agreement.date, sources: $r.agreement.sources } }
' "$file" > "$tmp"

# cat, not mv, so the file keeps its permissions.
cat "$tmp" > "$file"
