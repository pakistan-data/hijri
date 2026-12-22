package api_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/api"
	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// newServer serves the real embedded data. Use for smoke tests that don't
// care about specific anchors.
func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatalf("parse overrides: %v", err)
	}
	r := hijri.NewResolver(set, hijri.TabularPredictor{})
	s := api.New(r)
	return httptest.NewServer(s.Handler())
}

// newServerWithFixtures serves a fixed three-month dataset so tests can
// assert on length_confidence without being coupled to the real data file.
// Adding 1448-07 to the real overrides.json would otherwise break tests
// that expect 1448-07 to be predicted.
func newServerWithFixtures(t *testing.T) *httptest.Server {
	t.Helper()
	fixture := []byte(`{
		"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]},
		"1448-07-01": {"date": "2026-12-12", "sources": ["https://c.example/3"]}
	}`)
	set, err := overrides.Parse(fixture)
	if err != nil {
		t.Fatalf("parse fixture set: %v", err)
	}
	r := hijri.NewResolver(set, hijri.TabularPredictor{})
	s := api.New(r)
	return httptest.NewServer(s.Handler())
}

func closeBody(t *testing.T, resp *http.Response) {
	t.Helper()
	if err := resp.Body.Close(); err != nil {
		t.Logf("close body: %v", err)
	}
}

func get(t *testing.T, ts *httptest.Server, path string, headers map[string]string) *http.Response {
	t.Helper()
	return request(t, ts, path, headers, http.DefaultClient)
}

// getNoRedirect requests path without following redirects, so tests can
// inspect the redirect response itself.
func getNoRedirect(t *testing.T, ts *httptest.Server, path string, headers map[string]string) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return request(t, ts, path, headers, client)
}

func request(t *testing.T, ts *httptest.Server, path string, headers map[string]string, client *http.Client) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET", ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

// ---- Smoke tests against real data ------------------------------------------

