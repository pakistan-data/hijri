# Maintaining hijri

Notes for the people who run the project: the repository settings that matter,
how a new month gets into the data, and how to cut a release.

## One-time repository setup

**Protect `main`.** A merge to `main` changes the dates served: Vercel and the
static copy redeploy from it, and every instance that follows `OVERRIDES_URL`
picks it up within about 15 minutes. Treat it like production.

- Require pull requests. With a second maintainer, also require one review; on
  your own, leave required approvals at 0 — GitHub does not let you approve
  your own pull request, and a watcher pull request opened with `WATCHER_TOKEN`
  counts as yours.
- Require the status checks `Test`, `Lint`, `Automation lint`,
  `govulncheck`, `GoReleaser snapshot` and `Fixture guard`.
- Require two-factor authentication for everyone with write access.
- `.github/CODEOWNERS` already assigns every path, including
  `internal/data/overrides.json`, to the maintainers team. With a second
  maintainer, turn on *Require review from Code Owners* so a data change waits
  for a maintainer; on your own, leave it off for the same reason as required
  approvals.

**Security features** (Settings → Code security): turn on private vulnerability
reporting (`SECURITY.md` and the Code of Conduct point people to it), secret
scanning with push protection, and Dependabot alerts and security updates.
Version updates are configured in `.github/dependabot.yml`.

**Actions** (Settings → Actions → General): keep the default workflow
permissions read-only; each workflow asks for what it needs. If the watcher runs
with the default token (no `WATCHER_TOKEN`), also tick *Allow GitHub Actions to
create and approve pull requests*.

**`WATCHER_TOKEN` secret** (recommended): a fine-grained token or GitHub App
token limited to this repository, with read and write access to Contents, Issues
and Pull requests. Pull requests opened with the default token do not start
other workflows, so without this secret CI will not run on watcher pull requests
and someone has to close and reopen each one to get checks.

**`WATCHER_NOTIFY` variable** (Settings → Secrets and variables → Actions →
Variables): the usernames to mention on each new watcher pull request, separated
by spaces or commas. Without it the comment is still posted but mentions nobody,
and the run shows a warning. A team name does not work here: a mention made with
the workflow's own token does not reach teams.

**Static copy** (Settings → Pages): set *Source* to **GitHub Actions**, then run
the *Static copy* workflow once or push to `main`.

**Vercel**: set up the project and the `production` environment secrets; see
*Deploying* in the README. The *Deploy* workflow runs the tests and then deploys
every push to `main` except changes limited to docs and repository tooling
(use *Run workflow* to deploy one anyway). `VERCEL_TOKEN` expires if you gave
it an expiry date; a failing *Deploy* run is the sign.

**Scheduled workflows** are switched off by GitHub after 60 days without
repository activity. The watcher is quiet for most of the month, so if you see
that notice, re-enable it (Actions → Watch → Enable workflow).

## How a new month gets into the data

1. The **Watch** workflow runs every hour. Its window starts at 17:00 PKT on
   day 29 of the newest confirmed month (the start date plus 28 days) and ends
   at 12:00 PKT the next day. Before the window it exits at once as `not-due`.
   After it, it keeps checking for three more days as `overdue`, and after that
   it catches up (see below). In the window itself, items older than 72 hours
   are dropped; overdue and catch-up runs keep the whole announcement window
   instead, so a day-29 evening report still pairs with a late second source.
   The Google News search follows the filter: overdue and catch-up runs query
   the announcement window, not the last three days.
   Items published before 17:00 PKT on day 29 never count: the committee has
   not met yet.
