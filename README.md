# hijri

[![CI](https://github.com/pakistan-data/hijri/actions/workflows/ci.yml/badge.svg)](https://github.com/pakistan-data/hijri/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

An HTTP API for Hijri dates **as Pakistan observes them**.

In Pakistan each Islamic month begins when the Central Ruet-e-Hilal Committee
announces its decision on the moon, so a month can start a day or more away from
what a calendar calculation says. hijri records those announcements as data,
with the news links that confirm each one, and answers from them. For months
nobody has announced yet it falls back to the standard tabular Islamic calendar
and says so: every answer carries a `confidence` of `confirmed` or `predicted`.

- Convert in both directions, or list a whole Hijri month or year, or a Gregorian month or year.
- Every confirmed month cites public sources, and the data itself is served at `/v1/overrides`.
- Predictions are labelled and bounded: up to 12 months past the newest confirmed month.
- One small binary. The server uses the Go standard library plus one small dependency (the public suffix list), embeds its data, and keeps no state.
- A watcher proposes each new month by pull request once independent news outlets report the announcement.

> **Not an official source.** This project is not affiliated with any
> committee. For anything with religious or legal weight, check the announcement
> itself.

## Quick start

```sh
docker run --rm -p 8080:8080 \
  -e OVERRIDES_URL=https://raw.githubusercontent.com/pakistan-data/hijri/main/internal/data/overrides.json \
  ghcr.io/pakistan-data/hijri:latest
```

The image and the binaries embed the data as of their release.
`OVERRIDES_URL` lets a running instance pick up months announced since then (see
[Following the data without redeploying](#following-the-data-without-redeploying));
without it they stay `predicted`.

Or build from source (Go 1.27 or newer):

```sh
git clone https://github.com/pakistan-data/hijri.git
cd hijri
go run ./cmd/server           # listens on :8080; set PORT to change it
```

Binaries for Linux, macOS and Windows are attached to each
[release](https://github.com/pakistan-data/hijri/releases).

```sh
curl 'http://localhost:8080/v1/today'
curl 'http://localhost:8080/v1/convert?from=gregorian&date=2026-11-12'
```

## Endpoints

Every endpoint takes `GET` (and `HEAD`). The date, calendar and metadata
endpoints return JSON carrying `"schema": "hijri/v1"`. `/v1/overrides`
returns the raw data file, `/healthz` and `/readyz` return plain `ok` (or an
error envelope on failure), and errors use the envelope under [Errors](#errors).
A browser that opens `/` gets an HTML page instead of the JSON index (see
[In a browser](#in-a-browser)).

| Endpoint | Returns |
| --- | --- |
| `/` | A short index: what this is, and the endpoints. A browser gets an HTML landing page instead |
| `/v1/today` | Today's Hijri date in Pakistan; the day changes at midnight PKT (`Asia/Karachi`) |
| `/v1/convert?from=gregorian&date=YYYY-MM-DD` | A date converted to the other calendar; use `from=hijri` for the reverse |
| `/v1/hijri/{yyyy}/{mm}/{dd}` | One Hijri day and its Gregorian date |
| `/v1/hijri/{yyyy}/{mm}` | One Hijri month: start, length, confidence and sources |
| `/v1/hijri/{yyyy}` | The months of a Hijri year |
| `/v1/gregorian/{yyyy}/{mm}` | Every day of a Gregorian month with its Hijri date |
| `/v1/gregorian/{yyyy}` | Every day of a Gregorian year |
| `/v1/overrides` | The confirmed data, as stored in this repository |
| `/v1/meta` | Version, data hash, newest confirmed month and coverage |
| `/healthz`, `/readyz` | Liveness and readiness probes (plain `ok`) |

Path numbers are fixed width (`/v1/hijri/1448/06/01`, not `/1448/6/1`). Only the
query parameters listed above are accepted; anything else is a 400. Query
parameters must appear in the documented order; other valid spellings
redirect with 308 to the canonical URL, so clients that do not follow redirects
(such as `curl` without `-L`) see the 308. CORS is open
(`Access-Control-Allow-Origin: *`).

An [OpenAPI 3.1 description](internal/api/openapi.json) of every endpoint is
published with the static copy at `/v1/openapi.json`. Tests check it against the
handlers, so it matches what the server returns.

### In a browser

`/` answers by `Accept` header. A browser, which asks for `text/html`, gets a
small landing page: today's Hijri date, every endpoint with a working example
link, and the data coverage. curl, `fetch()` and most HTTP libraries send
`*/*` or `application/json` and get the JSON index, as before. When both are
listed, HTML is chosen only if it has the higher `q` value, so
`Accept: application/json, text/html` is JSON.

A query string on `/` (for example tracking parameters added by a share link)
redirects to `/` with 302, so the page still opens.

Browsers also ask for a few files on their own, so the server answers them
instead of returning a 404: `/favicon.ico`, `/favicon.svg`,
`/apple-touch-icon.png` and `/robots.txt` (which keeps crawlers out of `/v1/` and `/static/v1/`).
They are not part of the API: they are not in the index or in `openapi.json`,
and they reject query strings. Only `/` and non-canonical query spellings on
`/v1/convert` redirect; the health probes ignore queries. The
icons are generated by [`scripts/make-icons.py`](scripts/make-icons.py).

The page loads no scripts and no external resources. Its
`Content-Security-Policy` allows its one inline `<style>` by hash, so the
policy follows any edit to the CSS in `internal/api/web.go`.

### Examples

Responses are compact JSON; they are formatted here for reading. The values are a
snapshot from December 2026 and change as months are announced.

`GET /v1/convert?from=gregorian&date=2026-11-12`

```json
{
  "schema": "hijri/v1",
  "input": { "calendar": "gregorian", "date": "2026-11-12" },
  "output": { "calendar": "hijri", "date": "1448-06-01", "year": 1448, "month": 6, "day": 1 },
  "confidence": "confirmed"
}
```

`GET /v1/today`

```json
{
  "schema": "hijri/v1",
  "gregorian": "2026-12-14",
  "hijri": { "year": 1448, "month": 7, "day": 4 },
  "confidence": "confirmed"
}
```

`GET /v1/hijri/1448/06/01`

```json
{
  "schema": "hijri/v1",
  "gregorian": "2026-11-12",
  "hijri": { "year": 1448, "month": 6, "day": 1 },
  "confidence": "confirmed",
  "prediction_hops": 0,
  "bounding_anchors": {
    "before": { "hijri": { "year": 1448, "month": 6 }, "gregorian": "2026-11-12" },
    "after": { "hijri": { "year": 1448, "month": 7 }, "gregorian": "2026-12-11" }
  }
}
```

`GET /v1/hijri/1448/06` is a confirmed month, with the sources behind it:

```json
{
  "schema": "hijri/v1",
  "hijri": { "year": 1448, "month": 6 },
  "start": "2026-11-12",
  "start_confidence": "confirmed",
  "length": 29,
  "length_confidence": "confirmed",
  "sources": [
    "https://www.brecorder.com/news/40448338/first-jamadi-ul-sani-tomorrow",
    "https://en.dailypakistan.com.pk/10-Nov-2026/jumada-al-thani-moon-not-sighted-in-pakistan-month-to-begin-on-november-12"
  ]
}
```

`GET /v1/hijri/1448/08` has not been announced yet, so it is a prediction and
carries no sources:

```json
{
  "schema": "hijri/v1",
  "hijri": { "year": 1448, "month": 8 },
  "start": "2027-01-10",
  "start_confidence": "predicted",
  "length": 29,
  "length_confidence": "predicted"
}
```

`GET /v1/gregorian/2025/01` lists every day of the month that is inside
coverage. Coverage starts on 2 January 2025, so `coverage_from` is not the 1st.
Only the first and last days are shown here; the real response has all 30:

```json
{
  "schema": "hijri/v1",
  "gregorian": { "year": 2025, "month": 1 },
  "coverage_from": "2025-01-02",
  "coverage_to": "2025-01-31",
  "days": [
    { "gregorian": "2025-01-02", "hijri": { "year": 1446, "month": 7, "day": 1 }, "confidence": "confirmed" },
    { "gregorian": "2025-01-31", "hijri": { "year": 1446, "month": 8, "day": 1 }, "confidence": "confirmed" }
  ]
}
```

`GET /v1/gregorian/2025` has the same shape without `month`, with a day for
every date of the year in coverage.

`GET /v1/meta`

```json
{
  "schema": "hijri/v1",
  "version": "dev",
  "data_hash": "sha256:...",
  "latest_confirmed": { "hijri": { "year": 1448, "month": 7 }, "gregorian": "2026-12-11" },
  "coverage": { "from": "2025-01-02", "to": "2027-12-29" },
  "prediction_hops_max": 12
}
```

`version` identifies the build: `dev` for a plain source build, the deployed
commit (a short SHA) for the hosted API and the static copy, and the release
tag for release binaries and container images.

## Versioning

The API is versioned by URL path: everything stable lives under `/v1`. Within
a major version, the path keeps its promise:

- No endpoint, field or response shape is removed, renamed or changed in
  meaning, and documented query parameters keep working.
- Additions are always fine: new endpoints, new optional fields, new
  confirmed months.

A breaking change therefore ships under a new path (`/v2`) with a deprecation
window for the old one. Data corrections are not API changes: fixing a month's
start date changes what `/v1` answers, not how it answers.

One-time exception, for this pre-1.0 cleanup only: while there are no external
users, removing the `tz` parameter and field from `/v1/today` and shortening the
prediction horizon land directly in `/v1` instead of under `/v2`. The exception
ends with the next minor release; after that, breaking changes need a new path
again.

The schema rename in v0.4.0 — from `hijri-api/v1` to `hijri/v1`, without
touching paths or shapes — predates this policy. Release versions track the
code and can move freely; the path is the contract.

## Confidence and coverage

- **`confirmed`**: the answer follows from announcements stored in the data.
- **`predicted`**: at least one input is a prediction. After the newest
  confirmed month, month lengths come from the tabular (Kuwaiti) Islamic
  calendar, counted forward from that month's confirmed start. `prediction_hops`
  says how many months past the newest confirmed month an answer is.
- **Coverage** runs from the first confirmed month (1 Rajab 1446, 2025-01-02) to
  12 predicted months after the newest one. A date outside it is a 422
  `out_of_range`.
- **Day 30.** A month's length is only certain once the next month has been
  announced. Until then, day 30 of the newest confirmed month, or of any
  predicted month, is answered (as `predicted`) only when the tabular calendar
  gives that month 30 days. When it gives 29 days, day 30 is refused as
  `unconfirmed_day`, because it may exist once the next month is confirmed. A
  confirmed 29-day month has no day 30 (`day_not_in_month`).

The single-day Hijri answer (`/v1/hijri/{yyyy}/{mm}/{dd}`) carries
`bounding_anchors`, naming the confirmed months on either side of the day;
`after` is null in the newest confirmed month and past it.

Hijri dates here are civil-day labels. `/v1/today` changes at midnight PKT
(`Asia/Karachi`), whereas the Islamic day traditionally begins at sunset, so
after sunset many people already use the next day's date.

## Errors

Errors use one envelope and are never cached:

```json
{ "error": { "code": "bad_day", "message": "day must be two digits (01..30)", "field": "dd" } }
```

| Status | Codes |
| --- | --- |
| 400 | `bad_path`, `bad_param`, `missing_param`, `bad_date`, `bad_calendar`, `bad_year`, `bad_month`, `bad_day` |
| 404 | `not_found` |
| 405 | `method_not_allowed` (only GET, HEAD and OPTIONS are supported) |
| 422 | `out_of_range`, `unconfirmed_day`, `day_not_in_month` |
| 500 | `internal` |
| 503 | `not_ready` (from `/readyz`, when no data is loaded) |

## Caching

Responses carry an `ETag`, and `If-None-Match` gets a `304`. `Cache-Control`
depends on how settled the answer is:

| Answer | `Cache-Control` |
| --- | --- |
| Can only change if history is rewritten (the month and the two after it are all confirmed) | `public, max-age=86400, s-maxage=86400, stale-while-revalidate=86400` |
| Everything else: answers about the two newest confirmed months or a predicted one, plus `/v1/meta` and `/v1/overrides` | `public, max-age=300, s-maxage=300, stale-while-revalidate=60` |
| `/v1/today` | `public, max-age=0, s-maxage=<seconds to PKT midnight, at most 60>` |
| `/` (JSON and HTML) | `no-cache`, with `Vary: Accept`. Two representations share the URL, so a cache that ignores `Vary` must still revalidate; the `ETag` keeps that cheap |
| `/favicon.ico`, `/favicon.svg`, `/apple-touch-icon.png`, `/robots.txt` | `public, max-age=86400, s-maxage=86400, stale-while-revalidate=86400` |
| Errors | `no-store` |

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `PORT` | `8080` | Port to listen on |
| `OVERRIDES_URL` | unset | `https://` URL of an `overrides.json` to follow. Unset means the embedded data only |
| `OVERRIDES_TOKEN` | unset | Bearer token, sent **only** to `api.github.com` |

Surrounding whitespace in these values is ignored. `.env.example` is a
template for local runs: copy it to `.env` and source it yourself (the server
does not read `.env`).

### Following the data without redeploying

```sh
OVERRIDES_URL=https://raw.githubusercontent.com/pakistan-data/hijri/main/internal/data/overrides.json \
  ./hijri
```

With `OVERRIDES_URL` set, the server fetches the file once at start-up (waiting
at most 5 seconds) and then every 15 minutes, so a merged data change reaches a
running instance without a redeploy. The embedded data answers until the first
fetch succeeds. For a private repository, point `OVERRIDES_URL` at the GitHub
contents API and set `OVERRIDES_TOKEN`.

Without `OVERRIDES_URL`, an instance answers only from the data embedded at
build time. Once today passes the end of that coverage — about a year, or 12
predicted months, past the newest confirmed month — `/v1/today` stops
answering and returns 422 `out_of_range`. Set `OVERRIDES_URL` or redeploy
with newer data before then.

A remote file is only applied when it is safe to:

- the URL must be `https://`, and a token is only ever sent to `api.github.com`;
- the file may not exceed 1 MiB, and it must pass the same validation as the
  embedded data;
- it may not go backwards, drop a month, or change the start date of any month
  but the newest (replacing a source link is fine);
- it may not add months before the earliest confirmed one;
- it may not hold a month that cannot have been announced yet (before 17:00
  PKT on day 29 of the month before);
- a bad file is ignored and the previous data stays in use.

A file is accepted or rejected as a whole, so while one of these rules rejects
it, a running instance receives **no new months** either; it only logs a
warning. See [When instances stop picking up new
months](docs/maintaining.md#when-instances-stop-picking-up-new-months).

Embedded data that fails Audit is served with a startup warning, because CI blocks it before
deploy. Data fetched from `OVERRIDES_URL` that fails Audit is rejected, and the static site
refuses to build.

Whoever can merge to the branch you point it at decides the dates you serve, so
protect that branch.

## The data

Confirmed month starts live in
[`internal/data/overrides.json`](internal/data/overrides.json), keyed by the
first day of the Hijri month:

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

The file is embedded in the binary and checked by tests: at least two
independent public sources per month, consecutive months 29 or 30 days apart,
and source headlines that agree with the month length.
[overrides_schema.json](internal/data/overrides_schema.json) documents the format for
editors and contributors; `overrides.Parse` and the tests are the authority. How to add or
correct a month is in [CONTRIBUTING.md](CONTRIBUTING.md#adding-or-correcting-a-month-start).

The checks also run as a command: `cmd/hijri-audit` with no argument audits the
embedded data, and with a path audits that file — handy for checking a proposal
branch's `overrides.json` before merging. It covers format, continuity, source
independence, preview slugs, slug-vs-month-length consistency and stale
review entries. The source reviews it applies always come from the
`source_reviews.json` embedded in the build, not from a file beside the one
being audited — so when auditing a proposal branch's data with a binary built
from another branch, a URL whose review lives only on the proposal branch
still flags.

### The watcher

`cmd/hijri-watch` reads the RSS feeds in [`feeds.yaml`](feeds.yaml) (and Google
News searches) around the time the next month is announced. When at least two
independent publishers report the same date for the Central committee's
decision and state a direction (sighted or not sighted), it writes a proposal,
and the [Watch
workflow](.github/workflows/watch.yml) turns that into a pull request for a
person to review. It never changes the data by itself. If no agreed
announcement turns up, or sources disagree, it opens an issue instead, and it
goes on searching past news for a month that was missed. Google News can be
switched off in `feeds.yaml` (`google_news: false`). See
[docs/maintaining.md](docs/maintaining.md).

## Deploying

The server is stateless, so run as many copies as you like.

- Probes: `/healthz` says the process is up, `/readyz` says data is loaded.
- There is **no built-in rate limiting.** Put a CDN or reverse proxy in front.
  The cache headers above are written for that, and most requests can be
  answered from a shared cache.
- Logs go to standard error in `log/slog` text format.
- The image is `ghcr.io/pakistan-data/hijri`, built `FROM distroless` and run
  as a non-root user.

### Vercel

The [Deploy workflow](.github/workflows/deploy.yml) tests, builds and deploys
`cmd/server` on every push to `main` that changes more than documentation or
repository tooling (`**.md`, `docs/`, `LICENSE`, `feeds.yaml`, `scripts/`,
`.github/workflows/`, `.github/ISSUE_TEMPLATE/`,
`.github/PULL_REQUEST_TEMPLATE.md`, `.github/CODEOWNERS`,
`.github/dependabot.yml` and `.golangci.yml` are skipped), using the Vercel CLI.
One-time setup:

1. Run `npx vercel link` in the repository to create the project. Do not connect
   it to Git; [`vercel.json`](vercel.json) switches Git deployments off.
2. Create a GitHub environment named `production`, limited to `main`, with the
   secrets `VERCEL_TOKEN`, and `VERCEL_ORG_ID` and `VERCEL_PROJECT_ID` from
   `.vercel/project.json`, and `VERCEL_AUTHOR_NAME` and `VERCEL_AUTHOR_EMAIL`
   (the Vercel account owner's name and email: the workflow re-authorships the
   deployed commit with them, and the run fails without them).

The server needs no environment variables. Leave `OVERRIDES_URL` unset: the
data is embedded, and a merged data change is deployed by the workflow, whereas
a background refresh timer cannot be relied on where instances stop between
requests. `/v1/meta` reports the deployed commit as `version`.

### Static JSON backup

The [Static copy workflow](.github/workflows/pages.yml) publishes the same data
as plain files on GitHub Pages at `https://pakistan-data.github.io/hijri`, so
there is something to read when the server is down. Turn it on once: Settings →
Pages → Source: **GitHub Actions**. It runs on every push to `main` that changes
more than documentation or repository tooling, like the deploy. Run it by hand
from the Actions tab if needed.

The same files are also reachable at `https://hijri.vercel.app/static/`, which
Vercel proxies from GitHub Pages. If Vercel is down, use the
`pakistan-data.github.io/hijri` address instead.

Each file is the body the API returns for that path, with `.json` added:

| File | Holds |
| --- | --- |
| `/v1/meta.json` | Data hash, newest confirmed month and coverage |
| `/v1/overrides.json` | The confirmed data |
| `/v1/hijri/{yyyy}.json`, `/v1/hijri/{yyyy}/{mm}.json` | A Hijri year or month |
| `/v1/gregorian/{yyyy}.json`, `/v1/gregorian/{yyyy}/{mm}.json` | Every day of a Gregorian year or month |
| `/v1/index.json` | The list of files and the years available |
| `/v1/openapi.json` | The OpenAPI description of the API. The one file with no live route |

Static files cannot answer `/v1/today`, `/v1/convert` or a single Hijri day.
Look the date up in a Gregorian month file, or count from a Hijri month's
`start`. A missing file means the date is outside coverage. Switching over is up
to the client; for today's date:

```js
const LIVE = "https://hijri.vercel.app";
const STATIC = "https://pakistan-data.github.io/hijri";

async function today() {
  try {
    const r = await fetch(`${LIVE}/v1/today`, { signal: AbortSignal.timeout(3000) });
    if (r.ok) return await r.json();
  } catch {} // down or too slow: use the static copy
  const date = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Karachi" }).format(new Date());
  const r = await fetch(`${STATIC}/v1/gregorian/${date.slice(0, 4)}/${date.slice(5, 7)}.json`);
  if (!r.ok) throw new Error(`no static copy of ${date}`);
  const month = await r.json();
  const day = month.days.find((d) => d.gregorian === date);
  if (!day) throw new Error(`no static copy of ${date}`);
  // The same shape as /v1/today, so callers need not know which one answered.
  return { schema: month.schema, ...day };
}
```

The two are deployed separately, so compare `data_hash` in `meta` if it matters
that they are on the same data. `make static` renders the files into `_site/`.

## Development

```sh
make check    # gofmt, go vet and the tests with the race detector
make lint     # golangci-lint
make run      # start the API
make audit    # check the override data (embedded, or FILE=some.json)
make help     # all targets
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the project layout and conventions,
and [SECURITY.md](SECURITY.md) to report a vulnerability.

## Licence

The code and the data in [`internal/data/overrides.json`](internal/data/overrides.json)
are released under the [MIT License](./LICENSE). The initial set of month starts
was imported from [`pakistan-hijri/hijri-api`](https://github.com/pakistan-hijri/hijri-api)
(MIT, copyright Muhammad Shaheer); each entry keeps its original source links.
See [Acknowledgements](#acknowledgements) for what was reused and what was
reimplemented.

## Acknowledgements

This project is inspired by and reimplements the domain rules and design patterns of [`pakistan-hijri/hijri-api`](https://github.com/pakistan-hijri/hijri-api) (MIT) (moved from shaheeranser/hijri-api).

- **Inspired by the original:** the domain model (29/30-day months, confirmed month starts, confidence tiers), the two-source confirmation principle for the watcher, and the general shape of the problem.
- **Reimplemented from scratch:** all Go code, the HTTP API design, the response schema, the timezone-free `date.Date` core, and the atomic runtime data refresh.
- **Imported historical data:** the initial set of confirmed month starts in `internal/data/overrides.json` is derived from the original project's publicly documented dataset. Each entry retains its original sources.
- **Deliberately dropped:** prayer times (well-served elsewhere). Static JSON is offered only as a backup to the API.

The original project's copyright line is preserved in [`LICENSE`](./LICENSE).