func TestHealthz(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/healthz", nil)
	defer closeBody(t, resp)
	if resp.StatusCode != 200 {
		t.Errorf("status = %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
}

func TestReadyz(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/readyz", nil)
	defer closeBody(t, resp)
	if resp.StatusCode != 200 {
		t.Errorf("status = %d", resp.StatusCode)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
}

func TestMeta(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/meta", nil)
	decode(t, resp, &m)
	if m["schema"] != "hijri-api/v1" {
		t.Errorf("schema = %v", m["schema"])
	}
	if !strings.HasPrefix(m["data_hash"].(string), "sha256:") {
		t.Errorf("data_hash = %v", m["data_hash"])
	}
	cov := m["coverage"].(map[string]any)
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := set.First()
	if cov["from"] != first.Start.String() {
		t.Errorf("coverage.from = %v, want the first anchor %s", cov["from"], first.Start)
	}
}

func TestHijriDayRealData(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/hijri/1448/06/02", nil)
	decode(t, resp, &m)
	if m["gregorian"] != "2026-11-13" {
		t.Errorf("gregorian = %v", m["gregorian"])
	}
	if m["confidence"] != "confirmed" {
		t.Errorf("confidence = %v", m["confidence"])
	}
}

func TestHijriMonthOutOfRange(t *testing.T) {
	ts := newServerWithFixtures(t)
	defer ts.Close()
	resp := get(t, ts, "/v1/hijri/1448/04", nil) // the month before the first anchor
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", resp.StatusCode)
	}
}

var fixedNow = time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

func newServerAt(t *testing.T, now time.Time) *httptest.Server {
	t.Helper()
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatalf("parse overrides: %v", err)
	}
	r := hijri.NewResolver(set, hijri.TabularPredictor{})
	s := api.New(r,
		api.WithClock(func() time.Time { return now }), api.WithVersion("test"))
	return httptest.NewServer(s.Handler())
}

func newServerFromJSON(t *testing.T, fixture string) *httptest.Server {
	t.Helper()
	set, err := overrides.Parse([]byte(fixture))
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return httptest.NewServer(api.New(hijri.NewResolver(set, hijri.TabularPredictor{})).Handler())
}

func TestToday(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/today", nil), &m)
	if m["tz"] != "Asia/Karachi" || m["schema"] != "hijri-api/v1" {
		t.Errorf("tz/schema = %v / %v", m["tz"], m["schema"])
	}
	h := m["hijri"].(map[string]any)
	if h["year"] != float64(1448) || h["month"] != float64(6) || h["day"] != float64(3) {
		t.Errorf("hijri = %v, want 1448-06-03", h)
	}
	if m["confidence"] != "confirmed" {
		t.Errorf("confidence = %v", m["confidence"])
	}
}

func TestMetaVersion(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/meta", nil), &m)
	if m["version"] != "test" {
		t.Errorf("version = %v", m["version"])
	}
}

func TestMethodNotAllowed(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	for _, path := range []string{"/v1/meta", "/v1/meta?x=1"} {
		req, err := http.NewRequest(http.MethodPost, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") == "" {
			t.Errorf("%s: status = %d, Allow = %q, want 405 with Allow", path, resp.StatusCode, resp.Header.Get("Allow"))
		}
		closeBody(t, resp)
	}
}

func TestHijriDayErrors(t *testing.T) {
	cases := []struct {
		name, fixture, path, wantCode string
	}{
		{"unconfirmed day 30",
			`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
			  "1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]}}`,
			"/v1/hijri/1448/06/30", "unconfirmed_day"},
		{"day not in confirmed 29-day month",
			`{"1448-02-01": {"date": "2026-07-16", "sources": ["https://a.example/1"]},
			  "1448-03-01": {"date": "2026-08-14", "sources": ["https://b.example/2"]}}`,
			"/v1/hijri/1448/02/30", "day_not_in_month"},
		{"day 30 of the last predicted month",
			`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
			  "1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]}}`,
			"/v1/hijri/1450/06/30", "unconfirmed_day"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts := newServerFromJSON(t, c.fixture)
			defer ts.Close()
			resp := get(t, ts, c.path, nil)
			defer closeBody(t, resp)
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", resp.StatusCode)
			}
			var env struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
				t.Fatal(err)
			}
			if env.Error.Code != c.wantCode {
				t.Errorf("code = %q, want %q", env.Error.Code, c.wantCode)
			}
		})
	}
}

func TestHijriYear(t *testing.T) {
	ts := newServerWithFixtures(t)
	defer ts.Close()
	var m struct {
		Months []struct {
			Hijri struct {
				Month int `json:"month"`
			} `json:"hijri"`
			StartConfidence string `json:"start_confidence"`
		} `json:"months"`
	}
	decode(t, get(t, ts, "/v1/hijri/1448", nil), &m)
	// Fixture anchors start at 1448-05, so months 5..12 are in coverage.
	if len(m.Months) != 8 || m.Months[0].Hijri.Month != 5 || m.Months[0].StartConfidence != "confirmed" {
		t.Fatalf("months = %+v", m.Months)
	}
	if m.Months[7].StartConfidence != "predicted" {
		t.Errorf("last month start_confidence = %q, want predicted", m.Months[7].StartConfidence)
	}
	resp := get(t, ts, "/v1/hijri/1440", nil)
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("out-of-coverage year: status = %d, want 422", resp.StatusCode)
	}
}

func TestTodayCacheControl(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	resp := get(t, ts, "/v1/today", nil)
	defer closeBody(t, resp)
	cc := resp.Header.Get("Cache-Control")
	if !strings.HasPrefix(cc, "public, max-age=0, s-maxage=") {
		t.Errorf("Cache-Control = %q, want public, max-age=0, s-maxage=N "+
			"(browsers revalidate; the CDN may serve for at most the rest of the local day)", cc)
	}
}