2. It reads the feeds in `feeds.yaml` plus Google News searches and extracts
   what each headline says about the next month. For candidate items it also
   fetches the linked article (direct links only, never Google News
   redirects) and reads its lead paragraphs; a feed's `content:encoded` body
   is used as the summary when the description is empty. The article lead is
   usually where the committee's decision is stated plainly, so extraction
   works on headline, summary and body together. Many pages mark
    related-story cards as `<article>` too, so a later block displaces an
    earlier one only when it has more paragraphs, or the earlier block is
    nothing but short byline/dateline fragments and the later one is at
    least twice as long — length alone never displaces a block stating a
    sentence, since a related card below the announcement can be far
    longer and state the opposite outcome — and site furniture (nav,
    header, footer, aside) is removed, depth-aware, before articles are
    split — a card above or below the story is not read instead of it.
    A body adds evidence but does not reject an item, with one exception
    below: one that never names the watched month is ignored; if the
    headline states an outcome, sentences about something else (the next
    meeting, a hedge, "last month", a private committee) are cut; if it
    states none, tentative, hedge or meeting wording anywhere makes the
    whole body ignored. A failed article fetch
   leaves the item headline-only, which the evidence tiers below handle.
3. When at least two publishers that are not owned by the same group agree on
   the date, and each of those two states the direction (moon sighted or not
   sighted) with the same answer, the status is `proposed`. A source that only
   names the date — which may be a forecast ("moon expected on January 9") —
   is not counted at all: it neither stands in for one of the two nor appears
   among the proposal's sources; it stays visible in `run.json`.
   The workflow creates the branch
   `watch/<hijri-month>`, adds the entry with `scripts/apply-proposal.sh` and
   opens a pull request with the evidence in its description.
4. A maintainer reviews and merges.
5. A redeployed instance serves the new month, because the file is embedded in
   the binary. Vercel and the static copy redeploy on the merge; an instance with
   `OVERRIDES_URL` picks it up within 15 minutes.

