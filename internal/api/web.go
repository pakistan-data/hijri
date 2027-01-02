package api

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/hijri"
)

// This file is the browser-facing side of the API: an HTML landing page on
// "/" for clients that ask for text/html, and the files a browser requests on
// its own (icons, robots.txt). Everything else stays JSON-only.

const (
	repoURL  = "https://github.com/pakistan-data/hijri"
	pagesURL = "https://pakistan-data.github.io/hijri"

	// cacheNegotiated is for "/", the one URL with two representations (JSON
	// and HTML). A shared cache that ignored Vary could otherwise hand the
	// page to an API client, or the JSON to a browser, so every cache must
	// revalidate; the ETag keeps that cheap.
	cacheNegotiated = "no-cache"

	// cacheAsset is for the icons and robots.txt, which change rarely.
	cacheAsset = "public, max-age=86400, s-maxage=86400, stale-while-revalidate=86400"
)

//go:embed web/favicon.svg
var faviconSVG []byte

//go:embed web/favicon.ico
var faviconICO []byte

//go:embed web/apple-touch-icon.png
var appleTouchIcon []byte

// robotsTXT keeps crawlers on the landing page and off the data URLs, of
// which there are thousands, both live and in the static copy that vercel.json
// proxies under /static/. API clients are not crawlers and are unaffected.
const robotsTXT = "User-agent: *\nDisallow: /v1/\nDisallow: /static/v1/\n"

// BrowserAssets returns the icons the live API serves at its root, keyed by
// file name, so the static copy (internal/site) ships the same ones.
func BrowserAssets() map[string][]byte {
	return map[string][]byte{
		"favicon.svg":          bytes.Clone(faviconSVG),
		"favicon.ico":          bytes.Clone(faviconICO),
		"apple-touch-icon.png": bytes.Clone(appleTouchIcon),
	}
}

// LandingCSS is the landing page's stylesheet, shared with the static copy so
// the two look alike.
const LandingCSS = landingCSS

// assetHandler serves one embedded file with an ETag and the asset cache policy.
func assetHandler(contentType string, body []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeBytes(w, r, body, contentType, cacheAsset)
	}
}

// ---- Content negotiation ----------------------------------------------------

// prefersHTML reports whether an Accept header asks for the HTML page rather
// than JSON. Only an explicit text/html counts: curl, fetch() and most HTTP
// libraries send "*/*" or nothing and get JSON. When both are listed, HTML
// must have the strictly higher q-value, so "application/json, text/html"
// is JSON. A malformed q-value makes that type unacceptable.
func prefersHTML(accept string) bool {
	var htmlQ, jsonQ float64
	for _, part := range strings.Split(accept, ",") {
		mt, params, _ := strings.Cut(part, ";")
		switch strings.ToLower(strings.TrimSpace(mt)) {
		case "text/html":
			htmlQ = max(htmlQ, acceptQ(params))
		case "application/json":
			jsonQ = max(jsonQ, acceptQ(params))
		}
	}
	return htmlQ > 0 && htmlQ > jsonQ
}

// acceptQ reads the q parameter of one Accept media range (default 1).
func acceptQ(params string) float64 {
	for _, p := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(p, "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil || q < 0 || q > 1 {
			return 0
		}
		return q
	}
	return 1
}

// ---- Landing page -----------------------------------------------------------