// Where a clock change skips midnight, the TTL must not go negative.
func TestTodayTTLWhereMidnightIsSkipped(t *testing.T) {
	for _, c := range []struct {
		tz   string
		now  time.Time
		want string
	}{
		{"America/Santiago", time.Date(2026, 9, 6, 3, 0, 30, 0, time.UTC), "s-maxage=60"},
		{"America/Havana", time.Date(2026, 3, 8, 4, 0, 30, 0, time.UTC), "s-maxage=60"},
		{"Asia/Karachi", time.Date(2026, 11, 14, 18, 59, 30, 0, time.UTC), "s-maxage=30"},
	} {
		ts := newServerAt(t, c.now)
		resp := get(t, ts, "/v1/today?tz="+c.tz, nil)
		if cc := resp.Header.Get("Cache-Control"); !strings.HasSuffix(cc, c.want) {
			t.Errorf("%s: Cache-Control = %q, want suffix %q", c.tz, cc, c.want)
		}
		closeBody(t, resp)
		ts.Close()
	}
}

func TestTodayBadTZ(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/v1/today?tz=Not/AZone", nil)
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
}

func TestTodayLocalRejected(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/v1/today?tz=Local", nil)
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 (server-local zone must not be selectable)", resp.StatusCode)
	}
}

func TestTodayTZCached(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	for i := 0; i < 2; i++ { // second call is served from the location cache
		var m map[string]any
		decode(t, get(t, ts, "/v1/today?tz=Asia/Dubai", nil), &m)
		if m["tz"] != "Asia/Dubai" {
			t.Errorf("tz = %v", m["tz"])
		}
	}
}

// A malformed zone name is refused before any lookup and is not
// reflected in the error message.
func TestTodayBadTZIsNotEchoed(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/v1/today?tz=%3Cscript%3Ealert(1)%3C%2Fscript%3E", nil)
	defer closeBody(t, resp)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), `"code":"bad_timezone"`) {
		t.Fatalf("status = %d, body = %s, want 400 bad_timezone", resp.StatusCode, b)
	}
	if strings.Contains(string(b), "script") {
		t.Errorf("error message reflects the input: %s", b)
	}
}

// Empty path segments are rejected before a lookup, so they cannot become
// separate cache entries for the same zone.
func TestTodayEmptyZoneSegmentsRejected(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	for _, path := range []string{"/v1/today?tz=Asia//Karachi", "/v1/today?tz=Asia///Karachi", "/v1/today?tz=/Asia/Karachi", "/v1/today?tz=Asia/Karachi/"} {
		resp := get(t, ts, path, nil)
		b, err := io.ReadAll(resp.Body)
		closeBody(t, resp)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), `"code":"bad_timezone"`) {
			t.Errorf("%s: status = %d, body = %s, want 400 bad_timezone", path, resp.StatusCode, b)
		}
	}
}

// Positive control: every legal character class still works, and a
// well-formed name that is not in the tz database is refused with a fixed
// message that does not echo the input.
func TestTodayAcceptsZoneNameCharacters(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	for _, tz := range []string{"Etc/GMT%2B5", "Etc/GMT-14", "America/Argentina/Buenos_Aires", "UTC"} {
		var m map[string]any
		decode(t, get(t, ts, "/v1/today?tz="+tz, nil), &m)
	}
	resp := get(t, ts, "/v1/today?tz=Not/AZone", nil)
	defer closeBody(t, resp)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "unknown timezone") {
		t.Errorf("status = %d, body = %s, want the unknown-timezone message", resp.StatusCode, b)
	}
	if !strings.Contains(string(b), "case-sensitive") {
		t.Errorf("status = %d, body = %s, want a hint that IANA names are case-sensitive", resp.StatusCode, b)
	}
	if strings.Contains(string(b), "Not/AZone") {
		t.Errorf("error message reflects the input: %s", b)
	}
}

