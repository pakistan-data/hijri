package api_test

import (
	"crypto/sha256"
	"encoding/base64"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

const browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer closeBody(t, resp)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(b)
}

// "/" answers a browser with the page and everyone else with the JSON index.
func TestIndexNegotiation(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()

	for _, tc := range []struct {
		name   string
		accept string
		html   bool
	}{
		{"no Accept header", "", false},
		{"curl", "*/*", false},
		{"fetch", "application/json", false},
		{"both, equal weight", "application/json, text/html", false},
		{"browser", browserAccept, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hdr := map[string]string{}
			if tc.accept != "" {
				hdr["Accept"] = tc.accept
			}
			resp := get(t, ts, "/", hdr)
			ct := resp.Header.Get("Content-Type")
			vary := resp.Header.Get("Vary")
			cc := resp.Header.Get("Cache-Control")
			body := readBody(t, resp)

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			if !strings.Contains(vary, "Accept") {
				t.Errorf("Vary = %q, want it to include Accept", vary)
			}
			if cc != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache (two representations share this URL)", cc)
			}
			if tc.html {
				if ct != "text/html; charset=utf-8" || !strings.HasPrefix(body, "<!doctype html>") {
					t.Errorf("want the HTML page, got %q: %.60s", ct, body)
				}
			} else if ct != "application/json; charset=utf-8" || !strings.Contains(body, `"schema":"hijri-api/v1"`) {
				t.Errorf("want the JSON index, got %q: %.60s", ct, body)
			}
		})
	}
}

func TestLandingPage(t *testing.T) {
	ts := newServerAt(t, fixedNow) // 2026-11-14: 3 Jamadi ul Sani 1448, confirmed
	defer ts.Close()

	resp := get(t, ts, "/", map[string]string{"Accept": browserAccept})
	hdr := resp.Header.Clone()
	body := readBody(t, resp)

	for _, want := range []string{
		"3 Jamadi ul Sani 1448 AH",
		"Saturday, 14 November 2026",
		"Today in Pakistan",
		"confirmed",
		"Version <code>test</code>",
		`href="/favicon.svg"`,
		`href="/apple-touch-icon.png"`,
		`<meta name="viewport"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page does not contain %q", want)
		}
	}

	// The CSP must allow exactly the inline <style> that is in the page, and
	// must not fall back to 'unsafe-inline' or allow any script.
	m := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no <style> element")
	}
	sum := sha256.Sum256([]byte(m[1]))
	csp := hdr.Get("Content-Security-Policy")
	if want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !strings.Contains(csp, want) {
		t.Errorf("CSP %q does not allow the page's style (%s)", csp, want)
	}
	for _, bad := range []string{"unsafe-inline", "unsafe-eval", "script-src", "*"} {
		if strings.Contains(csp, bad) {
			t.Errorf("CSP %q contains %q", csp, bad)
		}
	}
	for _, want := range []string{"default-src 'none'", "frame-ancestors 'none'", "img-src 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if strings.Contains(body, "<script") || strings.Contains(body, " style=") || strings.Contains(body, "<!--") {
		t.Error("page has a script, an inline style attribute or an HTML comment; the CSP would block or alter them")
	}

	// The rest of the security headers still apply to the page.
	for h, want := range map[string]string{
		"X-Content-Type-Options":      "nosniff",
		"Referrer-Policy":             "no-referrer",
		"X-Frame-Options":             "DENY",
		"Access-Control-Allow-Origin": "*",
	} {
		if got := hdr.Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}

	// Every same-origin link on the page works, so no example can rot.
	links := regexp.MustCompile(`href="(/[^"]*)"`).FindAllStringSubmatch(body, -1)
	if len(links) < 10 {
		t.Fatalf("found only %d same-origin links", len(links))
	}
	for _, l := range links {
		path := html.UnescapeString(l[1])
		r := get(t, ts, path, nil)
		closeBody(t, r)
		if r.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, r.StatusCode)
		}
	}
}