Headlines are read first for the direction (moon sighted or not sighted); the
summary supplies a direction only when the headline states none, and its dates
are ignored when it names another country. Items are rejected as previews when
the headline asks a question or uses "if"/"whether", announces a meeting
("meets today", "meets on Friday") without a sighting, announces a plan —
a meeting, a date, a venue, a schedule — instead of the outcome ("meeting
for Rajab moon sighting announced", "date announced for Rajab moon
sighting", "announces venue for Rajab moon sighting", "announces Rajab
moon sighting schedule" — unless the clause states the outcome itself or
has the announcement verb act directly on the month; a day the clause
names does not lift the gate. A plan noun used as context does not make a
plan either: "after Ruet session Rajab moon sighting confirmed" reports
the confirmation, while "meeting for Rajab moon sighting announced" ties
the month to the plan with a preposition and stays a plan), uses "expected to",
"likely to", or a bare hedge ("likely", "reportedly", "possibly") before any
stated outcome, or reports the search as still on ("not sighted yet",
"so far", the progressive "being observed" / "being sighted" — including
"sighting being announced" — a headline that opens with a question even
without a question mark ("Will…", "Can…", "Has…", "Is…", "How was…"; "How
Pakistan sighted…" explains a decision and still counts), or a present-tense
"Once"/"When" conditional ("Once Shaban moon is sighted, …"; a past-tense
"When the moon was sighted, …" reports a decision and still counts). So is an
outcome still pending: a condition anywhere in the headline ("…starts Saturday
when moon is sighted", "after moon is sighted"), a call for witnesses ("anyone
who has spotted the moon"), "sighted or not", or "must be sighted". A condition
or call for witnesses that follows a stated outcome does not count against it.
A headline that reads like a forecast
(SUPARCO, the Met Office or PMD, "predicts", "chances", "unlikely", "will not
be visible") is a preview too, even if it also reports the outcome.
    "Will be observed" counts as a forecast only when the moon, crescent or
    hilal is the subject (including hyphenated forms such as
    "hilal-e-Rajab") or it is negated, since announcements say "Eid will be
    observed on …". So is a
headline that disputes or defers the outcome: denials, rejected or refuted
claims, "fake" or "unconfirmed" reports, "hopes", a meeting that "continues"
or is "underway", a decision "awaited", a moon "to be" seen, or a report that
is contested or undecided: a "false claim", "residents claim … sighted", a
committee "yet to decide", deliberations "underway" or "still deliberating"
(the ongoing form only — "after deliberations" reports a completed decision)
or an "official announcement shortly". A headline that quotes forecasters
instead of the committee — "experts", "astronomers", "astronomy", a "space
agency" — or says the moon is visible or not visible "tonight" is a
prediction too, unless a past auxiliary makes it a completed report ("was
not visible", "has been visible"); each visibility phrase is judged on its
own, so a completed report does not exempt a separate later prediction.
All three gates read the headline
only and are fail-closed: a genuine announcement that recalls a fake claim in
its headline, or quotes astronomers in a clause about something else, is
rejected too, and the month falls back to the overdue and catch-up path. The
forecast and dispute gates are clause-scoped: forecast and dispute wording
vetoes only when it sits in a clause about the watched month's outcome (an
outcome word, the month, or
Ruet/Hilal), when a bare attribution clause ("PMD") introduces such a
clause, or — for disputes only — when it qualifies the relevant clause
immediately before it ("… moon sighted in Pakistan; reports unconfirmed"),
because a dispute trailing a claim disputes it. A full proposition never
inherits relevance, so a forecast clause about the sky or a dispute about
another subject does not reject a reported outcome stated elsewhere in the
headline, in either clause order. Two more gates guard
the source itself. A headline naming a **zonal** body is rejected unless it
also references the **central** committee — a genuine central announcement
that recalls zonal reports still passes. And a "not sighted" headline scoped
to a major city (Karachi, Lahore, Islamabad, Rawalpindi, Peshawar, Quetta,
Multan, Faisalabad, Abbottabad, Sialkot, Gujranwala, Hyderabad) without a
national scope word ("Pakistan", "country") or a reference
to the central committee is rejected: central announcements are national, and
a city-scoped "not sighted" is the interim-report signature. Both gates look
for a central-committee reference — "central Ruet-e-Hilal Committee",
"central committee" — not the geographic "central" of "central Karachi", and
both read the headline only (summaries carry datelines and quote zonal
bodies as context); both fail closed like the rest. A headline that states
    an outcome is also rejected when it names a **city committee** — the city
    directly before "Ruet"/"Hilal"/"committee", or "committee of/in <city>"
    — unless it references the central committee; "committee in Islamabad"
    and "Ruet committee announces in Islamabad" are not city committees.
    A summary
that reads like a preview, or names a private committee, rejects the item
even if the headline announces a sighting. The one exception is the
`meets`/`meeting today|tonight|on` wording: in a summary it counts only when
the headline states no outcome, because reports of the announcement recall
the meeting that way ("meeting underway" still vetoes from either place).
This is deliberate; look for rejected items under `rejected` in `run.json`.
    A fetched body rejects an item only when it names a private committee
    and has no sentence in which the central committee states the outcome,
    because a headline such as "Shawwal moon sighted" does not say whose
    sighting it is.

A date is matched by one of three rules: an explicit date in the text
(`explicit-date`); the direction alone when the item names no candidate date
(`direction-only`); or a weekday — "tomorrow", "Friday" — resolved against the
publish date (`relative-date`). Only the order of the two date rules changes
results: `direction-only` requires the item to name no date at all, so it never
fires where either date rule can match — when a headline carries both an
explicit date and a weekday, the explicit date wins. Each sighting in
`run.json` records which rule matched it, so the evidence behind a proposed
date can be checked against how it was read. An explicit date counts only
when its clause (or the one immediately before it) is about a month start —
a start cue, the watched month, Ruet/Hilal or Pakistan — so a bare date in
an unrelated clause does not evidence a candidate. Clauses end at sentence
boundaries too, so a date in a later sentence does not inherit the
headline's context; abbreviations ("Dec. 11") and dotted dates
("11.12.2026") stay whole. Relative dates also
resolve "today" and "yesterday" against the publish date, under the same
start-cue-in-the-same-clause rule as weekdays; a negated mention ("not
today") does not resolve to that day. The direction reader accepts
more than "sighted": "spotted"/"observed", past-tense "was seen" /
"has been visible", and the noun "sighting" paired with a finite or past
announcement verb inside one clause ("sighting announced", "sighting
reported", "committee announces … sighting"). The pairing never crosses a
comma or a colon, and in a verb-first pair a preposition between the words
or failure wording in the gap means the verb acts on something else
("announces venue for the sighting", "announces failure of the sighting",
"announces unsuccessful Rajab moon sighting"), so the pair states no
outcome either. Pairing is scoped to the watched month as well: a clause
naming another Hijri month confirms that month, not the watched one
("no reports of Rajab moon sighting received, last year's Shaban sighting
confirmed" states nothing about Rajab), while a clause naming no month
takes its month from context and still counts. A bare
"moon sighting", a pre-decision notice ("sighting announcement shortly"),
nothing-heard wording in the same clause as the pair ("no report of a
sighting received", "not confirmed") — which does not veto a confirmation
stated in another clause ("sighting confirmed, no reports from Karachi") —
the committee's own name ("Moon Sighting Committee announces
…") or still-collecting wording ("collecting sighting reports"), no-outcome
wording sitting in the same clause as an outcome expression ("no evidence
of a sighting", "fails to be sighted"), a future passive ("to be observed",
"to be officially observed", "sighting to be announced") or a planned
announcement ("Committee to announce … sighting") states no direction and
fails closed, and a negation next to one of these outcome words ("not
observed", "was never seen", "spotted nowhere") reads as not sighted.
Wording about something else — "officials unable to attend briefing", a
failure about equipment ("sighted in Pakistan despite power failure") —
does not cancel a stated sighting.

Google News is recognised by host (`news.google.com`), not by a substring in
the URL. Its titles are stripped of the " - Outlet" suffix before reading and
its summaries are never searched; an item in a Google News feed uses the outlet
suffix as its publisher even when the link is a direct publisher URL, falling
back to the link's host when the suffix heuristic fails (a direct URL names
its outlet unambiguously). A present-tense "moon is visible" states no
direction; only past-tense forms ("was seen", "has been visible") do.

The workflow makes one proposal per month, so a pull request you reject is not
proposed again every hour. What happens next depends on the pull request:

- **Open or merged**: the watcher leaves the month alone — unless it now
  agrees on a different date than the proposal adds. An open pull request is
  then held as a draft and commented on once; a merged one gets a "disagrees
  with the watcher" issue (the merged data was evidently reverted, corrected,
  or still carries the date the watcher now disagrees with), skipped when the
  data already carries the watcher's date — the month was corrected to it
  after the merge, so there is nothing to settle. A merged one whose month is
  no longer in the data gets a "missing from the data" issue, even when the
  date still agrees.
  Resolve the difference by hand; the watcher never replaces its own proposal.
- **Closed without merging, or a `watch/<month>` branch with no pull request**:
  the month is still missing from the data, so the watcher opens one issue,
  "proposal for <month> needs attention", and then stays quiet. Reopen the pull
  request, or add the month by hand. Closing the issue does not make the
  watcher propose again.

### When a month is missed

If the next month is still not in the data on day 34 of the newest month (just
over four days after the window opened), the watcher catches up: every run
searches Google News for the days around the missed announcement and counts
only articles published from 17:00 PKT on day 29 to the end of the overdue
days. Agreement works as usual, so it can still open a pull request, which
says it is a catch-up run. Google News links are redirects, so expect a
draft. Once that month is merged, the next run moves on to the following
one, so several missed months are recovered one at a time.

Catching up depends on Google News: the direct feeds only hold recent items.
With `google_news: false`, add the month by hand.

### Reviewing a watcher pull request

Open every source link and check that:

- it reports the **Central** Ruet-e-Hilal Committee, not a zonal or private one;
- it gives the same date as the pull request;
- there are at least two sources from independent outlets;
- for a catch-up run, each article was published around that announcement;
- CI is green. It runs `go test ./...`, including the data checks for the month length, source
  independence and the ownership rules.

If the data checks fail because a source URL reads like a preview, or says
"sighted" against the month length, open the article. If it confirms the
date, add the URL and the reason to `internal/data/source_reviews.json`.
When the failing check names the URL, the review note also suggests the
entry — the map to use, the URL as key and a placeholder reason; replace
the placeholder with the real reason. The watcher never edits that file.
(`hijri-audit` always applies the `source_reviews.json` embedded in the
build, so audit a branch's data with a binary built from that branch —
`go run ./cmd/hijri-audit` rebuilds, a prebuilt `bin/hijri-audit` does not.)

Every proposal opens as a **draft**; a person marks it ready, so there is no
eligibility decision to make. Its description lists what to check first:

- The tests (`go test ./...`) failed, usually because of the
  wording of a source URL; see above.
- Some sources are still Google News links. Replace each with the publisher's
  own article URL.
- Every counted source rests on headline-only evidence: each states the
  outcome but names no explicit date, and no linked article could be read to
  confirm it. The proposed date is inferred from the outcome and the publish
  date. Open the articles and confirm the first day.
- Two of the counted sources read like one story ("possible wire copy"). Open
  both. If they are one report carried twice (for example APP copy on another
  outlet), find a genuinely independent source or add the month by hand.
  The ownership rules cannot see this, and the check is a similarity guess, so
  it can also flag two independent reports with near-identical headlines. It
  compares word sets: overlap of at least 0.75 for headlines of 6+ words and
  at least 0.6 for summaries of 20+ words on direct links; Google News
  summaries are not compared.

An open proposal can also be turned into a draft after the fact: while a
month's publishers disagree, a `conflict` run holds the open proposal as a draft
and comments on it until the disagreement is resolved (see *Statuses*). The same
happens when the watcher agrees on a different date than the proposal adds.

Mark the pull request ready once you have dealt with it.

### Statuses

| Status | Meaning | What to do |
| --- | --- | --- |
| `not-due` | The window for the next month has not opened yet | Nothing |
| `no-announcement` | Inside the window and nothing agreed yet | Nothing; the next hourly run tries again |
| `proposed` | Independent publishers agree | Review the pull request. If an earlier one was closed without merging, an issue says so; add the month by hand |
| `conflict` | Independent publishers disagree | An issue is opened, and an open proposal for the month is held as a draft and commented on so it cannot merge until the disagreement is resolved. Find the committee's announcement and add the month by hand |
| `overdue` | The window has passed without an agreed date | An issue is opened, once per month. The watcher keeps trying; you can also add the month by hand |
| `degraded` | Fewer than two fresh publishers (feeds unreadable, or their items stale or pre-meeting), so the two-source rule could not be met and a quiet night proves nothing | The job fails and GitHub emails you, and an issue is opened once per month; closing it while the run is still degraded brings back a daily comment on it instead of a new issue. Check the feeds and the run log. **Exception:** when the month is already `overdue`, a degraded run is reported as `overdue` instead — the issue is the louder signal, and `degraded` together with `fetch_errors` in `run.json` records why |

Each run uploads `run.json` (and the pull request text, when there is one) as
the `watcher-run` artifact for 90 days. It holds every item read, the items that
were rejected and why (each carries the first gate that dropped it as `reason`,
every gate that fired as `reasons`, and the direction its fetched article body
states as `body_says` when present — a possible false negative worth a check),
and near misses, which is where to look when a night passes quietly. A proposed
pull request also lists rejected items in its "Rejected items naming this
month" section and near misses in its "Near misses" section. To keep a real
run as a
regression fixture, capture its artifact with
`bash scripts/capture-replay.sh <artifact-dir> <slug> <status> [date]`; it
lands under `internal/watcher/testdata/replay/` and `TestReplay` re-runs
extraction and agreement over it.

A single real headline can be pinned the same way:
`bash scripts/promote-fixture.sh "<title>" --month <YYYY-MM>
--candidates <date:true|false,...> [--note ...]` first checks the corpus
still matches the extractor, appends the case to
`internal/watcher/testdata/golden/extract.json`, records the expectation
and restores the file if recording fails — review the diff before
committing. The **Fixture guard** workflow then holds any pull request
whose `fix:` commits, or `fix:` title (which a squash merge puts on `main`),
touch `internal/watcher/extract.go`, `engine.go` or
`article.go` until the same pull request also adds a golden case or
invariant-test content — edits or re-records of existing expectations do
not count — or, for a fix touching `article.go` only, `article_test.go`
content; `article_test.go` growth does not pin a fix that also touches
`extract.go` or `engine.go` — so every wording fix is pinned the moment
it lands.

**Measuring convergence.** The hardening plan that produced the guard above
declares done when the per-window curve flattens, and
`bash scripts/convergence-metrics.sh <run.json|dir>...` is the measure: for
each watcher-run artifact it prints the near-miss count and the
announcement-shaped rejections — rejected items whose fetched body states an
outcome (`body_says`) — plus the `fix:` commits touching `extract.go`,
`engine.go` or `article.go` per month, from git history. Pass the artifact of each window's
decision run. When near misses and announcement-shaped rejections stop
falling across two or three consecutive windows and a window needs no new
wording fix, the rule set is converged: freeze it and stop adding regexes.

### When something goes wrong

Symptom first; the rest of this guide explains the mechanisms.

- **A Watch run failed (`degraded`).** Fewer than two fresh publishers, so
  the two-source rule could not be met and nothing is proposed. The run also
  opens a "Watcher: degraded for …" issue; closing it while the run is still
  degraded brings back a daily comment on it instead of a new issue. Open the
  run's `watcher-run` artifact and check each feed's `status` and
  `item_count` as well as its `error` message (`fetch_error` or
  `parse_error`): a feed that parses cleanly but returns no items does not
  count as fresh, and neither do items that predate the meeting. A
  `fetch_error` or `parse_error` means fixing the feed, or setting
  `enabled: false` in `feeds.yaml` for one that is gone for good; working
  feeds with no fresh items are not a feed fault — their items are stale or
  pre-meeting, and a later run's window may clear it. Until at least two
  publishers have fresh items the watcher proposes nothing. See *Statuses*
  — during an overdue month the same failure is reported as `overdue`
  instead and the job stays green; an issue opens only when no proposal for
  that month is open yet, so in that case the run summary and `run.json`'s
  `degraded` flag (with `fetch_errors`) are the record.
- **Issue "Watcher: conflict for …".** Independent publishers disagree about
  the date, and the month's open proposal is held as a draft and commented on
  so it cannot merge while the disagreement is live. Compare the evidence (the
  run artifacts) with the proposal's sources, find the committee's
  announcement, and settle the month by hand (*Adding a month by hand*).
  Marking the held proposal ready does not stick: the watcher re-drafts it on
  the next conflict run.
- **Issue "Watcher: overdue for …".** The window passed without an agreed
  date. The watcher keeps trying, and from day 34 it searches past news (*When
  a month is missed*); you can also add the month by hand. The issue is opened
  once per month — closing it does not open a new one, and it does not stop
  the watcher working the month.
- **A proposal pull request says "Check before merging: tests failed".** Usually a source
  URL whose wording trips the data checks: it reads like a preview, or says
  "sighted" against the month length. When the failing check names the URL,
  the review note suggests the `source_reviews.json` entry for it — the map,
  the URL as key, a placeholder reason; verify the article, then replace the
  placeholder with the real reason (the watcher never edits that file).
  Otherwise run `go test ./...` on the branch and open the article the check
  names. If it confirms the date, record the URL and the reason; otherwise
  replace the source. Then mark the request ready. See *Reviewing a watcher
  pull request*.
- **A proposal pull request says "Check before merging: headline-only evidence".** Every
  counted source states the outcome but names no explicit date, and no linked
  article could be read. Open the articles and confirm the first day, then
  mark the request ready.
- **A proposal pull request says "Check before merging" over Google News links.** Replace each
  `news.google.com` redirect with the publisher's own article URL, then mark
  it ready.
- **A proposal pull request says "Check before merging: possible wire copy".** The two
  counted sources read like one story. Open both: if it is one report carried
  twice, find a genuinely independent source or add the month by hand. The
  check compares word sets, so it can also flag two independent reports with
  near-identical headlines.
- **Issue "proposal for … needs attention".** An earlier proposal was closed
  without merging, or its branch has no pull request behind it; the watcher
  stays quiet about the month. Reopen or replace the pull request, or add the
  month by hand.
- **A comment or issue says the watcher "disagrees" with a proposal.** It now
  agrees on a different date than the proposal adds, and an open proposal is
  held as a draft. Resolve the difference by hand; the watcher never replaces
  its own proposal.
- **The watcher seems silent.** Check Actions → Watch first: GitHub disables
  scheduled workflows after 60 days without repository activity (re-enable —
  see *One-time repository setup*), and its scheduler fires hourly crons far
  less often in practice, worst on low-traffic repositories. *Run workflow*
  runs the watcher on demand. A run that misses the window is usually still
  recoverable — `overdue` and the catch-up runs are the backstop — but
  catching up depends on Google News, and the direct feeds only hold recent
  items; if the watcher cannot find the announcement, add the month by hand
  (*When a month is missed*).

### When instances stop picking up new months

An instance that follows `OVERRIDES_URL` rejects the whole file when it fails to parse, is rejected by Audit, goes backwards, drops a month, changes the start date of any month but the newest, adds months before the earliest confirmed one, or names a newest month that could not have been announced yet. It logs `overrides refresh failed` on every attempt and keeps its old data, so later months do not reach it either. What clears this depends on the change:

- **Parse or Audit failure.** Fix the file: make it parseable, or resolve the Audit issues (add independent sources, fix continuity, etc.). The instance accepts the corrected file on the next refresh.
- **Wrong newest month.** Correct its date instead of reverting the entry: a
  corrected date is accepted. If it was reverted, instances accept the file
  again once the month is back with the right date; restarting one also clears
  it, unless its build already holds the wrong month.
- **Newest month too early.** This gate compares the instance's clock with
  the announcement window, not the month's start date with it: every refresh
  before 17:00 PKT on day 29 of the month before is refused, even when the
  new month starts after that hour. Only the newest month is checked, and no
  other refresh check verifies an announcement: once the window opens, a
  premature entry can pass and be served as confirmed — do not wait it out.
  Check the clock, then confirm from the file's sources that the committee
  announced every month the file adds. Remove any month it has not, or
  correct its date after the announcement. An instance can already have
  accepted one — the window opening is enough, whatever its clock — and
  removing the month then trips the rollback check, so it keeps serving it.
  Correct the file, then check every instance that followed it and restart
  the affected ones; a restart does not help if the build itself holds the
  month — release a build with the corrected data and have those instances
  upgrade. Watch the log: a later refresh can still refuse the file on the
  Audit or rollback checks.
- **Correction to an older month.** Restarting is enough if the changed month is
  the newest in the build, or later. Otherwise release, and have followers
  upgrade.
- **Backfill of earlier months.** A restart never helps. Release, and have
  followers upgrade.

Say in the release notes when a release is needed for this reason.

### Adding a month by hand

```sh
go run ./cmd/hijri-candidates      # the plausible dates and when to look
```

Add the entry to `internal/data/overrides.json` in the same format as the others
(see [CONTRIBUTING.md](../CONTRIBUTING.md#adding-or-correcting-a-month-start)),
run `make check`, and open a pull request.

After merging a correction to a month that is **not** the newest, redeploy and purge the
Vercel CDN cache (`vercel cache purge`, or the dashboard) so clients stop seeing the cached
answer; until the cache expires they may keep the old `Cache-Control` window.

### Trying the watcher

```sh
go run ./cmd/hijri-watch -now 2027-01-08T18:00:00+05:00 -out run.json -pr-body pr-body.md
```

`-now` pretends it is that time. The example falls inside the window while
1448-07 (starting 2026-12-11) is the newest confirmed month; in general use
17:00 PKT on the newest start date plus 28 days. It does fetch the real feeds.
The same clock override is an input on the Watch workflow's *Run workflow*
button. A run with it set is a rehearsal: it opens no pull request or issue.

A time later than the real one only tests the plumbing. Every real item is
older than the pretend meeting, so the run ends `degraded` and exits 1; that is
expected. `go test ./internal/watcher -run TestReplay` is the check on
extraction outside a window.

## Releasing

1. Make sure `main` is green.
2. Tag it and push the tag:

   ```sh
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```

3. The **Release** workflow runs the tests, then:
   - GoReleaser publishes a GitHub release with one `hijri_*` archive per
     platform — Linux, macOS and Windows on amd64 and arm64 — each holding
     the `hijri` and `hijri-watch` binaries, plus a `checksums.txt` and a
     changelog built from commit messages (`docs:` and `test:` commits are
     left out);
   - the image is pushed to `ghcr.io/pakistan-data/hijri` as `<version>`,
     `<major>.<minor>` and `latest`.
4. After the **first** release, open the new package under *Packages* and make
   it public, so anyone can pull it.
5. Check it: `docker run --rm -p 8080:8080 ghcr.io/pakistan-data/hijri:X.Y.Z`
   — the image tags drop the `v` — then `curl localhost:8080/v1/meta` should
   report the full tag.

Both the release binaries and the image report the full tag (`vX.Y.Z`) as
their `version`.

## Running an instance

```sh
docker run -d --name hijri -p 8080:8080 \
  -e OVERRIDES_URL=https://raw.githubusercontent.com/pakistan-data/hijri/main/internal/data/overrides.json \
  ghcr.io/pakistan-data/hijri:latest
```

- Use `/readyz` for readiness and `/healthz` for liveness.
- The server has no rate limiting. Put a CDN or reverse proxy in front.
- For a private repository, set `OVERRIDES_URL` to
  `https://api.github.com/repos/OWNER/REPO/contents/internal/data/overrides.json?ref=main`
  and `OVERRIDES_TOKEN` to a read-only token. The token is only sent to
  `api.github.com`.
- On start-up and after a failure followed by a recovery, the log has one line
  saying the overrides source is reachable. A warning that remote data was
  ignored, or that it rewrote an existing month, is worth a look.

Embedded data that fails Audit is served with a startup warning, because CI blocks it before
deploy. Data fetched from `OVERRIDES_URL` that fails Audit is rejected, and the static site
refuses to build.

## Housekeeping

- Dependabot opens weekly pull requests for Go modules, Actions and the base
  image. The CI checks are the gate; read release notes for Actions that change
  a major version.
- When you raise the Go version, change `go` in `go.mod` and the `golang:` image tag in the
  `Dockerfile` together; Dependabot's docker ecosystem proposes the bump.
- Source links go stale as outlets reorganise their sites. A replaced link can
  be shipped through `OVERRIDES_URL` without a redeploy.