// Validation order: an unsupported calendar is reported before a malformed
// date, and year 0000 is not a date in either calendar.
func TestConvertValidationOrder(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	for path, code := range map[string]string{
		"/v1/convert?from=bogus&date=notadate":       "bad_calendar",
		"/v1/convert?from=gregorian&date=0000-01-01": "bad_date",
		"/v1/convert?from=hijri&date=0000-01-01":     "bad_date",
	} {
		resp := get(t, ts, path, nil)
		var body struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			closeBody(t, resp)
			t.Fatalf("%s: decode: %v", path, err)
		}
		closeBody(t, resp)
		if resp.StatusCode != http.StatusBadRequest || body.Error.Code != code {
			t.Errorf("%s: status = %d code = %q, want 400 %q", path, resp.StatusCode, body.Error.Code, code)
		}
	}
}

func TestConvertGregorianToHijri(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/convert?from=gregorian&date=2026-11-12", nil)
	decode(t, resp, &m)
	out := m["output"].(map[string]any)
	if out["year"].(float64) != 1448 || out["month"].(float64) != 6 || out["day"].(float64) != 1 {
		t.Errorf("output = %+v", out)
	}
}

func TestConvertHijriToGregorian(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/convert?from=hijri&date=1448-06-01", nil)
	decode(t, resp, &m)
	out := m["output"].(map[string]any)
	if out["date"] != "2026-11-12" {
		t.Errorf("date = %v", out["date"])
	}
}

func TestGregorianMonth(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/gregorian/2026/11", nil)
	decode(t, resp, &m)
	if m["coverage_from"] != "2026-11-01" {
		t.Errorf("coverage_from = %v", m["coverage_from"])
	}
	days := m["days"].([]any)
	if len(days) != 30 {
		t.Fatalf("days = %d, want 30", len(days))
	}
	first := days[0].(map[string]any)
	h := first["hijri"].(map[string]any)
	if h["year"].(float64) != 1448 || h["month"].(float64) != 5 || h["day"].(float64) != 20 {
		t.Errorf("first hijri = %+v, want 1448-05-20", h)
	}
}

func TestGregorianMonthClampsToCoverage(t *testing.T) {
	ts := newServerWithFixtures(t) // first anchor 1448-05 = 2026-10-13
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/gregorian/2026/10", nil), &m)
	if m["coverage_from"] != "2026-10-13" {
		t.Errorf("coverage_from = %v", m["coverage_from"])
	}
	if days := m["days"].([]any); len(days) != 19 { // Oct 13..31
		t.Errorf("days = %d, want 19", len(days))
	}
}

// ---- Fixture-based tests (independent of real data) -------------------------

