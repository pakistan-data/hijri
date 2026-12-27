package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"strings"

	"github.com/pakistan-data/hijri/internal/api"
)

// GitHub Pages cannot set response headers and serves every file with its own
// fixed ones, so the pages carry their policy in a <meta> tag, and their links
// are relative (404.html, which Pages serves at any missing path, uses
// pagesURL instead).
const (
	pagesURL = "https://pakistan-data.github.io/hijri"
	liveURL  = "https://hijri.vercel.app"
	repoURL  = "https://github.com/pakistan-data/hijri"
)

// pageCSP allows the pages' one inline style, by hash, and images from imgSrc.
func pageCSP(imgSrc string) string {
	sum := sha256.Sum256([]byte(api.LandingCSS))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) +
		"'; img-src " + imgSrc + "; base-uri 'none'; form-action 'none'"
}

// The page has no comments in its CSS or HTML: html/template strips them, which
// would change the style's hash.
var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="{{.CSP}}">
<title>{{if .NotFound}}File not found{{else}}Hijri dates for Pakistan{{end}} · static JSON</title>
<meta name="description" content="A static JSON copy of the Hijri dates API for Pakistan, used when the live server is unavailable.">
<meta name="color-scheme" content="light dark">
<link rel="icon" href="{{.Base}}favicon.ico" sizes="32x32">
<link rel="icon" href="{{.Base}}favicon.svg" type="image/svg+xml">
<link rel="apple-touch-icon" href="{{.Base}}apple-touch-icon.png">
<style>` + api.LandingCSS + `</style>
</head>
<body>
<main>
<header>
<img src="{{.Base}}favicon.svg" alt="" width="56" height="56">
<div>
<h1>{{if .NotFound}}File not found{{else}}Hijri dates for Pakistan{{end}}</h1>
<p class="muted">{{if .NotFound}}This static copy has one JSON file per year and month. A missing file usually means the date is outside the coverage range.{{else}}The static backup of the JSON API: plain files, always available, no server to go down.{{end}}</p>
</div>
</header>
<h2>Files</h2>
<ul class="eps">
{{range .Files}}<li>
<code>{{.Path}}</code>
<span class="d">{{.Desc}}</span>
<a class="try" href="{{$.Base}}{{.Href}}" aria-label="Open {{.Path}}">Open</a>
</li>
{{end}}</ul>
<p class="muted note">Today's date, conversions and a single Hijri day need the live API: <a href="{{.Live}}">{{.Live}}</a>.</p>
<footer>
<p>{{if .Coverage}}Dates {{.Coverage}}; months not yet announced are predicted. {{end}}{{if .Hash}}Data hash <code>{{.Hash}}</code>.{{end}}</p>
<p><a href="{{.Repo}}#readme">Documentation</a> · <a href="{{.Live}}">Live API</a> · <a href="{{.Repo}}/issues/new/choose">Report a data correction</a></p>
</footer>
</main>
</body>
</html>
`))

type pageFile struct{ Path, Desc, Href string }

type pageData struct {
	CSP, Base, Live, Repo string
	NotFound              bool
	Files                 []pageFile
	Coverage, Hash        string
}

// firstFile returns the first written file under prefix with the given number
// of further path segments, so every link on the pages points at a file that
// exists even at the edges of the coverage range.
func firstFile(files []string, prefix string, segments int) string {
	for _, f := range files {
		if rest, ok := strings.CutPrefix(f, prefix); ok && strings.Count(rest, "/")+1 == segments {
			return f
		}
	}
	return ""
}

// writePages writes index.html, 404.html and the icons.
func writePages(w *writer, idx index) error {
	var files []pageFile
	add := func(href, path, desc string) {
		if href != "" {
			files = append(files, pageFile{Path: path, Desc: desc, Href: href})
		}
	}
	add("v1/index.json", "/v1/index.json", "Every file in this copy and the years it covers")
	add("v1/meta.json", "/v1/meta.json", "Version, data hash and coverage")
	add("v1/overrides.json", "/v1/overrides.json", "The confirmed month starts")
	add(firstFile(w.files, "v1/hijri/", 1), "/v1/hijri/{yyyy}.json", "The months of a Hijri year")
	add(firstFile(w.files, "v1/hijri/", 2), "/v1/hijri/{yyyy}/{mm}.json", "One Hijri month: start, length and confidence")
	add(firstFile(w.files, "v1/gregorian/", 1), "/v1/gregorian/{yyyy}.json", "Every day of a Gregorian year, with its Hijri date")
	add(firstFile(w.files, "v1/gregorian/", 2), "/v1/gregorian/{yyyy}/{mm}.json", "Every day of a Gregorian month, with its Hijri date")
	add("v1/openapi.json", "/v1/openapi.json", "The OpenAPI description of the API")

	data := pageData{
		Live: liveURL, Repo: repoURL, Files: files,
		Coverage: idx.From + " to " + idx.To, Hash: idx.DataHash,
	}
	for name, page := range map[string]struct {
		notFound     bool
		base, imgSrc string
	}{
		"index.html": {false, "", "'self'"},
		// Through the live server's /static proxy the 404 page is not on the
		// Pages origin, so 'self' alone would block its absolute icon links.
		"404.html": {true, pagesURL + "/", "'self' " + pagesURL + "/"},
	} {
		d := data
		d.NotFound, d.Base, d.CSP = page.notFound, page.base, pageCSP(page.imgSrc)
		var buf bytes.Buffer
		if err := pageTmpl.Execute(&buf, d); err != nil {
			return fmt.Errorf("render %s: %w", name, err)
		}
		if err := w.write(name, buf.Bytes()); err != nil {
			return err
		}
	}
	for name, body := range api.BrowserAssets() {
		if err := w.write(name, body); err != nil {
			return err
		}
	}
	return nil
}
