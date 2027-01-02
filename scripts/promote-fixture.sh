#!/usr/bin/env bash
# Promote a real headline into the golden corpus in one scripted step.
#
# Checks the corpus still matches the extractor, appends a case skeleton to
# internal/watcher/testdata/golden/extract.json, records the expectation
# from the current extractor and shows the diff:
#
#   bash scripts/promote-fixture.sh "Shaban moon sighted in Pakistan" \
#     --month 1448-08 --candidates 2027-01-09:true,2027-01-10:false \
#     --note "wording fix from the 2027-01-08 window"
#
# The recorded expectation is a diff like any other: review it before
# committing — a silent re-record hides regressions. With --no-record the
# skeleton is appended only and the expectation stays empty. --body takes the
# fetched article lead (item.body in run.json). If recording
# fails, the corpus is restored.
set -euo pipefail

usage='usage: bash scripts/promote-fixture.sh <title> --month YYYY-MM --candidates date:true|false,... [--name slug] [--note text] [--summary text] [--body text] [--publisher name] [--link url] [--published RFC3339] [--no-record]'

title=${1:-}
if [ -z "$title" ]; then
  echo "$usage" >&2
  exit 2
fi
shift

name=""
note=""
summary=""
body=""
publisher="a.example"
link=""
month=""
candidates=""
published=""
record=1
while [ $# -gt 0 ]; do
  case $1 in
    --name) name=${2:?--name needs a value}; shift 2 ;;
    --note) note=${2:?--note needs a value}; shift 2 ;;
    --summary) summary=${2:?--summary needs a value}; shift 2 ;;
    --body) body=${2:?--body needs a value}; shift 2 ;;
    --publisher) publisher=${2:?--publisher needs a value}; shift 2 ;;
    --link) link=${2:?--link needs a value}; shift 2 ;;
    --month) month=${2:?--month needs a value}; shift 2 ;;
    --candidates) candidates=${2:?--candidates needs a value}; shift 2 ;;
    --published) published=${2:?--published needs a value}; shift 2 ;;
    --no-record) record=0; shift ;;
    *) echo "unknown option: $1" >&2; echo "$usage" >&2; exit 2 ;;
  esac
done

# The watched month and the candidate dates name the window the headline
# belongs to; defaults would pin it against another window's expectation.
if [ -z "$month" ] || [ -z "$candidates" ]; then
  echo "--month and --candidates are required" >&2
  echo "$usage" >&2
  exit 2
fi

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

# Every candidate pair must be well-formed: a malformed pair must not
# silently change meaning (or vanish) in the recorded corpus.
if ! cand_json=$(jq -n --arg c "$candidates" '
  ($c | split(",")) as $pairs
  | if ($pairs | length) >= 1 and
      ($pairs | all(split(":") as $p |
        ($p | length) == 2 and ($p[0] | length) > 0 and
        ($p[1] == "true" or $p[1] == "false")))
    then [$pairs[] | split(":") | {date: .[0], sighted: (.[1] == "true")}]
    else error("malformed candidate pair")
    end'); then
  echo "--candidates wants comma-separated date:true|false pairs, e.g. 2026-12-11:true,2026-12-12:false" >&2
  exit 2
fi

if [ -n "$published" ]; then
  case $published in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T*) ;;
    *) echo "--published wants an RFC 3339 timestamp, e.g. 2026-12-10T17:00:00Z" >&2
       exit 2 ;;
  esac
elif grep -qiE '\b(monday|tuesday|wednesday|thursday|friday|saturday|sunday|tomorrow)\b' <<<"$title $body"; then
  echo "warning: the headline or body carries a relative-date cue but no --published time; the recorded expectation may differ from the live watcher." >&2
fi

# The corpus must match the extractor before anything changes: promotion
# would otherwise record on a drifting baseline and silently absorb the
# drift into the new case's diff.
if [ "$record" -eq 1 ] && ! go test ./internal/watcher -run TestGoldenExtract; then
  echo "the golden corpus does not match the current extractor — resolve that first; a promotion must not silently absorb unrelated drift." >&2
  exit 1
fi

tmp=$(mktemp)
backup=$(mktemp)
trap 'rm -f "$tmp" "$backup"' EXIT
cp "$golden" "$backup"

jq --arg name "$name" --arg note "$note" --arg month "$month" \
   --arg publisher "$publisher" --arg title "$title" --arg summary "$summary" --arg body "$body" \
   --arg link "$link" --arg published "$published" --argjson candidates "$cand_json" '
  .cases += [
    ({name: $name}
     + (if $note == "" then {} else {note: $note} end)
     + {watched_month: $month, candidates: $candidates}
     + {item: ({publisher: $publisher, title: $title}
               + (if $summary == "" then {} else {summary: $summary} end)
               + (if $body == "" then {} else {body: $body} end)
               + {link: $link}
               + (if $published == "" then {} else {published: $published} end))}
     + {want: {title: "", mentioned_month: false, reason: "", sightings: []}})
  ]' "$golden" > "$tmp"
cat "$tmp" > "$golden"

if [ "$record" -eq 1 ]; then
  if ! go test ./internal/watcher -run TestGoldenExtract -update; then
    echo "recording failed — restoring the corpus" >&2
    cat "$backup" > "$golden"
    exit 1
  fi
  echo
  echo "Recorded the expectation from the current extractor. Review it"
  echo "before committing — a silent re-record hides regressions:"
  echo "  git diff -- $golden"
fi