// landingCSS is inline so the page is one response with no sub-resources
// beyond the icon. The CSP allows exactly this text by hash, so it must not
// contain HTML comments or CSS comments (html/template strips them, which
// would change the hash), and any edit is picked up automatically.
const landingCSS = `:root{color-scheme:light dark;--bg:#f6f5f0;--fg:#1b2420;--muted:#5d6964;--card:#fff;--line:#dedbd0;--accent:#0f6b52}
@media (prefers-color-scheme:dark){:root{--bg:#0e1411;--fg:#e6ede9;--muted:#98a59f;--card:#151d19;--line:#25302b;--accent:#58c4a2}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.55 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
main{max-width:46rem;margin:0 auto;padding:2.5rem 1.25rem 3rem}
header{display:flex;gap:1rem;align-items:flex-start}
header img{width:3.5rem;height:3.5rem;border-radius:.9rem;flex:none}
h1{font-size:1.5rem;line-height:1.2;margin:0}
h2{font-size:1.05rem;margin:2.25rem 0 .75rem}
p{margin:.25rem 0}
a{color:var(--accent)}
.muted{color:var(--muted)}
.note{margin-top:.75rem}
.today{margin-top:1.75rem;padding:1.25rem 1.5rem;background:var(--card);border:1px solid var(--line);border-radius:1rem}
.label{font-size:.8rem;letter-spacing:.06em;text-transform:uppercase;color:var(--muted)}
.hijri{font-size:2rem;font-weight:650;line-height:1.2;margin:.25rem 0}
.tag{display:inline-block;margin-top:.5rem;padding:.1rem .6rem;border:1px solid var(--line);border-radius:99px;font-size:.8rem;color:var(--muted)}
.eps{list-style:none;margin:0;padding:0;background:var(--card);border:1px solid var(--line);border-radius:1rem}
.eps li{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:.15rem 1rem;padding:.8rem 1.1rem;border-top:1px solid var(--line)}
.eps li:first-child{border-top:0}
code{font:.9rem ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;overflow-wrap:anywhere}
.d{grid-column:1;color:var(--muted);font-size:.92rem}
.try{grid-column:2;grid-row:1 / span 2;align-self:center}
footer{margin-top:2.25rem;font-size:.88rem;color:var(--muted)}
footer a{color:inherit}`

const landingHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Hijri dates for Pakistan · JSON API</title>
<meta name="description" content="An unofficial JSON API for Hijri dates as Pakistan observes them: today's date, conversion, months and years.">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#f6f5f0" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#0e1411" media="(prefers-color-scheme: dark)">
<meta property="og:type" content="website">
<meta property="og:title" content="Hijri dates for Pakistan">
<meta property="og:description" content="An unofficial JSON API for Hijri dates as Pakistan observes them.">
<link rel="icon" href="/favicon.ico" sizes="32x32">
<link rel="icon" href="/favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="/apple-touch-icon.png">
<style>` + landingCSS + `</style>
</head>
<body>
<main>
<header>
<img src="/favicon.svg" alt="" width="56" height="56">
<div>
<h1>Hijri dates for Pakistan</h1>
<p class="muted">An unofficial, read-only JSON API. Month starts follow the Central Ruet-e-Hilal Committee; months not yet announced are predicted.</p>
</div>
</header>
{{with .Today}}
<section class="today" aria-labelledby="today-label">
<p class="label" id="today-label">Today in Pakistan</p>
<p class="hijri">{{.Day}} {{.Month}} {{.Year}} AH</p>
<p>{{.Gregorian}}</p>
<span class="tag">{{.Confidence}}</span>
</section>
{{end}}
<h2>Endpoints</h2>
<ul class="eps">
{{range .Endpoints}}<li>
<code>{{.Path}}</code>
<span class="d">{{.Desc}}</span>
{{if .Try}}<a class="try" href="{{.Try}}" aria-label="Try {{.Path}}">Try it</a>{{end}}
</li>
{{end}}</ul>
<p class="muted note">This page is for browsers. API clients get JSON from this same address.</p>
<footer>
<p>{{if .Coverage}}Dates {{.Coverage}}; months not yet announced are predicted. {{end}}{{if .Version}}Version <code>{{.Version}}</code>.{{end}}</p>
<p><a href="{{.Repo}}#readme">Documentation</a> · <a href="{{.Pages}}/v1/openapi.json">OpenAPI</a> · <a href="{{.Pages}}/">Static backup</a> · <a href="{{.Repo}}/issues/new/choose">Report a data correction</a></p>
</footer>
</main>
</body>
</html>
`

// landingCSP allows the one inline <style> above (by hash) and the page's own
// icon, and nothing else: no scripts, no framing, no forms, no <base>.
var landingCSP = fmt.Sprintf(
	"default-src 'none'; style-src 'sha256-%s'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
	base64.StdEncoding.EncodeToString(sha256Sum(landingCSS)))

func sha256Sum(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

var landingTmpl = template.Must(template.New("landing").Parse(landingHTML))

type landingToday struct {
	Day        int
	Month      string
	Year       int
	Gregorian  string
	Confidence string
}

type landingEndpoint struct {
	Path string // the route, with {placeholders}
	Desc string
	Try  string // a working example URL, or empty
}

type landingPage struct {
	Today     *landingToday
	Endpoints []landingEndpoint
	Coverage  string
	Version   string
	Repo      string
	Pages     string
}

// writeLanding renders the HTML page. Every "Try it" link is built from
// today's date, so it always lands inside the coverage range; when today is
// outside it, the date card and the date-dependent links are left out.
func (s *Server) writeLanding(w http.ResponseWriter, r *http.Request) {
	// One snapshot for the whole page: with OVERRIDES_URL a refresh between
	// the reads could answer the coverage from one data state and today's
	// date card from another. The View is immutable, so both answer from it.
	v := s.resolver.View()
	page := landingPage{Repo: repoURL, Pages: pagesURL, Version: s.version}
	if sum, ok := v.Summary(); ok {
		page.Coverage = sum.From.String() + " to " + sum.To.String()
	}

	var tryToday, tryConvert, tryYear, tryMonth, tryDay, tryGYear, tryGMonth string
	now := s.now().In(karachiLoc)
	d := date.Date{Year: now.Year(), Month: int(now.Month()), Day: now.Day()}
	res, err := v.Resolve(d)
	switch {
	case err == nil:
		month := strconv.Itoa(res.Hijri.Month)
		if names := hijri.MonthNameVariants(res.Hijri.Month); len(names) > 0 {
			month = names[0]
		}
		page.Today = &landingToday{
			Day:        res.HijriDay,
			Month:      month,
			Year:       res.Hijri.Year,
			Gregorian:  now.Format("Monday, 2 January 2006"),
			Confidence: res.Confidence.String(),
		}
		tryToday = "/v1/today"
		tryConvert = "/v1/convert?from=gregorian&date=" + d.String()
		tryYear = fmt.Sprintf("/v1/hijri/%04d", res.Hijri.Year)
		tryMonth = fmt.Sprintf("/v1/hijri/%04d/%02d", res.Hijri.Year, res.Hijri.Month)
		tryDay = fmt.Sprintf("/v1/hijri/%04d/%02d/%02d", res.Hijri.Year, res.Hijri.Month, res.HijriDay)
		tryGYear = fmt.Sprintf("/v1/gregorian/%04d", d.Year)
		tryGMonth = fmt.Sprintf("/v1/gregorian/%04d/%02d", d.Year, d.Month)
	case errors.Is(err, hijri.ErrOutOfRange):
		// No date card and no date-dependent examples.
	default:
		slog.Warn("landing page: resolving today failed", "err", err)
	}

	page.Endpoints = []landingEndpoint{
		{"/v1/today", "Today's Hijri date in Pakistan (Asia/Karachi)", tryToday},
		{"/v1/convert", "Convert a date between the Gregorian and Hijri calendars", tryConvert},
		{"/v1/hijri/{yyyy}", "Every month of a Hijri year", tryYear},
		{"/v1/hijri/{yyyy}/{mm}", "One Hijri month: its start and length", tryMonth},
		{"/v1/hijri/{yyyy}/{mm}/{dd}", "One Hijri day and the Gregorian date it falls on", tryDay},
		{"/v1/gregorian/{yyyy}", "Every day of a Gregorian year, with its Hijri date", tryGYear},
		{"/v1/gregorian/{yyyy}/{mm}", "Every day of a Gregorian month, with its Hijri date", tryGMonth},
		{"/v1/overrides", "The confirmed month starts the API is built on", "/v1/overrides"},
		{"/v1/meta", "Version, data hash and coverage", "/v1/meta"},
	}

	var buf bytes.Buffer
	if err := landingTmpl.Execute(&buf, page); err != nil {
		internalError(w, r, err)
		return
	}
	// The page's own policy replaces the JSON one set by securityHeaders.
	w.Header().Set("Content-Security-Policy", landingCSP)
	writeBytes(w, r, buf.Bytes(), "text/html; charset=utf-8", cacheNegotiated)
}
