package watcher

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/overrides"
)

type mockFetcher map[string]mockResponse
type mockResponse struct {
	body []byte
	err  error
}

func (m mockFetcher) Fetch(_ context.Context, url string) ([]byte, error) {
	r, ok := m[url]
	if !ok {
		return nil, errors.New("no response for " + url)
	}
	return r.body, r.err
}

// fixture returns RSS with a moon-sighting article for the given publisher.
func fixture(publisher, link string) []byte {
	return []byte(`<?xml version="1.0"?>
<rss version="2.0">
  <channel>
    <title>` + publisher + ` Feed</title>
    <item>
      <title>Moon sighted for Rajab, first day December 11</title>
      <link>` + link + `</link>
      <pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
      <description>Ruet-e-Hilal Committee announces moon sighted for Rajab 1448, December 11 first day.</description>
    </item>
  </channel>
</rss>`)
}

func testSet(t *testing.T) *overrides.Set {
	t.Helper()
	s, err := overrides.Parse([]byte(`{
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://example.com/a"]}
	}`))
	if err != nil {
		t.Fatalf("parse fixture set: %v", err)
	}
	return s
}

// 2026-12-10 18:00 PKT is the 29th evening of the month following 1448-06-01.
var dueNow = time.Date(2026, 12, 10, 18, 0, 0, 0, pktLoc)

