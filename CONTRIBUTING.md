# Contributing

Thanks for helping. Bug reports, data corrections, documentation fixes and code
changes are all welcome. By taking part you agree to follow the
[Code of Conduct](CODE_OF_CONDUCT.md). Security problems go through the private
channel in [SECURITY.md](SECURITY.md), not a public issue.

## Getting set up

You need Go 1.27 or newer.

```sh
git clone https://github.com/pakistan-data/hijri.git
cd hijri
make check     # gofmt, go vet and the tests with the race detector
make run       # the API on http://localhost:8080
make help      # every target
```

`make lint` runs [golangci-lint](https://golangci-lint.run) with the settings in
`.golangci.yml`; CI runs it too.

## Project layout

| Path | What lives there |
| --- | --- |
| `cmd/server` | The HTTP server (`hijri`) |
| `cmd/hijri-static` | Renders the static JSON copy of the API |
| `internal/site` | What `cmd/hijri-static` renders, and where each file goes |
| `cmd/hijri-watch` | The watcher that looks for new month announcements |
| `cmd/hijri-candidates` | Prints the plausible dates before and after the current override range, for manual research |
| `cmd/hijri-audit` | Checks an overrides file: format, continuity, source independence, preview slugs, slug consistency |
| `internal/api` | Handlers, middleware, caching headers, the error envelope, `openapi.json` (update it with any change to a response; tests compare it with the handlers) and the browser-facing landing page and icons (`web.go`, `web/`) |
| `internal/audit` | Checks that every month has two independent, non-redirect sources |
| `internal/data` | The embedded `overrides.json`, its JSON schema, reviewed source URLs and the data tests |
| `internal/date` | Civil date type and Julian day conversion |
| `internal/hijri` | The tabular calendar and the resolver that merges data with predictions |
| `internal/httpsurl` | Shared validation for HTTPS URLs used by config and feeds |
| `internal/overrides` | Parsing and validation of the data file |
| `internal/publisher` | Outlet names and ownership families |
| `internal/refresh` | Optional runtime refresh from `OVERRIDES_URL` |
| `internal/watcher` | Feed reading, extraction and agreement; the golden corpus that pins the extractor's behaviour (`testdata/golden/`) |
| `feeds.yaml` | The feeds the watcher reads |
| `scripts/` | Helper scripts used by the workflows |
| `docs/` | Documentation for maintainers |

## Making a change

1. Open a *Question or idea* issue first for anything bigger than a small fix,
   so we can agree on the approach before you spend time on it.
2. Keep each pull request to one logical change, with tests. Behaviour that is
   documented in the README is part of the contract; if you change it, update
   the README in the same pull request.
3. Run `make check` before pushing. Format with `gofmt` (`make fmt`).
4. The watcher's extractor is pinned by a golden corpus:
   `internal/watcher/testdata/golden/extract.json` records the screening and
   matching outcome of every fixture item. A change that must not alter
   behaviour has to pass it unmodified. An intentional behaviour change
   re-records it with
   `go test ./internal/watcher -run TestGoldenExtract -update`; review the
   diff before committing, because a silent re-record hides regressions.
5. Comments should explain *why*, and should make sense to someone who has only
   this repository in front of them. Do not refer to private notes, tickets or
   files that are not in the repository.
6. Use a short prefix in commit messages and pull request titles:
   `feat:`, `fix:`, `data:`, `docs:`, `test:`, `chore:`. Add `!` after
   the prefix (e.g. `feat!:`) for a breaking change. Release notes are
   generated from them: `docs:` and `test:` commits are left out, and
   breaking changes are grouped under *Breaking changes*.

## Adding or correcting a month start

Month starts live in `internal/data/overrides.json`, keyed by the first day of
the **Hijri** month:

```json
"1448-07-01": {
  "date": "2026-12-11",
  "sources": [
    "https://tribune.com.pk/story/2644948/rajab-moon-sighted-first-day-to-fall-on-friday",
    "https://www.24newshd.tv/10-Dec-2026/rajab-moon-sighted-pakistan-first-rajab-friday",
    "https://www.pakistantoday.com.pk/2026/12/10/rajab-moon-sighted-in-pakistan-first-day-on-december-11"
  ]
}
```

`date` is the Gregorian date of the first day of that month. The rules below are
checked by `go test ./internal/data/...` and by review;
`internal/data/overrides_schema.json` documents the format for editors and contributors,
and `overrides.Parse` is the authority:

- **Central committee only.** The date must be the one announced by the Central
  Ruet-e-Hilal Committee. Zonal and private committees (for example the
  Peshawar committee) do not count, and a source that reports one of them is
  not evidence.
- **At least two independent sources.** Each is the public `https://` URL of an
  article that reports the announcement. Google News redirect links are not
  accepted. Outlets under common ownership count once: the state media (APP,
  Radio Pakistan, PTV), the Jang group (Jang, The News, Geo), Express and
  Tribune, Business Recorder and Aaj, the Dawn Media Group (Dawn, Dawn
  News), the HUM Network (HUM English, HUM News), and the Nawaiwaqt Group
  (The Nation, Nawaiwaqt). The list is in
  `internal/publisher/publisher.go`.
  The schema asks for two sources and `Parse` accepts one; `internal/audit`
  requires two independent ones. Tests and the static build enforce it, and the
  server only warns at boot.
- **Continuous months.** Consecutive starts are 29 or 30 days apart, with no
  gaps.
- **Headlines agree with the month length.** A month that starts 29 days after
  the previous one means the moon was sighted on the 29th; 30 days means it was
  not. The test compares that with the wording in each source's URL, and flags
  URLs that read like a preview ("meeting underway"). If a source trips either
  check but you have opened the article and it gives the same date, add the URL
  and the reason to `internal/data/source_reviews.json`.

The easiest route is to open a *Data correction* issue with the links. If you
open a pull request instead, change only `overrides.json` (and
`source_reviews.json` if a check asks for it), and put the links in the
description so a reviewer can check them. To check the file quickly, run
`go run ./cmd/hijri-audit internal/data/overrides.json`: format, continuity,
source independence, preview slugs and slug consistency, without running the
whole test suite. Pass another path to audit a file outside the tree.

A running service accepts a corrected start date only for the newest confirmed
month. A remote file that changes an older month's date, drops a month or goes
backwards is refused (a replaced source link is fine), and so is one that adds
months before the earliest confirmed one. Correcting an older month or
backfilling therefore needs a redeploy (or a new release, for the container
images and binaries); until then, instances that follow the file receive no new
months either. See [docs/maintaining.md](docs/maintaining.md#when-instances-stop-picking-up-new-months).

The watcher normally proposes new months itself; see
[docs/maintaining.md](docs/maintaining.md). `go run ./cmd/hijri-candidates`
prints the plausible dates before and after the current override range,
to research when you add a month by hand.

## Adding a feed to the watcher

Add an entry to `feeds.yaml` with the feed URL and the publisher's domain. The
watcher counts sightings per publisher, so two feeds from the same outlet count
once. A new outlet that shares an owner with an existing one also needs an entry
in the ownership families in `internal/publisher/publisher.go`, or the same
story would count twice.

## Licence

By contributing you agree that your work is released under the [MIT
License](LICENSE).