func TestHijriMonthConfirmed(t *testing.T) {
	ts := newServerWithFixtures(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/hijri/1448/06", nil)
	decode(t, resp, &m)
	if m["start"] != "2026-11-12" {
		t.Errorf("start = %v", m["start"])
	}
	if m["start_confidence"] != "confirmed" {
		t.Errorf("start_confidence = %v, want confirmed", m["start_confidence"])
	}
	// 1448-07 is in the fixture, so 1448-06's length is confirmed.
	if m["length_confidence"] != "confirmed" {
		t.Errorf("length_confidence = %v, want confirmed", m["length_confidence"])
	}
	if m["length"].(float64) != 30 {
		t.Errorf("length = %v, want 30 (2026-10-13 → 2026-11-12 is 30 days)", m["length"])
	}
}

func TestHijriMonthLastAnchor(t *testing.T) {
	ts := newServerWithFixtures(t)
	defer ts.Close()
	var m map[string]any
	resp := get(t, ts, "/v1/hijri/1448/07", nil)
	decode(t, resp, &m)
	if m["start"] != "2026-12-12" {
		t.Errorf("start = %v", m["start"])
	}
	if m["start_confidence"] != "confirmed" {
		t.Errorf("start_confidence = %v, want confirmed", m["start_confidence"])
	}
	// 1448-08 is NOT in the fixture, so 1448-07's length is predicted.
	if m["length_confidence"] != "predicted" {
		t.Errorf("length_confidence = %v, want predicted (no confirmed successor)",
			m["length_confidence"])
	}
}

// ---- Cross-cutting behaviour -----------------------------------------------

func TestETagAnd304(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()

	resp1 := get(t, ts, "/v1/meta", nil)
	etag := resp1.Header.Get("ETag")
	closeBody(t, resp1)
	if etag == "" {
		t.Fatal("no ETag on first response")
	}

	resp2 := get(t, ts, "/v1/meta", map[string]string{"If-None-Match": etag})
	defer closeBody(t, resp2)
	if resp2.StatusCode != http.StatusNotModified {
		t.Errorf("status = %d, want 304", resp2.StatusCode)
	}
}

func TestOverridesHonoursIfNoneMatch(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()

	resp1 := get(t, ts, "/v1/overrides", nil)
	etag := resp1.Header.Get("ETag")
	closeBody(t, resp1)
	if etag == "" {
		t.Fatal("no ETag on /v1/overrides")
	}

	resp2 := get(t, ts, "/v1/overrides", map[string]string{"If-None-Match": etag})
	defer closeBody(t, resp2)
	if resp2.StatusCode != http.StatusNotModified {
		t.Errorf("status = %d, want 304 (overrides should honour If-None-Match)",
			resp2.StatusCode)
	}
}

// Every header the middleware promises, on a normal answer.
func TestCORS(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	resp := get(t, ts, "/v1/meta", nil)
	defer closeBody(t, resp)
	for h, want := range map[string]string{
		"Access-Control-Allow-Origin":   "*",
		"Access-Control-Allow-Methods":  "GET, HEAD, OPTIONS",
		"Access-Control-Allow-Headers":  "If-None-Match",
		"Access-Control-Expose-Headers": "ETag",
		"Access-Control-Max-Age":        "86400",
		"X-Content-Type-Options":        "nosniff",
		"Content-Security-Policy":       "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy":               "no-referrer",
		"X-Frame-Options":               "DENY",
	} {
		if got := resp.Header.Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
}

// cors runs before canonicalURL, so a rejected URL is still a CORS
// answer a browser can read.
func TestRejectedURLCarriesCORS(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	for _, path := range []string{"/v1/meta?x=1", "/v1//meta", "/v1/hijri/%31448/06"} {
		resp := get(t, ts, path, nil)
		closeBody(t, resp)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", path, resp.StatusCode)
		}
		if resp.Header.Get("Access-Control-Allow-Origin") != "*" || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: a rejected URL must still carry the CORS and nosniff headers", path)
		}
	}
}

// The probes are exempt from the query allow-list (a load balancer
// may append its own parameters) and are never cached.
func TestHealthProbesIgnoreQuery(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	for _, path := range []string{"/healthz?x=1", "/readyz?x=1&x=2"} {
		resp := get(t, ts, path, nil)
		closeBody(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, resp.StatusCode)
		}
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", path, cc)
		}
	}
}

