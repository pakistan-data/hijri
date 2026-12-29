package watcher

import (
	"context"
	"testing"
	"time"
)

func TestScreenRejectsForecasts(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	for _, title := range []string{
		"Rajab moon will not be visible in Pakistan on Thursday, says Suparco",
		"Rajab moon won't be visible in Pakistan on December 10",
		"Rajab moon can't be seen in Pakistan on December 10",
		"Rajab moon can be easily sighted in Pakistan on December 10",
		"Chances of Rajab moon being sighted in Pakistan are bright",
		"Rajab moon unlikely to be visible in Pakistan on Thursday",
		"PMD: no Rajab moon sighting possible in Pakistan",
	} {
		it := Item{Title: title, Link: "https://a.example/x"}
		if _, _, _, reason := screen(it, monthRe, rajab.Month); reason != reasonPreview {
			t.Errorf("%q: reason = %q, want %q", title, reason, reasonPreview)
		}
	}
}

// The generic "Eid moon" names the watched Eid month too
// (namesWatchedMonth), so forecast wording in a clause about it is vetoed
// like a forecast naming the month — a summary cannot then supply the
// direction of a forecast.
func TestScreenRejectsForecastsAboutTheEidMoon(t *testing.T) {
	for _, month := range []int{10, 12} {
		it := Item{Title: "PMD predicts Eid moon in Pakistan on December 11", Link: "https://a.example/x"}
		if _, _, _, reason := screen(it, monthRegexp(month), month); reason != reasonPreview {
			t.Errorf("month %d: reason = %q, want %q", month, reason, reasonPreview)
		}
	}
}

// A report of the announcement is not a forecast, even when its summary
// recalls one.
func TestScreenKeepsReportsThatRecallAForecast(t *testing.T) {
	monthRe := monthRegexp(rajab.Month)
	for _, title := range []string{
		"Rajab moon sighted in Pakistan, first day on Friday",
		"Rajab moon could not be sighted in Pakistan",
		"No doubt Rajab moon sighted in Pakistan",
	} {
		it := Item{
			Title: title, Link: "https://a.example/x",
			Summary: "Suparco had predicted the moon would be visible.",
		}
		if _, _, _, reason := screen(it, monthRe, rajab.Month); reason != "" {
			t.Errorf("%q: rejected as %q", title, reason)
		}
	}
}

// Before the committee meets there is nothing to report, so an item published
// earlier never counts, even when it is worded like an announcement. With no
// fresh items the run is degraded (fewer than two fresh publishers), not a
// quiet no-announcement; in catch-up the overdue status still takes over.
func TestRunIgnoresItemsPublishedBeforeTheMeeting(t *testing.T) {
	published := func(pubDate string) Fetcher {
		return fetchFunc(func(u string) ([]byte, error) {
			return []byte(`<rss version="2.0"><channel><item>` +
				`<title>Moon sighted for Rajab, first day December 11</title>` +
				`<link>` + u + `/article</link><pubDate>` + pubDate + `</pubDate>` +
				`</item></channel></rss>`), nil
		})
	}
	cfg := twoFeedConfig()
	cfg.GoogleNews = new(bool)

	for _, c := range []struct {
		name, pubDate string
		now           time.Time
		status        string
	}{
		{"the day before", "Wed, 09 Dec 2026 18:00:00 +0500", dueNow, "degraded"},
		{"the morning of day 29", "Thu, 10 Dec 2026 10:00:00 +0500", dueNow, "degraded"},
		{"after the meeting", "Thu, 10 Dec 2026 18:00:00 +0500", dueNow, "proposed"},
		{"catch-up, the morning of day 29", "Thu, 10 Dec 2026 10:00:00 +0500",
			time.Date(2026, 12, 20, 10, 0, 0, 0, pktLoc), "overdue"},
	} {
		res, err := NewWatcher(cfg, published(c.pubDate)).Run(context.Background(), testSet(t), c.now)
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != c.status {
			t.Errorf("%s: status = %q, want %q", c.name, res.Status, c.status)
		}
	}
}
