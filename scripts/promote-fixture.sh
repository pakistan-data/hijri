#!/usr/bin/env bash
# Promote a real headline into the golden corpus in one scripted step.
#
# Appends a case skeleton to internal/watcher/testdata/golden/extract.json,
# records the expectation from the current extractor and shows the diff:
#
#   bash scripts/promote-fixture.sh "Rajab moon sighted in Pakistan" \
#     --note "wording fix from the 2027-01-08 window"
#
# The recorded expectation is a diff like any other: review it before
# committing — a silent re-record hides regressions. With --no-record the
# skeleton is appended only and the expectation stays empty.
set -euo pipefail

usage='usage: bash scripts/promote-fixture.sh <title> [--name slug] [--note text] [--month YYYY-MM] [--candidates date:sighted,...] [--summary text] [--publisher name] [--link url] [--no-record]'

title=${1:-}
if [ -z "$title" ]; then
  echo "$usage" >&2
  exit 2
fi
shift

name=""
note=""
summary=""
publisher="a.example"
link=""
month="1448-07"
candidates="2026-12-11:true,2026-12-12:false"
record=1
while [ $# -gt 0 ]; do
  case $1 in
    --name) name=${2:?--name needs a value}; shift 2 ;;
    --note) note=${2:?--note needs a value}; shift 2 ;;
    --summary) summary=${2:?--summary needs a value}; shift 2 ;;
    --publisher) publisher=${2:?--publisher needs a value}; shift 2 ;;
    --link) link=${2:?--link needs a value}; shift 2 ;;
    --month) month=${2:?--month needs a value}; shift 2 ;;
    --candidates) candidates=${2:?--candidates needs a value}; shift 2 ;;
    --no-record) record=0; shift ;;
    *) echo "unknown option: $1" >&2; echo "$usage" >&2; exit 2 ;;
  esac
done

command -v jq >/dev/null 2>&1 || { echo "jq is required" >&2; exit 2; }
golden=internal/watcher/testdata/golden/extract.json
[ -f "$golden" ] || { echo "run from the repository root" >&2; exit 2; }

if [ -z "$name" ]; then
  name=$(printf '%s' "$title" | tr '[:upper:]' '[:lower:]' |
    sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//' | cut -c1-48)
fi
if [ -z "$name" ]; then
  echo "could not derive a case name from the title; pass --name" >&2
  exit 2
fi
if jq -e --arg n "$name" 'any(.cases[]; .name == $n)' "$golden" >/dev/null; then
  echo "case name $name already exists; pass --name" >&2
  exit 1
fi
if [ -z "$link" ]; then
  link="https://a.example/$name"
fi

cand_json=$(jq -n --arg c "$candidates" '
  [ $c | split(",")[] | split(":") | select(length == 2) |
    {date: .[0], sighted: (.[1] == "true")} ]')
if [ "$(jq length <<<"$cand_json")" -lt 1 ]; then
  echo "--candidates wants date:sighted pairs, e.g. 2026-12-11:true,2026-12-12:false" >&2
  exit 2
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
jq --arg name "$name" --arg note "$note" --arg month "$month" \
   --arg publisher "$publisher" --arg title "$title" --arg summary "$summary" \
   --arg link "$link" --argjson candidates "$cand_json" '
  .cases += [
    ({name: $name}
     + (if $note == "" then {} else {note: $note} end)
     + {watched_month: $month, candidates: $candidates}
     + {item: ({publisher: $publisher, title: $title}
               + (if $summary == "" then {} else {summary: $summary} end)
               + {link: $link})}
     + {want: {title: "", mentioned_month: false, reason: "", sightings: []}})
  ]' "$golden" > "$tmp"
cat "$tmp" > "$golden"

if [ "$record" -eq 1 ]; then
  go test ./internal/watcher -run TestGoldenExtract -update
  echo
  echo "Recorded the expectation from the current extractor. Review it"
  echo "before committing — a silent re-record hides regressions:"
  echo "  git diff -- $golden"
fi