func TestBadInput(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	cases := []struct {
		path string
		want int
	}{
		{"/v1/hijri/not-a-year", 400},
		{"/v1/hijri/1448/13", 400},
		{"/v1/hijri/1448/06/31", 400},
		{"/v1/gregorian/2026/13", 400},
		{"/v1/convert", 400},
		{"/v1/convert?from=gregorian&date=nope", 400},
		{"/v1/convert?from=martian&date=2026-11-12", 400},
		{"/v1/convert?from=gregorian&date=2026-1-2", 400}, // not fixed-width
		{"/v1/convert?from=hijri&date=1448-6-1", 400},
		{"/v1/hijri/+1448", 400}, // Atoi would have accepted signs
		{"/v1/hijri/1448/+6", 400},
		{"/v1/hijri/1448/06/+1", 400},
		{"/v1/hijri/1448/06/-1", 400},
		{"/v1/gregorian/+2026", 400},
		{"/v1/gregorian/2026/+11", 400},
		{"/v1/hijri/12345678901", 400}, // more than 9 digits
		{"/v1/hijri/01448", 400},       // fixed width: exactly four digits
		{"/v1/hijri/144", 400},
		{"/v1/hijri/1448/6", 400}, // fixed width: exactly two digits
		{"/v1/hijri/1448/006", 400},
		{"/v1/hijri/1448/06/5", 400},
		{"/v1/hijri/1448/06/005", 400},
		{"/v1/gregorian/2026/1", 400},
		{"/v1/gregorian/26", 400},
		{"/v1/hijri/0000", 400}, // year 0000 is not a year
		{"/v1/hijri/0000/06", 400},
		{"/v1/hijri/0000/06/01", 400},
		{"/v1/gregorian/0000", 400},
		{"/v1/gregorian/0000/01", 400},
		{"/v1/hijri/%31448/06", 400}, // percent-encoded digit
		{"/v1//meta", 400},
		{"/v1/./meta", 404},
		{"/.env", 404},
		{"/.env?x=1", 404},
		{"/.well-known/security.txt", 404},
		{"/v1/.hidden", 404},
		{"/v1/meta?x=1", 400},
		{"/v1/meta?", 400},
		{"/v1/meta?&", 400},
		{"/v1/convert?from=gregorian&date=2026-11-12&", 400},
		{"/v1/convert?&from=gregorian&date=2026-11-12", 400},
		{"/v1/convert?from=gregorian&&date=2026-11-12", 400},
		{"/v1/convert?from=gregorian&date=2026-11-12&x=1", 400},
		{"/v1/convert?from=gregorian&from=hijri&date=2026-11-12", 400},
		{"/v1/convert?date=nope&from=gregorian", 400}, // invalid values do not redirect
		{"/v1/convert?from=gregorian&date=2026-11-12&date=2026-11-12", 400},
		{"/v1/convert?from=gregorian&date=0000-01-01", 400},
		{"/v1/convert?from=hijri&date=0000-01-01", 400},
		{"/v1/convert?from=bogus&date=notadate", 400},
		{"/v1/today?tz=", 400},
		{"/v1/today?tz=" + strings.Repeat("A", 65), 400}, // longer than any zone name
		{"/v1/today?tz=Asia/Karachi%00", 400},            // control character
		{"/v1/today?tz=..%2F..%2Fetc%2Fpasswd", 400},     // path-shaped
		{"/v1/today?tz=Asia%20Karachi", 400},             // space
		{"/v1/nope", 404},
		{"/v1/nope?x=1", 404},
		{"/v1/nope?", 404},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			resp := get(t, ts, c.path, nil)
			defer closeBody(t, resp)
			if resp.StatusCode != c.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, c.want)
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Errorf("Content-Type = %q, want the JSON error envelope", ct)
			}
			// Error responses are never cached.
			if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
		})
	}
}