// Share links add tracking parameters to "/". They must still open the page
// by redirecting to the clean URL, not fail with a 400.
func TestIndexQueryRedirects(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	for _, path := range []string{"/?fbclid=abc", "/?utm_source=x&utm_medium=y", "/?"} {
		resp := getNoRedirect(t, ts, path, map[string]string{"Accept": browserAccept})
		closeBody(t, resp)
		if resp.StatusCode != http.StatusFound {
			t.Errorf("%s: status = %d, want 302", path, resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "/" {
			t.Errorf("%s: Location = %q, want /", path, loc)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", path, cc)
		}
	}

	// Following the redirect reaches the landing page for a browser.
	resp := get(t, ts, "/?fbclid=abc", map[string]string{"Accept": browserAccept})
	ct := resp.Header.Get("Content-Type")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(ct, "text/html") {
		t.Errorf("following the redirect: status = %d, Content-Type = %q", resp.StatusCode, ct)
	}
	if !strings.Contains(body, "Hijri dates for Pakistan") {
		t.Error("following the redirect did not reach the landing page")
	}
}

func TestLandingPageETag(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	hdr := map[string]string{"Accept": browserAccept}

	resp := get(t, ts, "/", hdr)
	etag := resp.Header.Get("ETag")
	closeBody(t, resp)
	if etag == "" {
		t.Fatal("no ETag")
	}
	hdr["If-None-Match"] = etag
	resp = get(t, ts, "/", hdr)
	closeBody(t, resp)
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("status = %d, want 304", resp.StatusCode)
	}

	// The JSON index has a different ETag, so a validator from one
	// representation can never revalidate the other.
	resp = get(t, ts, "/", map[string]string{"If-None-Match": etag})
	closeBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("JSON request with the HTML ETag: status = %d, want 200", resp.StatusCode)
	}
}

// Outside the coverage range the page still renders, without the date card
// and without date-dependent examples.
func TestLandingPageOutOfRange(t *testing.T) {
	ts := newServerAt(t, time.Date(2100, 1, 1, 12, 0, 0, 0, time.UTC))
	defer ts.Close()

	resp := get(t, ts, "/", map[string]string{"Accept": browserAccept})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	body := readBody(t, resp)
	if strings.Contains(body, "Today in Pakistan") {
		t.Error("date card shown for a date outside coverage")
	}
	for _, l := range regexp.MustCompile(`href="(/[^"]*)"`).FindAllStringSubmatch(body, -1) {
		r := get(t, ts, html.UnescapeString(l[1]), nil)
		closeBody(t, r)
		if r.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", l[1], r.StatusCode)
		}
	}
}

func TestBrowserAssets(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()

	for _, tc := range []struct {
		path, contentType, prefix string
	}{
		{"/favicon.ico", "image/x-icon", "\x00\x00\x01\x00"},
		{"/favicon.svg", "image/svg+xml", "<svg"},
		{"/apple-touch-icon.png", "image/png", "\x89PNG\r\n\x1a\n"},
		{"/robots.txt", "text/plain; charset=utf-8", "User-agent: *"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp := get(t, ts, tc.path, nil)
			etag := resp.Header.Get("ETag")
			cc := resp.Header.Get("Cache-Control")
			ct := resp.Header.Get("Content-Type")
			body := readBody(t, resp)

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			if ct != tc.contentType {
				t.Errorf("Content-Type = %q, want %q", ct, tc.contentType)
			}
			if !strings.HasPrefix(body, tc.prefix) {
				t.Errorf("body starts %q, want %q", body[:min(len(body), 12)], tc.prefix)
			}
			if !strings.Contains(cc, "max-age=86400") || etag == "" {
				t.Errorf("Cache-Control = %q, ETag = %q", cc, etag)
			}
			if resp.Header.Get("Access-Control-Allow-Origin") != "*" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Error("missing the CORS or nosniff header")
			}

			r := get(t, ts, tc.path, map[string]string{"If-None-Match": etag})
			closeBody(t, r)
			if r.StatusCode != http.StatusNotModified {
				t.Errorf("If-None-Match: status = %d, want 304", r.StatusCode)
			}

			// A query string would be one more cache entry for the same file.
			r = get(t, ts, tc.path+"?v=2", nil)
			closeBody(t, r)
			if r.StatusCode != http.StatusBadRequest {
				t.Errorf("with a query: status = %d, want 400", r.StatusCode)
			}

			req, err := http.NewRequest(http.MethodPost, ts.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			r, err = http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			closeBody(t, r)
			if r.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("POST: status = %d, want 405", r.StatusCode)
			}
		})
	}
}

func TestRobotsKeepsCrawlersOffTheData(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	body := readBody(t, get(t, ts, "/robots.txt", nil))
	for _, rule := range []string{"Disallow: /v1/\n", "Disallow: /static/v1/\n"} {
		if !strings.Contains(body, rule) {
			t.Errorf("robots.txt = %q, missing %q", body, rule)
		}
	}
}