func TestRunNotDue(t *testing.T) {
	w := NewWatcher(&Config{}, mockFetcher{})
	res, err := w.Run(context.Background(), testSet(t),
		time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "not-due" {
		t.Errorf("status = %q, want not-due", res.Status)
	}
}

// noise returns RSS whose only item is unrelated to moon sighting.
func noise(publisher, link string) []byte {
	return []byte(`<?xml version="1.0"?>
<rss version="2.0">
  <channel>
    <title>` + publisher + ` Feed</title>
    <item>
      <title>Budget talks continue</title>
      <link>` + link + `</link>
      <pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate>
      <description>Nothing to see here.</description>
    </item>
  </channel>
</rss>`)
}

// One reachable publisher can never satisfy the two-source rule, so the run
// must be degraded rather than a quiet "no-announcement".
func TestRunSinglePublisherIsDegraded(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "degraded" {
		t.Errorf("status = %q, want degraded (only one publisher reachable)", res.Status)
	}
}

// staleNoise returns RSS whose only item predates the meeting, so it can
// never be fresh even though its feed is reachable.
func staleNoise(publisher, link string) []byte {
	return []byte(`<?xml version="1.0"?>
 <rss version="2.0">
  <channel>
    <title>` + publisher + ` Feed</title>
    <item>
      <title>Budget talks continue</title>
      <link>` + link + `</link>
      <pubDate>Wed, 09 Dec 2026 10:00:00 +0500</pubDate>
      <description>Nothing to see here.</description>
    </item>
  </channel>
</rss>`)
}

// One fresh publisher plus a second family's stale items is still a
// single-source night: stale items can never be sightings, so they must
// not mask "degraded" behind a quiet "no-announcement".
func TestRunStaleSecondPublisherIsDegraded(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
		{URL: "https://b.example/feed", Publisher: "b.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: staleNoise("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "degraded" || !res.Degraded || res.Agreement != nil {
		t.Fatalf("status = %q, degraded = %v, agreement = %v; want degraded and no proposal (only one fresh publisher)",
			res.Status, res.Degraded, res.Agreement)
	}
	if len(res.Sightings) != 1 {
		t.Errorf("Sightings = %d, want the one fresh sighting", len(res.Sightings))
	}
}

// A degraded run proposes nothing, but still reads what it fetched so
// the single-source sighting reaches run.json and the job summary.
func TestRunDegradedStillExtracts(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "degraded" || res.Agreement != nil {
		t.Fatalf("status = %q, agreement = %v; want degraded and no proposal", res.Status, res.Agreement)
	}
	if len(res.Sightings) != 1 {
		t.Errorf("Sightings = %d, want the one single-source sighting", len(res.Sightings))
	}
}

func TestRunNoAnnouncement(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
		{URL: "https://b.example/feed", Publisher: "b.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: noise("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "no-announcement" {
		t.Errorf("status = %q, want no-announcement (two publishers, one sighting)", res.Status)
	}
	if len(res.Sightings) != 1 {
		t.Errorf("Sightings = %d, want 1", len(res.Sightings))
	}
}

func TestEarlyExitsEmitEmptyArrays(t *testing.T) {
	w := NewWatcher(&Config{}, mockFetcher{})
	res, err := w.Run(context.Background(), testSet(t), time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"feeds":[]`) || !strings.Contains(string(b), `"items":[]`) {
		t.Errorf("want empty arrays, got %s", b)
	}
}

func TestProposed(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
		{URL: "https://b.example/feed", Publisher: "b.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: fixture("b", "https://b.example/article")},
	})

	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}

	if res.Status != "proposed" {
		t.Fatalf("status = %q, want proposed", res.Status)
	}
	if len(res.Sightings) < 2 {
		t.Fatalf("Sightings = %d, want >= 2", len(res.Sightings))
	}
	if res.Agreement == nil {
		t.Fatal("Agreement is nil")
	}

	wantDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if res.Agreement.Date.Year != wantDate.Year() ||
		res.Agreement.Date.Month != int(wantDate.Month()) ||
		res.Agreement.Date.Day != wantDate.Day() {
		t.Errorf("Agreement.Date = %v, want 2026-12-11", res.Agreement.Date)
	}
	if len(res.Agreement.Sources) != 2 {
		t.Errorf("Sources = %d, want 2", len(res.Agreement.Sources))
	}
	if res.WatchedMonth != "1448-07-01" {
		t.Errorf("WatchedMonth = %q, want 1448-07-01", res.WatchedMonth)
	}
	if !res.Now.Equal(dueNow) {
		t.Errorf("Now = %s, want %s", res.Now, dueNow)
	}

	// Dates must marshal as flat strings: if this fails,
	// the jq step in the watch workflow will corrupt overrides.json.
	jsonBytes, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal run result: %v", err)
	}
	js := string(jsonBytes)

	if !strings.Contains(js, `"date":"2026-12-11"`) {
		t.Errorf("JSON does not contain flat date string \"date\":\"2026-12-11\"")
	}
	if !strings.Contains(js, `"candidate":"2026-12-11"`) {
		t.Errorf("JSON does not contain flat candidate string")
	}
	if strings.Contains(js, `"date":{"Year"`) {
		t.Errorf("JSON contains object-form date; MarshalText is not working")
	}
	if strings.Contains(js, `"candidate":{"Year"`) {
		t.Errorf("JSON contains object-form candidate; MarshalText is not working")
	}
}

func TestRunFetchError(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://bad.example/feed", Publisher: "bad.example", Enabled: true},
	}}
	w := NewWatcher(cfg, mockFetcher{
		"https://bad.example/feed": {err: errors.New("timeout")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	// Every feed failed: the run is degraded, not "no announcement". The
	// binary exits non-zero in this case so CI and GitHub emails someone.
	if res.Status != "degraded" {
		t.Errorf("status = %q, want degraded (every feed failed)", res.Status)
	}
	if res.FetchErrors < 1 {
		t.Errorf("FetchErrors = %d, want >= 1", res.FetchErrors)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"items":[]`) {
		t.Errorf("want items to marshal as [], got %s", b)
	}
}

func TestRunNormalizesNowToPKT(t *testing.T) {
	w := NewWatcher(&Config{}, mockFetcher{})
	// 13:00 UTC is 18:00 PKT on the 29th evening: due, whatever zone the caller used.
	res, err := w.Run(context.Background(), testSet(t), time.Date(2026, 12, 10, 13, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status == "not-due" {
		t.Error("a UTC time that is evening in PKT must be due")
	}
}

// 2026-12-11 12:00 PKT is the noon deadline of day 30 (windowEndHour): overdue.
var overdueNow = time.Date(2026, 12, 11, 12, 0, 0, 0, pktLoc)

func twoFeedConfig() *Config {
	return &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
		{URL: "https://b.example/feed", Publisher: "b.example", Enabled: true},
	}}
}

func TestOverdueStillProposes(t *testing.T) {
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: fixture("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), overdueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "proposed" || res.Agreement == nil {
		t.Fatalf("status = %q, want proposed (late announcement still inside the 72h window)", res.Status)
	}
}

func TestOverdueWithoutAnnouncement(t *testing.T) {
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: noise("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), overdueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "overdue" {
		t.Errorf("status = %q, want overdue", res.Status)
	}
}

func TestOverdueFetchFailureStaysOverdue(t *testing.T) {
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed": {err: errors.New("timeout")},
		"https://b.example/feed": {err: errors.New("timeout")},
	})
	res, err := w.Run(context.Background(), testSet(t), overdueNow)
	if err != nil {
		t.Fatal(err)
	}
	// Every feed fails: the two configured ones plus the dynamic Google News queries.
	wantErrors := len(BuildSources(twoFeedConfig(), rajab))
	if res.Status != "overdue" || res.FetchErrors != wantErrors || !res.Degraded {
		t.Errorf("status = %q, fetch_errors = %d, degraded = %v; want overdue, %d errors and degraded",
			res.Status, res.FetchErrors, res.Degraded, wantErrors)
	}
}

// Working feeds whose only items predate the meeting leave no fresh
// publisher in the catch-up window: the status is overdue, but the
// degraded reason survives in run.json with zero fetch errors.
func TestOverdueFreshInsufficientStaysOverdue(t *testing.T) {
	f := fetchFunc(func(u string) ([]byte, error) {
		return []byte(`<rss version="2.0"><channel><item>` +
			`<title>Moon sighted for Rajab, first day December 11</title>` +
			`<link>` + u + `/article</link><pubDate>Thu, 10 Dec 2026 10:00:00 +0500</pubDate>` +
			`</item></channel></rss>`), nil
	})
	res, err := NewWatcher(twoFeedConfig(), f).Run(context.Background(), testSet(t), overdueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "overdue" || !res.Degraded || res.FetchErrors != 0 {
		t.Errorf("status = %q, degraded = %v, fetch_errors = %d; want overdue, degraded and 0 errors",
			res.Status, res.Degraded, res.FetchErrors)
	}
}

// On the last overdue day (2026-12-14 for the Nov 12 fixture set) the
// day-29 evening reports are over 72 hours old, but they are still the
// announcement window's evidence: a late second source must pair with
// them rather than wait for the missed/catch-up run.
func TestOverdueLastDayStillProposes(t *testing.T) {
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: fixture("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), time.Date(2026, 12, 14, 12, 0, 0, 0, pktLoc))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "proposed" || res.Agreement == nil {
		t.Fatalf("status = %q, want proposed from day-29 reports on the last overdue day", res.Status)
	}
}

// 2026-12-11 13:00 PKT is past the window (noon on day 30): the status is
// "overdue", but the run must still read the feeds.
var overdueStillScans = time.Date(2026, 12, 11, 13, 0, 0, 0, pktLoc)

func TestRunOverdueStillScans(t *testing.T) {
	cfg := &Config{Feeds: []Feed{
		{URL: "https://a.example/feed", Publisher: "a.example", Enabled: true},
		{URL: "https://b.example/feed", Publisher: "b.example", Enabled: true},
	}}
	quiet := mockFetcher{
		"https://a.example/feed": {body: noise("a", "https://a.example/article")},
		"https://b.example/feed": {body: noise("b", "https://b.example/article")},
	}
	res, err := NewWatcher(cfg, quiet).Run(context.Background(), testSet(t), overdueStillScans)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "overdue" || len(res.Items) != 2 {
		t.Errorf("status = %q, items = %d; want overdue with both feeds read", res.Status, len(res.Items))
	}

	loud := mockFetcher{
		"https://a.example/feed": {body: fixture("a", "https://a.example/article")},
		"https://b.example/feed": {body: fixture("b", "https://b.example/article")},
	}
	res, err = NewWatcher(cfg, loud).Run(context.Background(), testSet(t), overdueStillScans)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "proposed" {
		t.Errorf("a late agreement must still be proposed, got %q", res.Status)
	}
}

// Several Google News queries return the same article; run.json must
// keep one copy of it.
func TestRunDedupesRepeatedGoogleItems(t *testing.T) {
	google := func(title string) []byte {
		return []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>q</title>
<item><title>` + title + `</title><link>https://news.google.com/rss/articles/same</link>
<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate></item></channel></rss>`)
	}
	cfg := &Config{Feeds: []Feed{
		{URL: "https://q1.example/feed", Publisher: "Google News (EN)", Enabled: true},
		{URL: "https://q2.example/feed", Publisher: "Google News (EN)", Enabled: true},
		{URL: "https://c.example/feed", Publisher: "c.example", Enabled: true},
	}}
	title := "Rajab moon sighted in Pakistan, first Rajab on December 11 - Dawn"
	w := NewWatcher(cfg, mockFetcher{
		"https://q1.example/feed": {body: google(title)},
		"https://q2.example/feed": {body: google(title)},
		"https://c.example/feed":  {body: noise("c", "https://c.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range res.Items {
		if it.Link == "https://news.google.com/rss/articles/same" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the repeated Google article appears %d times in run.json, want 1", n)
	}
}

// run.json carries the rejected items, so an overdue Issue has
// something to open even when no item reached the sighting stage.
func TestRunReportsRejectedItems(t *testing.T) {
	preview := func(publisher, link string) []byte {
		return []byte(`<?xml version="1.0"?>
<rss version="2.0"><channel><title>` + publisher + `</title>
<item><title>Rajab moon to be sighted in Pakistan tonight</title><link>` + link + `</link>
<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate><description>Ruet-e-Hilal committee meets.</description></item>
</channel></rss>`)
	}
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed": {body: preview("a", "https://a.example/article")},
		"https://b.example/feed": {body: noise("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "no-announcement" || len(res.Rejected) != 1 || res.Rejected[0].Reason != reasonPreview {
		t.Fatalf("status = %q, rejected = %+v; want no-announcement with one preview", res.Status, res.Rejected)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"rejected":[{`) || !strings.Contains(string(b), `"reason":"preview"`) {
		t.Errorf("run.json lacks the rejected list: %s", b)
	}
}

// TestRunReportsBodySaysOnRejected checks the end-to-end path: an item rejected
// on its headline still gets its article body fetched, and a body that states
// an outcome is recorded as BodySays on the rejected item — the
// body-corroborated near-miss a human should check.
func TestRunReportsBodySaysOnRejected(t *testing.T) {
	previewFeed := []byte(`<?xml version="1.0"?>
<rss version="2.0"><channel><title>a</title>
<item><title>Rajab moon to be sighted in Pakistan tonight</title><link>https://a.example/article</link>
<pubDate>Thu, 10 Dec 2026 18:00:00 +0500</pubDate><description>Ruet-e-Hilal committee meets.</description></item>
</channel></rss>`)
	article := []byte(`<html><body><p>The Central Ruet-e-Hilal Committee announced that the Rajab moon was sighted in Pakistan.</p></body></html>`)
	w := NewWatcher(twoFeedConfig(), mockFetcher{
		"https://a.example/feed":    {body: previewFeed},
		"https://a.example/article": {body: article},
		"https://b.example/feed":    {body: noise("b", "https://b.example/article")},
	})
	res, err := w.Run(context.Background(), testSet(t), dueNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rejected) != 1 {
		t.Fatalf("rejected = %+v, want exactly the preview item", res.Rejected)
	}
	if res.Rejected[0].Reason != reasonPreview {
		t.Errorf("Reason = %q, want %q", res.Rejected[0].Reason, reasonPreview)
	}
	if res.Rejected[0].BodySays != "sighted" {
		t.Errorf("BodySays = %q, want sighted (the fetched body states it)", res.Rejected[0].BodySays)
	}
}