// Common clients percent-encode "/" or send parameters in another order.
// Equivalent spellings of a valid query redirect permanently to the canonical
// URL, keeping one cache entry per value.
func TestCanonicalQueryRedirects(t *testing.T) {
	ts := newServerAt(t, fixedNow)
	defer ts.Close()
	cases := []struct{ path, location string }{
		{"/v1/today?tz=Asia%2FKarachi", "/v1/today?tz=Asia/Karachi"},
		{"/v1/today?tz=Asia%2FDubai", "/v1/today?tz=Asia/Dubai"},
		{"/v1/today?t%7A=Asia/Karachi", "/v1/today?tz=Asia/Karachi"},
		{"/v1/convert?date=2026-11-12&from=gregorian", "/v1/convert?from=gregorian&date=2026-11-12"},
		{"/v1/convert?from=gr%65gorian&date=2026-11-12", "/v1/convert?from=gregorian&date=2026-11-12"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			resp := getNoRedirect(t, ts, c.path, nil)
			closeBody(t, resp)
			if resp.StatusCode != http.StatusPermanentRedirect {
				t.Errorf("status = %d, want 308", resp.StatusCode)
			}
			if loc := resp.Header.Get("Location"); loc != c.location {
				t.Errorf("Location = %q, want %q", loc, c.location)
			}
			if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", cc)
			}
		})
	}

	// Following the redirect returns the normal cached answer.
	var today map[string]any
	decode(t, get(t, ts, "/v1/today?tz=Asia%2FDubai", nil), &today)
	if today["tz"] != "Asia/Dubai" {
		t.Errorf("followed redirect: tz = %v, want Asia/Dubai", today["tz"])
	}
	var conv map[string]any
	decode(t, get(t, ts, "/v1/convert?date=2026-11-12&from=gregorian", nil), &conv)
	if conv["confidence"] != "confirmed" {
		t.Errorf("followed redirect: confidence = %v, want confirmed", conv["confidence"])
	}
}

func TestGregorianMonthJSONKeys(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/gregorian/2026/11", nil), &m)
	g, ok := m["gregorian"].(map[string]any)
	if !ok || g["year"] != float64(2026) || g["month"] != float64(11) {
		t.Errorf("gregorian = %v, want lower-case year/month keys", m["gregorian"])
	}
}

const fourAnchors = `{
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://b.example/2"]},
  "1448-07-01": {"date": "2026-12-12", "sources": ["https://c.example/3"]},
  "1448-08-01": {"date": "2027-01-11", "sources": ["https://d.example/4"]}
}`

func TestCacheStability(t *testing.T) {
	ts := newServerFromJSON(t, fourAnchors)
	defer ts.Close()
	cases := []struct{ path, want string }{
		{"/v1/hijri/1448/05/05", "max-age=86400"}, // 06 and 07 confirmed: stable
		{"/v1/hijri/1448/06/05", "max-age=86400"}, // 07 and 08 confirmed: stable
		{"/v1/hijri/1448/07/05", "max-age=300"},   // successor is the latest anchor
		{"/v1/hijri/1448/08/05", "max-age=300"},   // latest anchor itself
		{"/v1/convert?from=gregorian&date=2026-10-20", "max-age=86400"},
		{"/v1/convert?from=gregorian&date=2027-01-20", "max-age=300"},
		{"/v1/hijri/1448/05", "max-age=86400"},
		{"/v1/hijri/1448/07", "max-age=300"},
	}
	for _, c := range cases {
		resp := get(t, ts, c.path, nil)
		cc := resp.Header.Get("Cache-Control")
		closeBody(t, resp)
		if !strings.Contains(cc, c.want) {
			t.Errorf("%s: Cache-Control = %q, want it to contain %q", c.path, cc, c.want)
		}
	}
}

// The exact policy strings are part of the documented contract.
func TestCacheControlExact(t *testing.T) {
	ts := newServerFromJSON(t, fourAnchors)
	defer ts.Close()
	const (
		stable = "public, max-age=86400, s-maxage=86400, stale-while-revalidate=86400"
		short  = "public, max-age=300, s-maxage=300, stale-while-revalidate=60"
	)
	for path, want := range map[string]string{
		"/v1/hijri/1448/05/05": stable,
		"/v1/hijri/1448/08/05": short,
		"/v1/overrides":        short,
		"/v1/meta":             short,
	} {
		resp := get(t, ts, path, nil)
		got := resp.Header.Get("Cache-Control")
		closeBody(t, resp)
		if got != want {
			t.Errorf("%s: Cache-Control = %q, want %q", path, got, want)
		}
	}
}

// The year response lists months without a per-month "schema" key.
func TestHijriYearMonthsHaveNoSchema(t *testing.T) {
	ts := newServerFromJSON(t, fourAnchors)
	defer ts.Close()
	var m struct {
		Schema string           `json:"schema"`
		Months []map[string]any `json:"months"`
	}
	decode(t, get(t, ts, "/v1/hijri/1448", nil), &m)
	if m.Schema != "hijri-api/v1" || len(m.Months) == 0 {
		t.Fatalf("schema = %q, months = %d", m.Schema, len(m.Months))
	}
	for _, mo := range m.Months {
		if _, ok := mo["schema"]; ok {
			t.Errorf("month carries its own schema key: %v", mo)
		}
	}
}

// /v1/meta and /v1/overrides come from the same snapshot.
func TestMetaHashMatchesOverrides(t *testing.T) {
	ts := newServerFromJSON(t, fourAnchors)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/meta", nil), &m)
	resp := get(t, ts, "/v1/overrides", nil)
	defer closeBody(t, resp)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	if want := "sha256:" + hex.EncodeToString(sum[:]); m["data_hash"] != want {
		t.Errorf("data_hash = %v, want %s", m["data_hash"], want)
	}
	if string(b) != fourAnchors {
		t.Error("/v1/overrides must serve the parsed JSON verbatim")
	}
}

func Test304CarriesCacheControl(t *testing.T) {
	ts := newServerWithFixtures(t)
	defer ts.Close()
	r1 := get(t, ts, "/v1/hijri/1448/06/05", nil)
	etag, cc := r1.Header.Get("ETag"), r1.Header.Get("Cache-Control")
	closeBody(t, r1)

	r2 := get(t, ts, "/v1/hijri/1448/06/05", map[string]string{"If-None-Match": etag})
	defer closeBody(t, r2)
	if r2.StatusCode != http.StatusNotModified || r2.Header.Get("Cache-Control") != cc {
		t.Errorf("304 = %d / %q, want 304 with %q", r2.StatusCode, r2.Header.Get("Cache-Control"), cc)
	}
}

func TestCORSPreflight(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	req, err := http.NewRequest(http.MethodOptions, ts.URL+"/v1/meta", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("status = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Methods"); got != "GET, HEAD, OPTIONS" {
		t.Errorf("Allow-Methods = %q, want GET, HEAD, OPTIONS", got)
	}
	if got := resp.Header.Get("Access-Control-Allow-Headers"); got != "If-None-Match" {
		t.Errorf("Allow-Headers = %q, want If-None-Match", got)
	}
	if got := resp.Header.Get("Access-Control-Max-Age"); got != "86400" {
		t.Errorf("Max-Age = %q, want 86400", got)
	}
	for h, want := range map[string]string{
		"Content-Security-Policy": "default-src 'none'; frame-ancestors 'none'",
		"Referrer-Policy":         "no-referrer",
		"X-Frame-Options":         "DENY",
	} {
		if got := resp.Header.Get(h); got != want {
			t.Errorf("%s = %q, want %q", h, got, want)
		}
	}
}

func TestHead(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	req, err := http.NewRequest(http.MethodHead, ts.URL+"/v1/meta", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer closeBody(t, resp)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == "" {
		t.Errorf("HEAD = %d, ETag %q", resp.StatusCode, resp.Header.Get("ETag"))
	}
}

func TestGregorianYear(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/v1/gregorian/2026", nil), &m)
	if days := m["days"].([]any); len(days) != 365 {
		t.Errorf("days = %d, want 365", len(days))
	}
}

func TestIndex(t *testing.T) {
	ts := newServer(t)
	defer ts.Close()
	var m map[string]any
	decode(t, get(t, ts, "/", nil), &m)
	if m["schema"] != "hijri-api/v1" {
		t.Errorf("schema = %v", m["schema"])
	}
}
